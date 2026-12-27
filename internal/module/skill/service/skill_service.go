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
	projectcontract "go_wp/internal/module/project/contract"
	skillcontract "go_wp/internal/module/skill/contract"
	skilldto "go_wp/internal/module/skill/dto"
	skillenums "go_wp/internal/module/skill/enums"
	skillmodel "go_wp/internal/module/skill/model"
	"go_wp/pkg/enums"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/rls"
)

const (
	skillKnowledgeSearch = "knowledge_search"
	skillVersion         = "1.0.0"
	runListLimit         = 20
)

// Service 是共享技能目录与运行快照。
type Service struct {
	m         *skillmodel.Model
	knowledge knowledgecontract.SearchService
	projects  projectcontract.ProjectLister
}

// New 构造技能服务。
func New(db *gorm.DB, knowledge knowledgecontract.SearchService, projects projectcontract.ProjectLister) *Service {
	return &Service{m: skillmodel.New(db), knowledge: knowledge, projects: projects}
}

var knowledgeSearchManifest = map[string]any{
	"description": "在工程知识库中检索可引用片段。",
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
		builtins = append(builtins, builtin{a.key, a.name, analysisVersion, map[string]any{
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

func validateProject(id string, projects []skilldto.ProjectOption) error {
	if _, err := uuid.Parse(id); err != nil {
		return skillenums.Err(skillenums.ErrSkillInvalid)
	}
	if projects != nil {
		for _, project := range projects {
			if project.ID == id {
				return nil
			}
		}
		return enums.AuthError(enums.ErrPermissionDenied)
	}
	return nil
}

// Page 返回 Skills 页数据。
func (s *Service) Page(ctx context.Context, projectID string) (*skilldto.SkillPageResp, error) {
	projects, err := s.projectOptions(ctx)
	if err != nil {
		return nil, err
	}
	selected := strings.TrimSpace(projectID)
	if selected == "" && len(projects) > 0 {
		selected = projects[0].ID
	}
	resp := &skilldto.SkillPageResp{Projects: projects, Selected: selected, Skills: []skilldto.SkillRow{}, Runs: []skilldto.SkillRunRow{}}
	if selected == "" {
		return resp, nil
	}
	if err := validateProject(selected, projects); err != nil {
		return nil, err
	}
	packages, err := s.m.ListPackages(ctx)
	if err != nil {
		return nil, err
	}
	bindings, err := s.m.BindingMap(ctx, selected)
	if err != nil {
		return nil, err
	}
	for _, pkg := range packages {
		enabled := skillEnabled(bindings, pkg.SkillKey)
		resp.Skills = append(resp.Skills, skilldto.SkillRow{
			Key: pkg.SkillKey, Name: pkg.Name, Description: manifestDescription(pkg.Manifest),
			Version: pkg.Version, Enabled: enabled, NextEnabled: !enabled,
		})
	}
	if projects != nil {
		installed, err := s.repositoryRows(ctx, selected)
		if err != nil {
			return nil, err
		}
		resp.Skills = append(resp.Skills, installed...)
	}
	runs, err := s.m.ListRuns(ctx, selected, runListLimit)
	if err != nil {
		return nil, err
	}
	for _, run := range runs {
		resp.Runs = append(resp.Runs, skilldto.SkillRunRow{
			ID: run.ID, SkillKey: run.SkillKey, Status: run.Status,
			StartedAt: run.StartedAt.Format("2006-01-02 15:04"), Error: run.Error,
		})
	}
	return resp, nil
}

// Toggle 启停工程技能。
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
	projects, err := s.projectOptions(ctx)
	if err != nil {
		return err
	}
	if err = validateProject(projectID, projects); err != nil {
		return err
	}
	if strings.HasPrefix(skillKey, "repo_") {
		if projects == nil {
			return enums.AuthError(enums.ErrPermissionDenied)
		}
		return rls.InProjectScope(ctx, s.m.DB(), projectID, func(tx *gorm.DB) error {
			ok, err := s.m.ToggleRepositoryTx(tx, projectID, skillKey, uuid.NewString(), enabled)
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
	return s.m.SetBinding(ctx, projectID, skillKey, enabled)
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
	projects, err := s.projectOptions(ctx)
	if err != nil {
		return nil, err
	}
	if err = validateProject(projectID, projects); err != nil {
		return nil, err
	}
	var repo *skillmodel.RepositoryVersion
	version := ""
	analysis := lookupAnalysis(skillKey)
	if strings.HasPrefix(skillKey, "repo_") {
		if actorID == 0 || projects == nil {
			return nil, enums.AuthError(enums.ErrPermissionDenied)
		}
		repo, err = s.m.ActiveRepository(ctx, projectID, skillKey)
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
		bindings, err := s.m.BindingMap(ctx, projectID)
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

		if version == "" || analysis != nil && version != analysisVersion || analysis == nil && skillKey != skillKnowledgeSearch {
			return nil, skillenums.Err(skillenums.ErrSkillMissing)
		}
		if !skillEnabled(bindings, skillKey) {
			return nil, skillenums.Err(skillenums.ErrSkillDisabled)
		}
	}
	var input skilldto.AnalysisInput
	params := map[string]any{}
	var raw []byte
	if analysis != nil || repo != nil {
		input, err = parseAnalysis(req.Params)
		if err != nil {
			return nil, err
		}
		raw, err = json.Marshal(input)
	} else {
		if utf8.RuneCountInString(req.Params) > 8000 || strings.TrimSpace(req.Params) != "" && (json.Unmarshal([]byte(req.Params), &params) != nil || params == nil) {
			return nil, skillenums.Err(skillenums.ErrSkillParams)
		}
		raw, err = json.Marshal(params)
	}
	if err != nil {
		return nil, err
	}
	run := &skillmodel.Run{
		ID: uuid.NewString(), SkillKey: skillKey, SkillVersion: version,
		ParamsHash: digest(raw), Status: "running", StartedAt: time.Now().UTC(),
	}
	evidence := map[string]any{"skill": skillKey, "version": version, "actor": actorID}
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
	if err = s.m.CreateRun(ctx, projectID, run); err != nil {
		return nil, err
	}
	result := &skilldto.SkillRunResp{RunID: run.ID, Skill: skillKey, Hits: []skilldto.SkillHitRow{}}
	if repo != nil {
		result.Report, err = repositoryReport(repo, input)
	} else if analysis != nil {
		result.Report = analysis.run(input)
		err = ctx.Err()
	} else {
		result.Hits, err = s.searchKnowledge(ctx, projectID, params)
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
	if finishErr := s.m.FinishRun(end, projectID, run); finishErr != nil {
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
	resp, err := s.Run(ctx, &skilldto.SkillRunReq{Project: req.ProjectID, Skill: req.SkillKey, Params: req.Params}, req.ActorID)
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
			Title: hit.Title, DocKey: hit.DocKey, VersionNo: hit.VersionNo,
			ChunkNo: hit.ChunkNo, StartOffset: hit.StartOffset, EndOffset: hit.EndOffset,
			Snippet: hit.Snippet,
		})
	}
	return out, nil
}

func (s *Service) projectOptions(ctx context.Context) ([]skilldto.ProjectOption, error) {
	if s.projects == nil {
		return nil, nil
	}
	list, err := s.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]skilldto.ProjectOption, 0, len(list))
	for _, project := range list {
		out = append(out, skilldto.ProjectOption{ID: project.ID, Name: project.Name})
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
func skillEnabled(bindings map[string]skillmodel.Binding, key string) bool {
	if b, ok := bindings[key]; ok {
		return b.Enabled
	}
	return lookupAnalysis(key) != nil
}

// RecallDesign 只返回工程级行业规范，不把某个站点的资料用于其他站点。
func (s *Service) RecallDesign(ctx context.Context, projectID, topic, query string) (string, error) {
	if s.knowledge == nil || projectID == "" || topic == "" || query == "" {
		return "", nil
	}
	hits, err := s.knowledge.Search(ctx, knowledgecontract.SearchReq{ProjectID: projectID, Query: query, Limit: 12})
	if err != nil {
		return "", err
	}
	for _, h := range hits {
		if h.DocKey == "design-"+topic && h.SiteID == "" {
			return h.Snippet, nil
		}
	}
	return "", nil
}
