package skillservice

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"

	knowledgecontract "go_wp/internal/module/knowledge/contract"
	skillcontract "go_wp/internal/module/skill/contract"
	skilldto "go_wp/internal/module/skill/dto"
	skillenums "go_wp/internal/module/skill/enums"
	skillmodel "go_wp/internal/module/skill/model"
	"go_wp/pkg/database"
	"go_wp/pkg/enums"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/rls"
	"go_wp/pkg/web/actor"
)

const (
	skillKnowledgeSearch = "knowledge_search"
	skillVersion         = "1.0.0"
	runListLimit         = 20
)

// ProjectDirectory 只在已授权的工程模式需要，个人技能可独立装配。
type ProjectDirectory interface {
	ListProjectOptions(context.Context) ([]skilldto.ProjectOption, error)
}

// Service 是共享技能目录与运行快照。
type Service struct {
	m         *skillmodel.Model
	knowledge knowledgecontract.SearchService
	projects  ProjectDirectory
	access    func(int64) (Access, error)
}

type Access struct{ ListProjects, ReadKnowledge bool }

func (s *Service) Link(access func(int64) (Access, error)) {
	s.access = access
}

// New 构造技能服务。
func New(db *gorm.DB, knowledge knowledgecontract.SearchService, projects ProjectDirectory) *Service {
	return &Service{m: skillmodel.New(db), knowledge: knowledge, projects: projects}
}

var knowledgeSearchManifest = map[string]any{
	"description": "在当前知识库中检索可引用片段。",
	"params": map[string]any{
		"query": "检索关键词或短语",
		"limit": "返回条数，1–50",
	},
	"tools": []string{"knowledge.search"},
}

// EnsureBuiltins 幂等登记全部官方内置原生技能（脱离开发机目录可用，S01）。
func (s *Service) EnsureBuiltins(ctx context.Context) error {
	type builtin struct {
		key, name, version string
		manifest           map[string]any
	}
	builtins := []builtin{
		{skillKnowledgeSearch, "知识检索", skillVersion, knowledgeSearchManifest},
	}
	for _, a := range analyses {
		builtins = append(builtins, builtin{a.key, a.name, a.version, map[string]any{
			"description": a.description, "executor": a.key, "input": "supplied", "params": []string{"query", "text", "keywords", "pages", "sources", "serp", "metrics", "market", "audience", "limit"},
		}})
	}
	return s.m.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, b := range builtins {
			raw, err := json.Marshal(b.manifest)
			if err != nil {
				return err
			}
			if err = s.m.EnsureBuiltinTx(tx, b.key, b.name, b.version, digest(raw), raw); err != nil {
				return err
			}
		}
		return nil
	})
}

type skillScope struct {
	skillmodel.Scope
	uid           uint64
	projects      []skilldto.ProjectOption
	readKnowledge bool
}

func (k skillScope) allowsRepository() bool {
	return k.OwnerID > 0 || k.ProjectID != "" && len(k.projects) > 0
}

// 空工程精确表示当前账号。任务入参只能用来交叉核对，不能代替请求中的可信身份。
func (s *Service) scope(ctx context.Context, project string, uid uint64, list bool) (skillScope, error) {
	project = strings.TrimSpace(project)
	id := actor.From(ctx).ID
	deny := enums.AuthError(enums.ErrPermissionDenied)
	if id > 0 {
		if uid != 0 && uid != uint64(id) {
			return skillScope{}, deny
		}
		uid = uint64(id)
	}
	k := skillScope{uid: uid, readKnowledge: true}
	if project == "" {
		if id <= 0 {
			return k, deny
		}
		k.OwnerID = id
	} else if uuid.Validate(project) != nil {
		return k, skillenums.Err(skillenums.ErrSkillInvalid)
	}
	// 工程内部调用可以只装配数据库。HTTP 装配有权限检查，不能使用系统分支。
	if project != "" && s.access == nil && s.projects == nil && actor.From(ctx).System() {
		k.ProjectID = project
		return k, nil
	}
	canList := s.projects != nil
	if s.access != nil {
		if id <= 0 {
			return k, deny
		}
		access, err := s.access(id)
		if err != nil {
			return k, err
		}
		canList = canList && access.ListProjects
		k.readKnowledge = access.ReadKnowledge
	}
	if !canList {
		if project != "" {
			return k, deny
		}
		return k, nil
	}
	if project == "" && !list {
		return k, nil
	}
	return s.directoryScope(ctx, k, project)
}

func (s *Service) directoryScope(ctx context.Context, k skillScope, project string) (skillScope, error) {
	projects, err := s.projects.ListProjectOptions(ctx)
	if err != nil {
		return k, err
	}
	k.projects = projects
	if project == "" {
		return k, nil
	}
	for _, option := range k.projects {
		if option.ID == project {
			k.ProjectID = project
			return k, nil
		}
	}
	return k, enums.AuthError(enums.ErrPermissionDenied)
}

func (s *Service) inScopeTx(ctx context.Context, k skillmodel.Scope, fn func(*gorm.DB) error) error {
	if k.ProjectID != "" {
		return rls.InProjectScope(ctx, s.m.DB(), k.ProjectID, fn)
	}
	if k.OwnerID <= 0 || actor.From(ctx).ID != k.OwnerID {
		return enums.AuthError(enums.ErrPermissionDenied)
	}
	_, err := database.WithTx(ctx, s.m.DB(), func(tx *gorm.DB) (struct{}, error) {
		if err := skillmodel.ScopeOwnerTx(tx, k.OwnerID); err != nil {
			return struct{}{}, err
		}
		result := fn(tx)
		// 复用外层事务时即使业务校验失败也不能把本轮身份留给后续操作。
		return struct{}{}, errors.Join(result, skillmodel.ScopeOwnerTx(tx, 0))
	})
	return err
}

// Page 同时供技能中心与工作台读取，省略工程时不自动选择首个可见工程。
func (s *Service) Page(ctx context.Context, projectID string) (*skilldto.SkillPageResp, error) {
	k, err := s.scope(ctx, projectID, 0, true)
	if err != nil {
		return nil, err
	}
	packages, err := s.m.ListPackages(ctx)
	if err != nil {
		return nil, err
	}
	resp := &skilldto.SkillPageResp{Projects: k.projects, Selected: k.ProjectID, Skills: []skilldto.SkillRow{}, Runs: []skilldto.SkillRunRow{}}
	err = s.inScopeTx(ctx, k.Scope, func(tx *gorm.DB) error {
		bindings, err := s.m.BindingMapTx(tx, k.Scope)
		if err != nil {
			return err
		}
		for _, pkg := range packages {
			if pkg.SkillKey == skillKnowledgeSearch && (!k.readKnowledge || (k.OwnerID > 0 && s.knowledge == nil)) {
				continue
			}
			enabled := skillEnabled(bindings, pkg.SkillKey, k.OwnerID > 0)
			resp.Skills = append(resp.Skills, skilldto.SkillRow{
				Key: pkg.SkillKey, Name: pkg.Name, Description: manifestDescription(pkg.Manifest),
				Version: pkg.Version, Enabled: enabled, NextEnabled: !enabled,
			})
		}
		if k.allowsRepository() {
			installed, err := s.repositoryRowsTx(tx, k.Scope)
			if err != nil {
				return err
			}
			resp.Skills = append(resp.Skills, installed...)
		}
		runs, err := s.m.ListRunsTx(tx, k.Scope, runListLimit)
		if err != nil {
			return err
		}
		for _, run := range runs {
			resp.Runs = append(resp.Runs, skilldto.SkillRunRow{
				ID: run.ID, SkillKey: run.SkillKey, Status: run.Status, StartedAt: run.StartedAt, Error: run.Error,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return resp, nil
}

// Toggle 启停当前范围的技能。
func (s *Service) Toggle(ctx context.Context, req *skilldto.SkillToggleReq) error {
	if req == nil {
		return skillenums.Err(skillenums.ErrSkillInvalid)
	}
	projectID := strings.TrimSpace(req.Project)
	skillKey := strings.TrimSpace(req.Skill)
	enabled := req.Enabled == "true"
	if skillKey == "" || (!enabled && req.Enabled != "false") {
		return skillenums.Err(skillenums.ErrSkillInvalid)
	}
	k, err := s.scope(ctx, projectID, 0, false)
	if err != nil {
		return err
	}
	if strings.HasPrefix(skillKey, "repo_") {
		if !k.allowsRepository() {
			return enums.AuthError(enums.ErrPermissionDenied)
		}
		return s.inScopeTx(ctx, k.Scope, func(tx *gorm.DB) error {
			ok, err := s.m.ToggleRepositoryTx(tx, k.Scope, skillKey, uuid.NewString(), enabled)
			if err != nil {
				return err
			}
			if !ok {
				return skillenums.Err(skillenums.ErrSkillMissing)
			}
			return nil
		})
	}
	exists, err := s.m.PackageExists(ctx, skillKey)
	if err != nil {
		return err
	}
	if !exists {
		return skillenums.Err(skillenums.ErrSkillMissing)
	}
	return s.inScopeTx(ctx, k.Scope, func(tx *gorm.DB) error {
		return s.m.SetBindingTx(tx, k.Scope, skillKey, enabled)
	})
}

// Run 执行内置技能并写运行快照。
func (s *Service) Run(ctx context.Context, req *skilldto.SkillRunReq, actorID uint64) (*skilldto.SkillRunResp, error) {
	if req == nil {
		return nil, skillenums.Err(skillenums.ErrSkillInvalid)
	}
	projectID := strings.TrimSpace(req.Project)
	skillKey := strings.TrimSpace(req.Skill)
	if skillKey == "" {
		return nil, skillenums.Err(skillenums.ErrSkillInvalid)
	}
	k, err := s.scope(ctx, projectID, actorID, false)
	if err != nil {
		return nil, err
	}
	return s.execute(ctx, k, skillKey, req.Params)
}

func (s *Service) execute(ctx context.Context, k skillScope, skillKey, paramsText string) (*skilldto.SkillRunResp, error) {
	var err error
	if skillKey == skillKnowledgeSearch && !k.readKnowledge {
		return nil, enums.AuthError(enums.ErrPermissionDenied)
	}
	var repo *skillmodel.RepositoryVersion
	version := ""
	analysis := lookupAnalysis(skillKey)
	if strings.HasPrefix(skillKey, "repo_") {
		if k.uid == 0 || !k.allowsRepository() {
			return nil, enums.AuthError(enums.ErrPermissionDenied)
		}
		err = s.inScopeTx(ctx, k.Scope, func(tx *gorm.DB) error {
			var e error
			repo, e = s.m.ActiveRepositoryTx(tx, k.Scope, skillKey)
			return e
		})
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, skillenums.Err(skillenums.ErrSkillMissing)
		}
		if err != nil {
			return nil, err
		}
		if !repo.Enabled {
			return nil, skillenums.Err(skillenums.ErrSkillDisabled)
		}
		version = repo.ContentHash
	} else {
		var bindings map[string]skillmodel.Binding
		err = s.inScopeTx(ctx, k.Scope, func(tx *gorm.DB) error {
			var e error
			bindings, e = s.m.BindingMapTx(tx, k.Scope)
			return e
		})
		if err != nil {
			return nil, err
		}
		packages, err := s.m.ListPackages(ctx)
		if err != nil {
			return nil, err
		}

		for _, pkg := range packages {
			if pkg.SkillKey == skillKey {
				version = pkg.Version
				break
			}
		}

		if version == "" || analysis != nil && version != analysis.version || analysis == nil && skillKey != skillKnowledgeSearch {
			return nil, skillenums.Err(skillenums.ErrSkillMissing)
		}
		if !skillEnabled(bindings, skillKey, k.OwnerID > 0) {
			return nil, skillenums.Err(skillenums.ErrSkillDisabled)
		}
	}
	var input skilldto.AnalysisInput
	params := map[string]any{}
	var raw []byte
	if analysis != nil || repo != nil {
		input, err = parseAnalysis(paramsText)
		if err != nil {
			return nil, err
		}
		raw, err = json.Marshal(input)
	} else {
		if utf8.RuneCountInString(paramsText) > 8000 || strings.TrimSpace(paramsText) != "" && (json.Unmarshal([]byte(paramsText), &params) != nil || params == nil) {
			return nil, skillenums.Err(skillenums.ErrSkillParams)
		}
		raw, err = json.Marshal(params)
	}
	if err != nil {
		return nil, err
	}
	run := &skillmodel.Run{Scope: k.Scope,
		ID: uuid.NewString(), SkillKey: skillKey, SkillVersion: version,
		ParamsHash: digest(raw), Status: "running", StartedAt: time.Now().UTC(),
	}
	evidence := map[string]any{"skill": skillKey, "version": version, "actor": k.uid}
	if analysis != nil || repo != nil {
		// 工程日志不是原文的保存位置。仅绑定输入、证据数量、审核目标和结果摘要。
		run.Params, err = json.Marshal(map[string]int{"queryLength": utf8.RuneCountInString(input.Query), "textLength": utf8.RuneCountInString(input.Text),
			"keywords": len(input.Keywords), "pages": len(input.Pages), "metrics": len(input.Metrics), "sources": len(input.Sources), "serp": len(input.SERP)})
		if err != nil {
			return nil, err
		}
		if repo != nil {
			evidence["versionID"] = repo.ID
			evidence["repository"] = repo.Repository
			evidence["entry"] = repo.Entry
		}
		if skillKey == "content_auditor" {
			body := auditTarget(input)
			evidence["bodySHA256"] = digest([]byte(body))
			evidence["bodyBytes"] = len(body)
		}
	} else {
		query, _ := params["query"].(string)
		run.Params, err = json.Marshal(map[string]int{"queryLength": utf8.RuneCountInString(query)})
		if err != nil {
			return nil, err
		}
	}
	run.Evidence, err = json.Marshal(evidence)
	if err != nil {
		return nil, err
	}
	if err = s.inScopeTx(ctx, k.Scope, func(tx *gorm.DB) error { return s.m.CreateRunTx(tx, run) }); err != nil {
		return nil, err
	}
	result := &skilldto.SkillRunResp{RunID: run.ID, Skill: skillKey, Hits: []skilldto.SkillHitRow{}}
	if repo != nil {
		result.Report, err = repositoryReport(repo, input)
	} else if analysis != nil {
		result.Report = analysis.run(input)
		err = ctx.Err()
	} else {
		result.Hits, err = s.searchKnowledge(ctx, k.ProjectID, params)
	}
	if err == nil {
		run.Result, err = runSnapshot(result)
	}
	finished := time.Now().UTC()
	run.FinishedAt = &finished
	run.Status = "completed"
	if err != nil {
		run.Status = "failed"
		run.Error = "skill_failed"
	}
	end, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if finishErr := s.inScopeTx(end, k.Scope, func(tx *gorm.DB) error { return s.m.FinishRunTx(tx, run) }); finishErr != nil {
		logger.SceneCtx("skill", ctx).With("run_id", run.ID).Error(finishErr, "记录技能终态失败")
		return nil, errors.Join(err, finishErr)
	}
	if err != nil {
		return nil, err
	}
	result.Status = run.Status
	return result, nil
}

func runSnapshot(result *skilldto.SkillRunResp) ([]byte, error) {
	r := result.Report
	if r == nil {
		raw, err := json.Marshal(result.Hits)
		if err != nil {
			return nil, err
		}
		return json.Marshal(map[string]any{"hitCount": len(result.Hits), "hitsSHA256": digest(raw)})
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	kinds := map[string]int{}
	for _, f := range r.Findings {
		kinds[f.Kind]++
	}
	return json.Marshal(map[string]any{"kind": r.Kind, "reportSHA256": digest(raw), "findingCounts": kinds, "outlineCount": len(r.Outline), "draftLength": utf8.RuneCountInString(r.Draft), "limitationCount": len(r.Limitations)})
}

// RunForJob 在当前调用中返回完整结果，调用方应当将材料视为不受信任的输入。
func (s *Service) RunForJob(ctx context.Context, req skillcontract.RunRequest) (*skillcontract.RunResult, error) {
	var resp *skilldto.SkillRunResp
	var err error
	project, key := strings.TrimSpace(req.ProjectID), strings.TrimSpace(req.SkillKey)
	if project != "" && actor.From(ctx).System() {
		// 调度器传入已领取任务的工程和原创建人，创建人只作审计，不能用它读取个人空间。
		if uuid.Validate(project) != nil || key == "" {
			return nil, skillenums.Err(skillenums.ErrSkillInvalid)
		}
		k := skillScope{Scope: skillmodel.Scope{ProjectID: project}, uid: req.ActorID, readKnowledge: true}
		if strings.HasPrefix(key, "repo_") && s.projects != nil {
			k, err = s.directoryScope(ctx, k, project)
			if err != nil {
				return nil, err
			}
		}
		resp, err = s.execute(ctx, k, key, req.Params)
	} else {
		resp, err = s.Run(ctx, &skilldto.SkillRunReq{Project: project, Skill: key, Params: req.Params}, req.ActorID)
	}
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(resp)
	if err != nil {
		return nil, err
	}
	return &skillcontract.RunResult{RunID: resp.RunID, Status: resp.Status, Result: raw}, nil
}

func (s *Service) searchKnowledge(ctx context.Context, projectID string, params map[string]any) ([]skilldto.SkillHitRow, error) {
	if s.knowledge == nil {
		return nil, skillenums.Err(skillenums.ErrSkillDependency)
	}
	query, _ := params["query"].(string)
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, skillenums.Err(skillenums.ErrSkillParams)
	}
	limit := 10
	if raw, ok := params["limit"]; ok {
		value, ok := raw.(float64)
		if !ok || value < 1 || value > 50 || math.Trunc(value) != value {
			return nil, skillenums.Err(skillenums.ErrSkillParams)
		}
		limit = int(value)
	}
	hits, err := s.knowledge.Search(ctx, knowledgecontract.SearchReq{ProjectID: projectID, Query: query, Limit: limit})
	if err != nil {
		return nil, err
	}
	out := make([]skilldto.SkillHitRow, 0, len(hits))
	for _, hit := range hits {
		out = append(out, skilldto.SkillHitRow{
			Scope: hit.Scope, Title: hit.Title, DocKey: hit.DocKey, VersionNo: hit.VersionNo,
			ChunkNo: hit.ChunkNo, StartOffset: hit.StartOffset, EndOffset: hit.EndOffset,
			Snippet: hit.Snippet,
		})
	}
	return out, nil
}

func manifestDescription(raw []byte) string {
	var manifest struct {
		Description string `json:"description"`
	}
	_ = json.Unmarshal(raw, &manifest)
	return manifest.Description
}

// 页面基础规则和仅分析提供材料的技能默认开启，项目显式停用优先。
func skillEnabled(bindings map[string]skillmodel.Binding, key string, personal bool) bool {
	if b, ok := bindings[key]; ok {
		return b.Enabled
	}
	return lookupAnalysis(key) != nil || personal && key == skillKnowledgeSearch
}

// RecallDesign 优先选取与问题相关的片段，再按文档键查找当前空间的规范或预设。
func (s *Service) RecallDesign(ctx context.Context, projectID, topic, query string) (string, error) {
	if s.knowledge == nil || topic == "" || query == "" {
		return "", nil
	}
	key := "design-" + topic
	for {
		hits, err := s.knowledge.Search(ctx, knowledgecontract.SearchReq{ProjectID: projectID, Query: query, Limit: 12})
		if err != nil {
			return "", err
		}
		for _, h := range hits {
			if h.DocKey == key && h.SiteID == "" && h.Scope != "site" && strings.TrimSpace(h.Snippet) != "" {
				return h.Snippet, nil
			}
		}
		if query == key {
			return "", nil
		}
		query = key
	}
}
