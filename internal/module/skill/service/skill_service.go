package skillservice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"github.com/google/uuid"

	knowledgecontract "go_wp/internal/module/knowledge/contract"
	projectcontract "go_wp/internal/module/project/contract"
	skillcontract "go_wp/internal/module/skill/contract"
	skilldto "go_wp/internal/module/skill/dto"
	skillenums "go_wp/internal/module/skill/enums"
	skillmodel "go_wp/internal/module/skill/model"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"gorm.io/gorm"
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
	builtins := []struct {
		key      string
		name     string
		manifest map[string]any
	}{
		{skillKnowledgeSearch, "知识检索", knowledgeSearchManifest},
		{"page_design", "行业页面设计", map[string]any{"description": "页面生成前选择信息架构、原生交互组件和响应式版式", "tools": []string{"page.design"}}},
		{"seo_keyword_research", "关键词与意图研究", map[string]any{"description": "按本站词库、在售范围与现有 URL 判断意图与承接页", "tools": []string{"knowledge.search", "products.list", "pages.list"}}},
		{"seo_content_gap", "内容缺口分析", map[string]any{"description": "识别站内主题覆盖缺口并建议新建或更新", "tools": []string{"knowledge.search", "pages.list", "articles.list"}}},
		{"content_brief_writer", "内容简报与成稿", map[string]any{"description": "先产简报与提纲再写页面/文章/商品文案", "tools": []string{"knowledge.search", "products.get"}}},
		{"content_auditor", "独立只读内容审核", map[string]any{"description": "独立只读上下文核验事实来源与虚构陈述，无写工具", "tools": []string{"knowledge.search"}}},
		{"on_page_seo_checker", "页面 SEO 规则检查", map[string]any{"description": "检查渲染成品并定位可修复项", "tools": []string{"pages.seo_patrol"}}},
		{"seo_serp_geo_analyzer", "SERP 与可引用性分析", map[string]any{"description": "深度模式分析差异与引用性；无外部源标未验证", "tools": []string{"knowledge.search"}}},
	}
	for _, b := range builtins {
		raw, err := json.Marshal(b.manifest)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(raw)
		if err := s.m.EnsureBuiltin(ctx, b.key, b.name, skillVersion, hex.EncodeToString(sum[:]), raw); err != nil {
			return err
		}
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
	packages, err := s.m.ListPackages(ctx)
	if err != nil {
		return nil, err
	}
	bindings, err := s.m.BindingMap(ctx, selected)
	if err != nil {
		return nil, err
	}
	for _, pkg := range packages {
		resp.Skills = append(resp.Skills, skilldto.SkillRow{
			Key: pkg.SkillKey, Name: pkg.Name, Description: manifestDescription(pkg.Manifest),
			Version: pkg.Version, Enabled: skillEnabled(bindings, pkg.SkillKey),
		})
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
	enabled := strings.TrimSpace(req.Enabled) == "true"
	if projectID == "" || skillKey == "" {
		return skillenums.Err(skillenums.ErrSkillInvalid)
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
	if projectID == "" || skillKey == "" {
		return nil, skillenums.Err(skillenums.ErrSkillInvalid)
	}
	bindings, err := s.m.BindingMap(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if !skillEnabled(bindings, skillKey) {
		return nil, skillenums.Err(skillenums.ErrSkillDisabled)
	}
	packages, err := s.m.ListPackages(ctx)
	if err != nil {
		return nil, err
	}
	version := ""
	for _, pkg := range packages {
		if pkg.SkillKey == skillKey {
			version = pkg.Version
			break
		}
	}
	if version == "" {
		return nil, skillenums.Err(skillenums.ErrSkillMissing)
	}
	params := map[string]any{}
	if strings.TrimSpace(req.Params) != "" {
		if err := json.Unmarshal([]byte(req.Params), &params); err != nil {
			return nil, skillenums.Err(skillenums.ErrSkillParams)
		}
	}
	rawParams, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(rawParams)
	run := &skillmodel.Run{
		ID: uuid.NewString(), SkillKey: skillKey, SkillVersion: version,
		ParamsHash: hex.EncodeToString(sum[:]), Params: skillmodel.RawJSON(rawParams),
		Status: "running", StartedAt: time.Now().UTC(),
	}
	if err := s.m.CreateRun(ctx, projectID, run); err != nil {
		return nil, err
	}
	hits, runErr := s.runNative(ctx, projectID, skillKey, params)
	finished := time.Now().UTC()
	run.FinishedAt = &finished
	if runErr != nil {
		run.Status = "failed"
		run.Error = "skill_failed"
		finCtx, finCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		if ferr := s.m.FinishRun(finCtx, projectID, run); ferr != nil {
			logger.SceneCtx("skill", ctx).With("run_id", run.ID).Error(ferr, "记录技能失败终态失败")
		}
		finCancel()
		return nil, runErr
	}
	result, _ := json.Marshal(map[string]any{"hits": hits})
	evidence, _ := json.Marshal(map[string]any{"skill": skillKey, "version": version, "actor": actorID})
	run.Status = "completed"
	run.Result = skillmodel.RawJSON(result)
	run.Evidence = skillmodel.RawJSON(evidence)
	finCtx, finCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	err = s.m.FinishRun(finCtx, projectID, run)
	finCancel()
	if err != nil {
		return nil, err
	}
	return &skilldto.SkillRunResp{RunID: run.ID, Skill: skillKey, Status: run.Status, Hits: hits}, nil
}

// RunForJob 为任务内核执行技能并返回稳定结果快照。
func (s *Service) RunForJob(ctx context.Context, req skillcontract.RunRequest) (*skillcontract.RunResult, error) {
	resp, err := s.Run(ctx, &skilldto.SkillRunReq{
		Project: req.ProjectID, Skill: req.SkillKey, Params: req.Params,
	}, req.ActorID)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(map[string]any{
		"runId": resp.RunID, "skill": resp.Skill,
		"status": resp.Status, "hits": resp.Hits,
	})
	if err != nil {
		return nil, err
	}
	return &skillcontract.RunResult{RunID: resp.RunID, Status: resp.Status, Result: raw}, nil
}

func (s *Service) runNative(ctx context.Context, projectID, skillKey string, params map[string]any) ([]skilldto.SkillHitRow, error) {
	if text, ok := pageRules[skillKey]; ok {
		return []skilldto.SkillHitRow{{Title: skillKey, DocKey: skillKey, Snippet: text, VersionNo: 1}}, nil
	}
	if skillKey != skillKnowledgeSearch {
		return nil, skillenums.Err(skillenums.ErrSkillMissing)
	}
	if s.knowledge == nil {
		return nil, skillenums.Err(skillenums.ErrSkillDependency)
	}
	query, _ := params["query"].(string)
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, skillenums.Err(skillenums.ErrSkillParams)
	}
	limit := 10
	if raw, ok := params["limit"].(float64); ok && raw > 0 {
		limit = int(raw)
	}
	if limit > 50 {
		limit = 50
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

// 页面基础技能默认开启，项目显式停用优先。
func skillEnabled(bindings map[string]skillmodel.Binding, key string) bool {
	if b, ok := bindings[key]; ok {
		return b.Enabled
	}
	_, ok := pageRules[key]
	return ok
}

var pageRules = map[string]string{
	"page_design":         "根据读者任务决定信息结构，不向用户追问行业。默认选择能解决问题的原生组件。流程用时间轴，规格用表格，分组切换用页签，问答用可展开 FAQ，清单用列表。一个组件只表达一种信息，避免重复内容。无真实数据不要编造价格、评价或地址。使用有留白的容器与响应式网格，移动端单列。",
	"on_page_seo_checker": "生成前识别搜索意图和核心实体。首屏直接回答用户问题。输出唯一清晰的 SEO 标题、包含实际信息的描述和一个焦点词。检查单一 H1、顺序 H2/H3、正文覆盖查询意图、链接可验证、FAQ 与可见内容一致，删掉堆词及未经证实的承诺。不得杜撰搜索排名、结构化评价、canonical 或流量数据。",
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
