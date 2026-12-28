package aiservice

import (
	"context"
	"fmt"
	"slices"
	"strings"

	aicontract "go_wp/internal/module/ai/contract"
	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aimodel "go_wp/internal/module/ai/model"
	"go_wp/pkg/enums"
	"go_wp/pkg/web/actor"
)

// WorkbenchAccess 来自本次请求的真实路由授权，不接受浏览器或模型传入。
type WorkbenchAccess struct {
	ReadPages                                                                         bool
	ListProjects, ListSites, ListSkills, RunSkills, ReadKnowledge, ListSessions, Chat bool
}

type workbenchScope struct {
	owner int64
	WorkbenchAccess
	projects            []aidto.WorkbenchProjectItem
	sites               []aidto.WorkbenchSiteItem
	project, site, name string
}

func (s *Service) workbenchScope(ctx context.Context, uid int64, project, site string, listSites bool) (workbenchScope, error) {
	scope := workbenchScope{owner: uid, project: strings.TrimSpace(project), site: strings.TrimSpace(site), projects: []aidto.WorkbenchProjectItem{}, sites: []aidto.WorkbenchSiteItem{}}
	if uid <= 0 {
		return scope, ErrUserRequired
	}
	if id := actor.From(ctx).ID; id != 0 && id != uid {
		return scope, enums.AuthError(enums.ErrPermissionDenied)
	}
	if scope.site != "" && scope.project == "" {
		return scope, ErrInvalidParam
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
		return scope, enums.AuthError(enums.ErrPermissionDenied)
	}
	if !access.ListProjects || !listSites && scope.project == "" {
		return scope, nil
	}
	if s.pages.Context == nil {
		if scope.project == "" {
			return scope, nil
		}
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
		return scope, enums.AuthError(enums.ErrPermissionDenied)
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
				return scope, enums.AuthError(enums.ErrPermissionDenied)
			}
			scope.sites = append(scope.sites, aidto.WorkbenchSiteItem{ID: row.ID, Name: row.Name})
			found = found || row.ID == scope.site
		}
		if !found {
			return scope, enums.AuthError(enums.ErrPermissionDenied)
		}
	} else if scope.site != "" {
		selected, err := s.pages.Context.GetSite(ctx, scope.project, scope.site)
		if err != nil {
			return scope, err
		}
		if selected == nil || selected.ProjectID != scope.project || selected.ID != scope.site {
			return scope, enums.AuthError(enums.ErrPermissionDenied)
		}
	}
	return scope, nil
}

// 账号来自已校验的登录身份或服务端领取的计划，工具参数不能替换请求身份。
func (scope workbenchScope) acting(ctx context.Context) context.Context {
	if actor.From(ctx).ID == 0 && scope.owner > 0 {
		return actor.WithActor(ctx, actor.Actor{ID: scope.owner})
	}
	return ctx
}

func (s *Service) workbenchSkills(ctx context.Context, scope workbenchScope) ([]aidto.WorkbenchSkillItem, error) {
	out := []aidto.WorkbenchSkillItem{}
	if s.pages.Context == nil || !scope.ListSkills || !scope.RunSkills {
		return out, nil
	}
	rows, err := s.pages.Context.ListSkills(scope.acting(ctx), scope.project)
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
		return "", "", ErrInvalidParam
	}
	rows, err := s.workbenchProviders(ctx, provider)
	if err != nil {
		return "", "", err
	}
	key, id, ok := aicontract.PickDefaultChatModel(rows, provider, model)
	if !ok {
		return "", "", aienums.Err(aienums.MsgFabNoModel)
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
	experts, err := s.assistant.expertProfiles(ctx, uid, scope)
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
		Experts:   enabledExperts(experts, skills),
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
	personal, err := tools.authorizedTools(ctx, uid, scope, skills)
	if err != nil {
		return nil, err
	}
	for _, sp := range append(tools.Specs(), personal.specs()...) {
		if sp.Name == "knowledge_search" && !scope.ReadKnowledge {
			continue
		}
		out.Tools = append(out.Tools, aidto.WorkbenchToolItem{Name: sp.Name, Description: sp.Description})
	}
	return out, nil
}

// CreateWorkbenchTask 只允许从界面新建独立任务。复制任务时由 Control 从原任务取得绑定。
func (s *TaskService) CreateWorkbenchTask(ctx context.Context, uid int64, req *aidto.TaskCreateReq) (*aidto.TaskResp, error) {
	if req == nil || req.SessionID != 0 || strings.TrimSpace(req.SourceEntry) == "operation" {
		return nil, ErrInvalidParam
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
			return 0, ErrInvalidParam
		}
		return 0, nil
	}
	task, err := s.Get(ctx, uid, id)
	if err != nil {
		return 0, err
	}
	if task.SourceEntry == "operation" || task.ProjectID != strings.TrimSpace(req.ProjectID) || task.SiteID != strings.TrimSpace(req.SiteID) ||
		(req.SessionID != 0 && task.SessionID != req.SessionID) {
		return 0, enums.AuthError(enums.ErrPermissionDenied)
	}
	return task.SessionID, nil
}

type WorkbenchTurnInput struct {
	Team                                     bool
	RoleMatch                                *aidto.RoleMatch
	ExpertID                                 string
	ExpertVersion                            int64
	ExpertAuto                               bool
	SkillPlan                                []string
	SkillKey, Specialist                     string
	ReviewDraft                              bool
	Goal                                     string
	MemoryCommand                            string
	SkillInput                               string
	Access                                   WorkbenchAccess
	ExecutionMode                            string
	Input, RuntimeContext, Knowledge, Memory string
}

// WithAttachment 角色审阅只读当前材料，不启用商品导入工具上下文。
func (turn WorkbenchTurnInput) WithAttachment(ctx context.Context, name, text string) (context.Context, string) {
	if text == "" || turn.SkillInput != "" {
		return ctx, turn.Input
	}
	if turn.Specialist != "" {
		return ctx, turn.Input + "\n" + FileContext(name, text)
	}
	ctx = WithProductFile(ctx, name, text)
	return ctx, ProductFileContext(ctx, name, text, turn.Goal) + "\n" + turn.Input
}

// WorkbenchInput 由服务端核实作用域和可用技能，再将用户的选择写入模型输入。
func (s *Service) WorkbenchInput(ctx context.Context, uid int64, req *aidto.WorkbenchStreamReq) (WorkbenchTurnInput, error) {
	return s.workbenchInput(ctx, uid, req, true)
}

func (s *Service) workbenchInput(ctx context.Context, uid int64, req *aidto.WorkbenchStreamReq, automatic bool) (WorkbenchTurnInput, error) {
	var turn WorkbenchTurnInput
	turn.Goal = strings.TrimSpace(req.Input)
	checkTarget := req.OperationID == "" && req.BrowserKey == "" && req.AssistMode != "canvas" && req.SkillKey == "" && req.SkillInput == ""
	scope, err := s.workbenchScope(ctx, uid, req.ProjectID, req.SiteID, checkTarget)
	if err != nil {
		return WorkbenchTurnInput{}, err
	}
	if checkTarget {
		if err := s.requireTarget(ctx, scope, req.Input); err != nil {
			return turn, err
		}
	}
	turn.Team = req.AssistMode == "team"
	if automatic || !req.DisableAutoRole {
		choice, err := s.chooseRole(ctx, uid, scope, req)
		if err != nil {
			return turn, err
		}
		// 悬浮助手只复用个人角色。普通对话、导航和原有工具不因内置角色改道。
		if !automatic && choice.id == "" && choice.match.Source != "ambiguous" {
			choice = roleChoice{}
		}
		turn.Specialist = choice.match.Base
		if choice.match.Source != "" && choice.match.Source != "none" || choice.match.Plan != "" {
			turn.Team = turn.Team || choice.match.Plan == "cross" || choice.match.Plan == "review"
			turn.RoleMatch = &choice.match
		}
		turn.ExpertID, turn.ExpertVersion, turn.ExpertAuto = choice.id, choice.version, choice.id != "" && choice.match.Source == "auto"
	}
	if req.ResearchID != "" && (req.FileName != "" || req.FileText != "" || len(req.Images) > 0 || len(req.ImageLabels) > 0 || req.OperationID != "" || req.BrowserKey != "") {
		return turn, ErrInvalidParam
	}
	if materialsOnly(turn.Specialist) {
		turn.Goal = RedactSensitiveText(turn.Goal)
		turn.Input, turn.Access, turn.ExecutionMode = turn.Goal, scope.WorkbenchAccess, ExecModeReadOnly
		return turn, nil
	}
	if op, ok := ctx.Value(operationKey{}).(*operationBinding); ok {
		if op.Scope != operationScope(uid, scope) || op.ID != req.OperationID {
			return turn, ErrInvalidParam
		}
		if op.Expert != "" {
			turn.RoleMatch = &aidto.RoleMatch{Base: op.Expert, Source: "manual", Reason: "manual"}
		}
		if op.Mode == "preview" {
			turn.Goal = op.previewGoal()
		}
		turn.Access = scope.WorkbenchAccess
		turn.Input = turn.Goal
		turn.ExecutionMode = ExecModeConfirm
		return turn, nil
	}
	// 用户单独授权的标签页不参与技能路由、记忆管理、页面生成或工作流。
	if req.BrowserKey != "" || req.BrowserOrigin != "" {
		if !browserKeyPattern.MatchString(req.BrowserKey) || !publicTabOrigin(req.BrowserOrigin) {
			return turn, ErrInvalidParam
		}
		if req.SkillKey != "" || req.SkillInput != "" || req.Workflow != "" || req.AssistMode != "" && req.AssistMode != "standard" {
			return turn, ErrInvalidParam
		}
		turn.Access = scope.WorkbenchAccess
		turn.Input = turn.Goal
		turn.ExecutionMode = NormalizeExecutionMode(req.ExecutionMode)
		return turn, nil
	}
	var b strings.Builder
	if scope.project != "" {
		fmt.Fprintf(&b, "（本次限定工程 %q，projectId=%s，回复正文禁止输出内部 UUID）\n", scope.name, scope.project)
		if scope.site != "" {
			fmt.Fprintf(&b, "（本次限定 siteId=%s，禁止扩大到其他站点）\n", scope.site)
		}
	} else {
		b.WriteString("（当前为个人空间。可分析用户材料，使用已授权个人技能及个人与平台知识。没有选定业务工程，不得假定工程、臆造经营数据或代选目标。业务查询与写入请先让用户明确工程和站点，回复正文禁止输出内部 UUID）\n")
	}
	skill := strings.TrimSpace(req.SkillKey)
	if automatic && turn.Specialist == "" && !turn.Team && skill == "" && req.Workflow == "" && req.SkillInput == "" && req.FileText == "" && len(req.Images) == 0 && req.AssistMode != "canvas" {
		if cmd := parseMemoryDirective(req.Input); cmd.action != "" {
			if NormalizeExecutionMode(req.ExecutionMode) == ExecModeReadOnly {
				return turn, enums.AuthError(enums.ErrPermissionDenied)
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
	if automatic && skill == "" && req.ResearchID == "" && req.Specialist == "" && turn.ExpertID == "" && (turn.Specialist == "" || req.DisableAutoRole) {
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
	if skill != "" || turn.Team || turn.Specialist != "" {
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
			return WorkbenchTurnInput{}, enums.AuthError(enums.ErrPermissionDenied)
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
	if req.AssistMode != "canvas" && skill != auditSkill && turn.ExpertID == "" {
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

// FabInput 和工作台共用授权。网页上下文和选区只给当前轮，不作为用户输入触发工具。
func (s *Service) FabInput(ctx context.Context, uid int64, form *aidto.FabAskFormReq, input string) (aidto.SendMessageReq, WorkbenchAccess, error) {
	if form.Writing && form.Guide || form.Block && !form.Writing {
		return aidto.SendMessageReq{}, WorkbenchAccess{}, ErrInvalidParam
	}
	if form.Guide || form.Writing {
		return s.fabAssistedInput(ctx, uid, form, input)
	}
	mode := ExecModeConfirm
	if form.ReadOnly {
		mode = ExecModeReadOnly
	}
	turn, err := s.workbenchInput(ctx, uid, &aidto.WorkbenchStreamReq{ProjectID: form.ProjectID, SiteID: form.SiteID, Input: input, ExecutionMode: mode, DisableAutoRole: form.DisableAutoRole}, false)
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
	if materialsOnly(turn.Specialist) {
		advice.Reset()
	}
	return aidto.SendMessageReq{
		Specialist: turn.Specialist, ExpertID: turn.ExpertID, ExpertVersion: turn.ExpertVersion, ExpertAuto: turn.ExpertAuto, RoleMatch: turn.RoleMatch,
		SessionKey:       fabSessionKey(uid, form.ProjectID, form.SiteID),
		AllowModelSwitch: true, Input: turn.Input, UserText: turn.Goal, RuntimeContext: turn.RuntimeContext,
		MemoryContext: turn.Memory, ExecutionMode: turn.ExecutionMode, TurnAdvice: advice.String(), UserID: uid,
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
