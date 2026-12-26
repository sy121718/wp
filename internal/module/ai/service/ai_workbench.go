package aiservice

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"

	aicontract "go_wp/internal/module/ai/contract"
	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aimodel "go_wp/internal/module/ai/model"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
)

// WorkbenchAccess 来自本次请求的真实路由授权，不接受浏览器或模型传入。
type WorkbenchAccess struct {
	ReadPages                                                                         bool
	ListProjects, ListSites, ListSkills, RunSkills, ReadKnowledge, ListSessions, Chat bool
}

type workbenchScope struct {
	WorkbenchAccess
	projects            []aidto.WorkbenchProjectItem
	sites               []aidto.WorkbenchSiteItem
	project, site, name string
}

func (s *Service) workbenchScope(ctx context.Context, uid int64, project, site string, listSites bool) (workbenchScope, error) {
	scope := workbenchScope{project: strings.TrimSpace(project), site: strings.TrimSpace(site), projects: []aidto.WorkbenchProjectItem{}, sites: []aidto.WorkbenchSiteItem{}}
	if uid <= 0 {
		return scope, facing.WithStatus(ErrUserRequired, http.StatusUnauthorized)
	}
	if scope.site != "" && scope.project == "" {
		return scope, facing.WithStatus(ErrInvalidParam, http.StatusBadRequest)
	}
	if s.pages.Access == nil {
		return scope, ErrSessionChatUnavailable
	}
	access, err := s.pages.Access(uid)
	if err != nil {
		return scope, err
	}
	scope.WorkbenchAccess = access
	if !access.Chat || scope.project != "" && !access.ListProjects || scope.site != "" && !access.ListSites {
		return scope, facing.WithStatus(facing.New(enums.ErrPermissionDenied), http.StatusForbidden)
	}
	if !access.ListProjects {
		return scope, nil
	}
	if s.pages.Context == nil {
		return scope, ErrSessionChatUnavailable
	}
	projects, err := s.pages.Context.ListProjects(ctx)
	if err != nil {
		return scope, err
	}
	scope.projects = append(scope.projects, projects...)
	if scope.project == "" {
		return scope, nil
	}
	i := slices.IndexFunc(projects, func(p aidto.WorkbenchProjectItem) bool { return p.ID == scope.project })
	if i < 0 {
		return scope, facing.WithStatus(facing.New(enums.ErrPermissionDenied), http.StatusForbidden)
	}
	scope.name = projects[i].Name
	if listSites && scope.ListSites {
		rows, err := s.pages.Context.ListSites(ctx, scope.project)
		if err != nil {
			return scope, err
		}
		found := scope.site == ""
		for _, row := range rows {
			if row.ProjectID != scope.project || row.ID == "" {
				return scope, facing.WithStatus(facing.New(enums.ErrPermissionDenied), http.StatusForbidden)
			}
			scope.sites = append(scope.sites, aidto.WorkbenchSiteItem{ID: row.ID, Name: row.Name})
			found = found || row.ID == scope.site
		}
		if !found {
			return scope, facing.WithStatus(facing.New(enums.ErrPermissionDenied), http.StatusForbidden)
		}
	} else if scope.site != "" {
		selected, err := s.pages.Context.GetSite(ctx, scope.project, scope.site)
		if err != nil {
			return scope, err
		}
		if selected == nil || selected.ProjectID != scope.project || selected.ID != scope.site {
			return scope, facing.WithStatus(facing.New(enums.ErrPermissionDenied), http.StatusForbidden)
		}
	}
	return scope, nil
}

func (s *Service) workbenchSkills(ctx context.Context, scope workbenchScope) ([]aidto.WorkbenchSkillItem, error) {
	out := []aidto.WorkbenchSkillItem{}
	if scope.project == "" || !scope.ListSkills || !scope.RunSkills {
		return out, nil
	}
	rows, err := s.pages.Context.ListSkills(ctx, scope.project)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if !isAnalysisSkill(row.Key) && (row.Key != "knowledge_search" || !scope.ReadKnowledge) {
			continue
		}
		out = append(out, row)
	}
	return out, nil
}

// workbenchProviders 仅在未配置模型目录时采用内置预设，显式清空不会重新启用已移除的模型。
func (s *Service) workbenchProviders(ctx context.Context, key string) ([]aidto.Provider, error) {
	var rows []aimodel.AIProviderEntity
	if key != "" {
		row, err := s.m.FindByKey(ctx, key)
		if err != nil {
			return nil, err
		}
		if row != nil {
			rows = []aimodel.AIProviderEntity{*row}
		}
	} else {
		var err error
		rows, err = s.m.ListAll(ctx)
		if err != nil {
			return nil, err
		}
	}
	out := make([]aidto.Provider, 0, len(rows))
	for i := range rows {
		row := &rows[i]
		if row.Status != aienums.StatusEnabled || (strings.TrimSpace(row.BaseURL) == "" && BuiltinBaseURL(row.ProviderKey) == "") {
			continue
		}
		p := s.providerOf(row)
		if _, configured := row.ConfigData["models"]; !configured {
			if models, ok := BuiltinModels(p.ProviderKey); ok {
				p.Models = models
			}
		}
		out = append(out, p)
	}
	return out, nil
}

// ResolveWorkbenchModel 发送前重读目录。画布未指定模型时使用默认值，不允许残缺的选择落到其他供应商。
func (s *Service) ResolveWorkbenchModel(ctx context.Context, provider, model string) (string, string, error) {
	provider, model = strings.TrimSpace(provider), strings.TrimSpace(model)
	if (provider == "") != (model == "") {
		return "", "", facing.WithStatus(ErrInvalidParam, http.StatusBadRequest)
	}
	rows, err := s.workbenchProviders(ctx, provider)
	if err != nil {
		return "", "", err
	}
	key, id, ok := aicontract.PickDefaultChatModel(rows, provider, model)
	if !ok {
		return "", "", facing.WithStatus(aienums.Err(aienums.MsgFabNoModel), http.StatusServiceUnavailable)
	}
	return key, id, nil
}

func (s *TaskService) WorkbenchBootstrap(ctx context.Context, uid int64, q *aidto.WorkbenchBootstrapQueryReq, tools *OpenAPIToolProvider) (*aidto.WorkbenchBootstrapResp, error) {
	if s == nil || s.assistant == nil || s.model == nil || tools == nil {
		return nil, ErrSessionChatUnavailable
	}
	scope, err := s.assistant.workbenchScope(ctx, uid, q.ProjectID, q.SiteID, true)
	if err != nil {
		return nil, err
	}
	skills, err := s.assistant.workbenchSkills(ctx, scope)
	if err != nil {
		return nil, err
	}
	providers, err := s.assistant.workbenchProviders(ctx, "")
	if err != nil {
		return nil, err
	}
	var suggested []string
	if scope.ListSessions {
		suggested, err = s.SuggestPrompts(ctx, uid, scope.project, scope.site, defaultSuggestedPromptLimit)
		if err != nil {
			return nil, err
		}
	}
	out := &aidto.WorkbenchBootstrapResp{
		Providers: []aidto.WorkbenchProvider{}, Projects: scope.projects, Sites: scope.sites, Skills: skills, SuggestedPrompts: suggested,
		ReasoningLevels: []string{ReasoningEffortAuto, ReasoningEffortLow, ReasoningEffortMedium, ReasoningEffortHigh, ReasoningEffortXHigh},
		ExecutionModes:  []string{ExecModeReadOnly, ExecModeConfirm, ExecModeDraftOnly, ExecModeFull},
	}
	for _, p := range providers {
		item := aidto.WorkbenchProvider{ProviderKey: p.ProviderKey, DisplayName: p.DisplayName}
		for _, m := range p.Models {
			if aicontract.ChatModelAvailable(p, m) {
				item.Models = append(item.Models, aidto.WorkbenchModel{ID: strings.TrimSpace(m.ID), DisplayName: m.DisplayName, ContextWindow: m.ContextWindow})
			}
		}
		if len(item.Models) > 0 {
			out.Providers = append(out.Providers, item)
		}
	}
	if len(out.Providers) > 0 {
		out.DefaultProvider = out.Providers[0].ProviderKey
		out.DefaultModel = out.Providers[0].Models[0].ID
	}
	for _, sp := range tools.Specs() {
		if sp.Name == "knowledge_search" && (!scope.ListProjects || !scope.ReadKnowledge) {
			continue
		}
		out.Tools = append(out.Tools, aidto.WorkbenchToolItem{Name: sp.Name, Description: sp.Description})
	}
	return out, nil
}

// CreateWorkbenchTask 只允许从界面新建独立任务。复制任务时由 Control 从原任务取得绑定。
func (s *TaskService) CreateWorkbenchTask(ctx context.Context, uid int64, req *aidto.TaskCreateReq) (*aidto.TaskResp, error) {
	if req == nil || req.SessionID != 0 {
		return nil, facing.WithStatus(ErrInvalidParam, http.StatusBadRequest)
	}
	if err := s.assistant.ValidateWorkbenchScope(ctx, uid, req.ProjectID, req.SiteID); err != nil {
		return nil, err
	}
	return s.Create(ctx, uid, req)
}

// WorkbenchSession 只从当前账号、当前范围的任务解析会话，客户端提供的编号只能用于一致性检查。
func (s *TaskService) WorkbenchSession(ctx context.Context, uid int64, req *aidto.WorkbenchStreamReq) (int64, error) {
	id := strings.TrimSpace(req.TaskID)
	if id == "" {
		if req.SessionID != 0 {
			return 0, facing.WithStatus(ErrInvalidParam, http.StatusBadRequest)
		}
		return 0, nil
	}
	task, err := s.Get(ctx, uid, id)
	if err != nil {
		return 0, err
	}
	if task.ProjectID != strings.TrimSpace(req.ProjectID) || task.SiteID != strings.TrimSpace(req.SiteID) ||
		(req.SessionID != 0 && task.SessionID != req.SessionID) {
		return 0, facing.WithStatus(facing.New(enums.ErrPermissionDenied), http.StatusForbidden)
	}
	return task.SessionID, nil
}

type WorkbenchTurnInput struct {
	SkillPlan                                []string
	SkillKey                                 string
	ReviewDraft                              bool
	Goal                                     string
	MemoryCommand                            string
	SkillInput                               string
	Access                                   WorkbenchAccess
	ExecutionMode                            string
	Input, RuntimeContext, Knowledge, Memory string
}

// WorkbenchInput 由服务端核实作用域和可用技能，再将用户的选择写入模型输入。
func (s *Service) WorkbenchInput(ctx context.Context, uid int64, req *aidto.WorkbenchStreamReq) (WorkbenchTurnInput, error) {
	return s.workbenchInput(ctx, uid, req, true)
}

func (s *Service) workbenchInput(ctx context.Context, uid int64, req *aidto.WorkbenchStreamReq, automatic bool) (WorkbenchTurnInput, error) {
	var turn WorkbenchTurnInput
	turn.Goal = strings.TrimSpace(req.Input)
	scope, err := s.workbenchScope(ctx, uid, req.ProjectID, req.SiteID, false)
	if err != nil {
		return WorkbenchTurnInput{}, err
	}
	var b strings.Builder
	if scope.project != "" {
		fmt.Fprintf(&b, "（本次限定工程 %q，projectId=%s，回复正文禁止输出内部 UUID）\n", scope.name, scope.project)
		if scope.site != "" {
			fmt.Fprintf(&b, "（本次限定 siteId=%s，禁止扩大到其他站点）\n", scope.site)
		}
	} else {
		b.WriteString("（后台全局管理视角，未限定单一工程或站点，回复正文禁止输出内部 UUID）\n")
	}
	skill := strings.TrimSpace(req.SkillKey)
	if automatic && skill == "" && req.Workflow == "" && req.SkillInput == "" && req.FileText == "" && len(req.Images) == 0 && req.AssistMode != "canvas" {
		if cmd := parseMemoryDirective(req.Input); cmd.action != "" {
			if NormalizeExecutionMode(req.ExecutionMode) == ExecModeReadOnly {
				return turn, facing.WithStatus(facing.New(enums.ErrPermissionDenied), http.StatusForbidden)
			}
			if cmd.action == "save" && validateMemoryContent(cmd.key, cmd.value) != nil {
				return turn, ErrInvalidParam
			}
			turn.MemoryCommand = req.Input
			turn.Access = scope.WorkbenchAccess
			turn.Goal = "管理当前范围的个人记忆"
			turn.Input = turn.Goal
			return turn, nil
		}
	}
	if automatic && skill == "" {
		turn.SkillPlan, err = s.routeSkills(ctx, scope, req)
		if err != nil {
			return turn, err
		}
		if len(turn.SkillPlan) > 0 {
			skill = turn.SkillPlan[0]
			if slices.Contains(turn.SkillPlan, writerSkill) && slices.Contains(turn.SkillPlan, auditSkill) {
				turn.ReviewDraft = true
				turn.SkillPlan = turn.SkillPlan[:len(turn.SkillPlan)-1]
			}
		}
	}
	turn.SkillKey = skill
	native := isAnalysisSkill(skill)
	if (req.SkillInput != "" && !native && !(req.Workflow == "seo" && skill == "")) || (skill != "" && req.AssistMode == "canvas") {
		return turn, ErrInvalidParam
	}
	turn.ExecutionMode = NormalizeExecutionMode(req.ExecutionMode)
	if skill != "" {
		turn.ExecutionMode = ExecModeReadOnly
	}
	if req.Workflow != "" {
		if req.AssistMode == "canvas" || skill != auditSkill && !validWorkflow(req.Workflow, scope.project, req.Input, len(req.Images)) {
			return turn, ErrInvalidParam
		}
		turn.ExecutionMode = ExecModeReadOnly
	}
	switch turn.ExecutionMode {
	case ExecModeFull:
		b.WriteString("（执行模式：完全权限，仅对有权且已明确要求的操作直接执行）\n")
	case ExecModeReadOnly:
		b.WriteString("（执行模式：仅查询，禁止写操作）\n")
	case ExecModeDraftOnly:
		b.WriteString("（执行模式：仅草稿，允许草稿与预览写入，禁止发布和删除）\n")
	default:
		b.WriteString("（执行模式：预演确认，写操作先预演并生成确认卡）\n")
	}
	turn.RuntimeContext = b.String()
	if note := strings.TrimSpace(req.ContextNote); note != "" && skill != auditSkill {
		fmt.Fprintf(&b, "（附加上下文：%s）\n", note)
	}
	input := strings.TrimSpace(req.Input)
	if skill != "" && len(turn.SkillPlan) == 0 {
		rows, err := s.workbenchSkills(ctx, scope)
		if err != nil {
			return WorkbenchTurnInput{}, err
		}
		if !slices.ContainsFunc(rows, func(item aidto.WorkbenchSkillItem) bool { return item.Key == skill }) {
			return WorkbenchTurnInput{}, facing.WithStatus(facing.New(enums.ErrPermissionDenied), http.StatusForbidden)
		}
		if skill == "knowledge_search" && req.Workflow != "seo" && req.Workflow != "reference" {
			evidence, _, err := s.searchKnowledge(ctx, scope, input)
			if err != nil {
				return WorkbenchTurnInput{}, err
			}
			turn.Knowledge = "根据本轮知识检索逐项引用标题和版本，缺少证据时明确说明。\n" + evidence + "\n"
		}
	}
	if native || req.Workflow == "seo" || req.Workflow == "reference" {
		turn.SkillInput, err = prepareAnalysisInput(req, native)
		if err != nil {
			return turn, err
		}
	}
	b.WriteString(input)
	turn.Access, turn.Input = scope.WorkbenchAccess, b.String()
	if req.AssistMode != "canvas" && skill != auditSkill {
		turn.Memory, err = s.RecallMemoryContext(ctx, uid, scope.project, scope.site, input)
		if err != nil {
			return WorkbenchTurnInput{}, err
		}
	}
	return turn, nil
}

// fabSessionKey 按账号和已核验的工程、站点隔离对话。未选择工程时仍是当前账号的全局会话。
func fabSessionKey(uid int64, project, site string) string {
	key := fmt.Sprintf("admin-fab:%d", uid)
	if project = strings.TrimSpace(project); project != "" {
		key += ":" + project
		if site = strings.TrimSpace(site); site != "" {
			key += ":" + site
		}
	}
	return key
}

// FabInput 和工作台共用授权、记忆与执行模式。网页上下文和选区只给当前轮，不作为用户输入触发工具。
func (s *Service) FabInput(ctx context.Context, uid int64, form *aidto.FabAskFormReq, input string) (aidto.SendMessageReq, WorkbenchAccess, error) {
	mode := ExecModeConfirm
	if form.Writing {
		mode = ExecModeReadOnly
	}
	turn, err := s.workbenchInput(ctx, uid, &aidto.WorkbenchStreamReq{ProjectID: form.ProjectID, SiteID: form.SiteID, Input: input, ExecutionMode: mode}, false)
	if err != nil {
		return aidto.SendMessageReq{}, WorkbenchAccess{}, err
	}
	var advice strings.Builder
	path, _, _ := strings.Cut(strings.TrimSpace(form.CtxPath), "?")
	path, _, _ = strings.Cut(path, "#")
	if page := strings.TrimSpace(strings.TrimSpace(form.CtxTitle) + " " + path); page != "" {
		advice.WriteString(WrapUntrustedData("current_page", page) + "\n")
	}
	if quote := strings.TrimSpace(form.Quote); quote != "" {
		advice.WriteString(WrapUntrustedData("page_selection", quote) + "\n")
	}
	if form.Writing {
		advice.WriteString("仅当本轮用户明确要求生成多个字段并列出字段名时，严格按指定字段名和顺序只返回 JSON 字符串二维数组，每项为 [字段名,纯文本]，字段名原样保留，不得增减。否则只返回单个字段的纯文本正文。两种情况均不要附解释、代码围栏或 Markdown。")
	}
	return aidto.SendMessageReq{
		SessionKey:       fabSessionKey(uid, form.ProjectID, form.SiteID),
		AllowModelSwitch: true, Input: turn.Input, UserText: input, RuntimeContext: turn.RuntimeContext,
		MemoryContext: turn.Memory, ExecutionMode: mode, TurnAdvice: advice.String(), UserID: uid,
	}, turn.Access, nil
}

func (s *Service) FabHistory(ctx context.Context, uid int64, req *aidto.WorkbenchBootstrapQueryReq, sessions *SessionService) (*aidto.FabHistoryResp, error) {
	scope, err := s.workbenchScope(ctx, uid, req.ProjectID, req.SiteID, false)
	if err != nil {
		return nil, err
	}
	turns, err := sessions.RecentDialogue(ctx, fabSessionKey(uid, scope.project, scope.site), 0, uid)
	if err != nil {
		return nil, err
	}
	if turns == nil {
		turns = []aidto.DialogueTurn{}
	}
	return &aidto.FabHistoryResp{Items: turns}, nil
}
