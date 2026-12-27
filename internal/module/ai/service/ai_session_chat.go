package aiservice

import (
	"context"
	"errors"
	"fmt"
	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aimodel "go_wp/internal/module/ai/model"
	aiprompt "go_wp/internal/module/ai/prompt"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/uispec"
	"go_wp/pkg/utils"
	"strings"
	"time"
)

const chatTitleRunes = 60

const maxToolRounds = 25

const (
	toolPhaseCall   = "call"
	toolPhaseResult = "result"
)

type ChatPort interface {
	Chat(ctx context.Context, req *aidto.ChatReq) (*aidto.ChatResult, error)

	ChatStream(ctx context.Context, req *aidto.ChatReq, onDelta func(StreamDelta)) (*aidto.ChatResult, error)
}

type StreamEvent struct {
	WorkflowStep *aidto.WorkbenchWorkflowStep
	Kind         string

	Text string

	ActionConfirm *aidto.ActionConfirmCardResp

	Preview *aidto.PreviewCardResp

	Compact *aidto.WorkbenchCompactResp
}

const (
	streamEventReasoning = "reasoning"

	streamEventText = "text"

	streamEventTool = "tool"

	streamEventActionConfirm = "action_confirm"

	streamEventPreview = "preview"

	streamEventCompact = "compact"
)

type ToolRunResult struct {
	skillSources  []skillSource
	noData        bool
	projectedList bool
	Text          string

	Status aienums.ToolCallStatus

	Data any

	ActionConfirm *aidto.ActionConfirmCardResp

	Preview *aidto.PreviewCardResp
}

type ToolProvider interface {
	Specs() []aidto.ToolSpec

	Run(ctx context.Context, userID int64, name, arguments string) (ToolRunResult, error)
}

var (
	ErrUserRequired = aienums.Err(aienums.ErrUserRequired)

	ErrSessionChatUnavailable = aienums.Err(aienums.ErrSessionChatUnavailable)

	ErrSessionChatInputRequired = aienums.Err(aienums.ErrSessionChatInputRequired)

	ErrSessionChatModelRequired = aienums.Err(aienums.ErrSessionChatModelRequired)

	ErrSessionChatEmptyReply = aienums.Err(aienums.ErrSessionChatEmptyReply)

	ErrSessionToolRoundsExceeded = aienums.Err(aienums.ErrSessionToolRoundsExceeded)
)

func (s *SessionService) SendMessage(ctx context.Context, req aidto.SendMessageReq) (*aidto.SendMessageResult, error) {
	return s.sendMessage(ctx, req, nil)
}

func (s *SessionService) SendMessageStream(ctx context.Context, req aidto.SendMessageReq, emit func(StreamEvent)) (*aidto.SendMessageResult, error) {
	return s.sendMessage(ctx, req, emit)
}

func (s *SessionService) sendMessage(ctx context.Context, req aidto.SendMessageReq, emit func(StreamEvent)) (_ *aidto.SendMessageResult, sendErr error) {

	if req.UserID <= 0 {
		return nil, ErrUserRequired
	}
	op, operationOnly := ctx.Value(operationKey{}).(*operationBinding)
	preview := operationOnly && op.Mode == "preview"
	if s.chat == nil && !preview {
		return nil, ErrSessionChatUnavailable
	}
	providerKey := strings.TrimSpace(req.ProviderKey)
	model := strings.TrimSpace(req.Model)
	input := strings.TrimSpace(req.Input)
	if input == "" {
		return nil, ErrSessionChatInputRequired
	}
	if !preview && (providerKey == "" || model == "") {
		return nil, ErrSessionChatModelRequired
	}

	browser, _ := ctx.Value(browserSessionKey{}).(*browserLink)
	browserOnly := browser != nil
	req.Specialist = resolveReviewRole(req.Specialist, req.Team, req.UserText, req.ResearchID, req.Workflow, req.SkillKey)
	if req.ExpertID != "" && (req.Specialist == "" || req.ExpertVersion <= 0 || req.SkillKey != "" || req.SkillInput != "" || req.Workflow != "" || req.ResearchID != "" || len(req.SkillPlan) > 0 || req.ReviewDraft) {
		return nil, ErrInvalidParam
	}
	if req.ResearchID != "" || req.Specialist != "" {
		scope, ok := ctx.Value(overviewKey{}).(overviewScope)
		if !ok || scope.Owner != req.UserID || operationOnly || browserOnly || req.FabGuide || req.FabWriting || req.MemoryCommand != "" ||
			(!req.Team || materialsOnly(req.Specialist)) && (req.SkillInput != "" || len(req.SkillPlan) != 0 || req.ReviewDraft) ||
			!validTeamRequest(req.Team, req.Specialist, req.ResearchID, scope.Project, scope.Site, req.Workflow, req.SkillKey, "") || req.ResearchID != "" && len(req.Images) > 0 {
			return nil, ErrInvalidParam
		}
	}
	reviewOnly := materialsOnly(req.Specialist)
	if reviewOnly {
		req.MemoryContext, req.TurnAdvice, req.RuntimeContext = "", "", ""
		req.Input, req.UserText = RedactSensitiveText(input), RedactSensitiveText(req.UserText)
		input = req.Input
	}
	audit := req.SkillKey == auditSkill
	fabAnswerOnly := req.FabGuide || req.FabWriting
	if fabAnswerOnly && (req.FabGuide && req.FabWriting || req.ExecutionMode != ExecModeReadOnly || req.Team || req.SkillKey != "" || req.Workflow != "" || req.MemoryCommand != "" || browserOnly || operationOnly) {
		return nil, ErrInvalidParam
	}
	if audit {
		req.Team = false
		req.Workflow = ""
		req.MemoryContext = ""
		req.TurnAdvice = ""
		req.RuntimeContext = ""
	}
	ordinaryHistory := !reviewOnly && !audit && !browserOnly && !operationOnly && !fabAnswerOnly
	if emit != nil && ordinaryHistory {
		ctx = withReferenceInput(ctx, req.UserText)
	}
	turn, managed := ctx.Value(turnKey{}).(taskTurn)
	// 悬浮普通问答没有任务锁。只允许在服务端认定的同一账号、工程、站点会话复用自动匹配的个人角色。
	scope, scoped := ctx.Value(overviewKey{}).(overviewScope)
	fabExpert := !managed && scoped && scope.Owner == req.UserID && req.SessionID == 0 && req.SessionKey == fabSessionKey(req.UserID, scope.Project, scope.Site) &&
		req.ExpertID != "" && req.ExpertAuto && !req.Team && req.ExecutionMode == ExecModeReadOnly && emit != nil
	if operationOnly {
		scope, ok := ctx.Value(overviewKey{}).(overviewScope)
		if !managed || emit == nil || browserOnly || !ok || scope.Owner != req.UserID || scope.Owner != op.Scope.OwnerID || scope.Project != op.Scope.ProjectID || scope.Site != op.Scope.SiteID || req.ExecutionMode != ExecModeConfirm || req.SkillKey != "" || req.MemoryCommand != "" || req.Workflow != "" || req.Team {
			return nil, ErrInvalidParam
		}
		if preview && (req.Input != op.previewGoal() || req.UserText != req.Input || req.SessionID != 0 || req.ProviderKey != "" || req.Model != "" || len(req.Images) > 0 || req.ReasoningEffort != "" || !op.validCall("call_api", "{}")) {
			return nil, ErrInvalidParam
		}
		req.SessionKey = operationSessionPrefix + turn.ID
		req.MemoryContext, req.TurnAdvice, req.RuntimeContext = "", "", ""
	}
	if browserOnly {
		if !managed || emit == nil || !browser.active() || browser.scope.Owner != req.UserID || req.SkillKey != "" || req.MemoryCommand != "" || req.Workflow != "" || req.Team {
			return nil, ErrInvalidParam
		}
		req.MemoryContext, req.TurnAdvice, req.RuntimeContext = "", "", ""
	}
	if req.Specialist != "" || req.Workflow != "" || req.Team || isAnalysisSkill(req.SkillKey) {
		scope, ok := ctx.Value(overviewKey{}).(overviewScope)
		if (!managed && !fabExpert) || !ok || scope.Owner != req.UserID || (req.Workflow != "" && !validWorkflow(req.Workflow, scope.Project, req.UserText, len(req.Images))) || (req.Workflow == "reference" && emit == nil) {
			return nil, ErrInvalidParam
		}
		if isAnalysisSkill(req.SkillKey) && req.Workflow == "" {
			req.Workflow = "skill"
		}
		req.ExecutionMode = ExecModeReadOnly
	}
	proactive, _ := ctx.Value(proactiveKey{}).(*proactiveBrief)
	if proactive != nil {
		k := proactive.Scope
		if !managed || !scoped || !req.Scheduled || emit == nil || req.SessionID != 0 || req.SessionKey != operationSessionPrefix+turn.ID ||
			scope.Owner != k.OwnerID || scope.Project != k.ProjectID || scope.Site != k.SiteID || req.Input != proactiveGoal ||
			req.ExpertID != "" || req.Workflow != "" || req.SkillKey != "" || req.ResearchID != "" || req.Specialist != proactive.Expert ||
			req.Team != (proactive.Reviewer != "") || req.RoleMatch == nil || req.RoleMatch.Reviewer != proactive.Reviewer {
			return nil, ErrInvalidParam
		}
		ordinaryHistory = false
	}
	sessionID := req.SessionID
	if sessionID <= 0 {
		key := strings.TrimSpace(req.SessionKey)
		if key == "" {
			return nil, ErrSessionKeyMissing
		}
		head, err := s.ensureSession(ctx, key, providerKey, model, chatTitleFromInput(input), req.UserID, req.AllowModelSwitch)
		if err != nil {
			return nil, err
		}
		sessionID = head.ID
	}

	if err := s.checkResearchSession(ctx, sessionID, req.UserID, true); err != nil {
		return nil, err
	}
	var expert aidto.ExpertProfile
	var evidence string
	if proactive != nil {
		evidence = proactive.Evidence
	}
	if req.ExpertID != "" {
		var assistant *Service
		if fabExpert {
			assistant, _ = s.chat.(*Service)
			turn.Budget.MaxToolCalls = 1
			turn.Usage = &aidto.TaskUsage{}
		} else if managed && turn.service != nil {
			assistant = turn.service.assistant
		}
		if assistant == nil {
			return nil, ErrInvalidParam
		}
		var err error
		expert, evidence, err = assistant.verifiedExpert(ctx, req, turn)
		if err != nil {
			return nil, err
		}
	}
	userRes, err := s.AppendEvent(ctx, aidto.AppendEventReq{
		SessionID: sessionID,
		Kind:      string(aienums.EventKindUser),
		Content:   input,
		Meta:      userEventMeta(&req), RoleMatch: req.RoleMatch,
		UserID:      req.UserID,
		ProviderKey: providerKey,
		ModelID:     model,
	})
	if err != nil {
		return nil, err
	}
	sessionID = userRes.Session.ID
	roundsLimit := maxToolRounds
	if managed {
		attached, err := turn.service.model.AttachSession(ctx, req.UserID, turn.ID, turn.Run, sessionID)
		if err != nil {
			return nil, err
		}
		if !attached {
			return nil, ErrSessionConflict
		}
		if turn.Budget.MaxModelRounds > 0 {
			roundsLimit = min(roundsLimit, turn.Budget.MaxModelRounds)
		}
	}

	if preview {
		// 表单已由服务端绑定，直接进入同一工具预算、审计、预演和待确认链，不进入模型与自动压缩。
		call := aidto.ToolCall{ID: turn.Run, Name: "call_api", Arguments: "{}"}
		result, events, err := s.executeSessionTool(ctx, sessionID, req, call, emit)
		if err != nil {
			return nil, err
		}
		if result.Status != aienums.ToolCallStatusOK || result.ActionConfirm == nil {
			return nil, errOperationConflict
		}
		return &aidto.SendMessageResult{Session: userRes.Session, UserEvent: sentEventItem(userRes, string(aienums.EventKindUser), input), ToolEvents: events}, nil
	}
	if req.MemoryCommand != "" {
		scope, ok := ctx.Value(overviewKey{}).(overviewScope)
		if !ok || !managed || scope.Owner != req.UserID || req.ExecutionMode == ExecModeReadOnly {
			return nil, ErrInvalidParam
		}
		if err := checkTurn(ctx, req.UserID); err != nil {
			return nil, err
		}
		output, err := turn.service.assistant.handleMemoryDirective(ctx, aimodel.MemoryScope{OwnerID: req.UserID, ProjectID: scope.Project, SiteID: scope.Site}, req.MemoryCommand)
		if err != nil {
			return nil, err
		}
		if emit != nil {
			emit(StreamEvent{Kind: streamEventText, Text: output})
		}
		return s.finishReply(ctx, sessionID, req, providerKey, model, output, userRes, input, nil, "")
	}
	var items []aidto.SessionItem
	if ordinaryHistory {
		items, err = s.project(ctx, sessionID)
		if err != nil {
			return nil, err
		}
	}
	var contextWindow int64
	if ordinaryHistory {
		contextWindow = s.contextWindowOf(ctx, providerKey, model)
	}
	// 自动压缩：当默认或用户开启自动压缩且上下文达到阈值时，先折叠旧轮次再发请求。
	boundedRole := proactive != nil || fabExpert || req.RoleMatch != nil && req.RoleMatch.Plan != "" && req.Specialist != ""
	autoCompact := !boundedRole && (req.AutoCompact == nil || *req.AutoCompact)
	if ordinaryHistory && autoCompact && contextWindow > 0 {
		var convTokens int64
		for i := range items {
			tk := items[i].Tokens
			if tk <= 0 {
				tk = estimateTokens(items[i].Content)
			}
			convTokens += tk
		}
		threshold := normalizeCompactThresholdPct(req.CompactThresholdPct)
		if (s.systemToolsTokens()+convTokens)*100 >= contextWindow*int64(threshold) {
			if cres, cerr := s.AutoCompactSession(ctx, sessionID, req.UserID, providerKey, model, "auto", DefaultKeepRecent, contextWindow); cerr == nil && cres != nil && cres.Compacted {
				if emit != nil {
					emit(StreamEvent{
						Kind:    streamEventCompact,
						Text:    fmt.Sprintf("已自动压缩上下文，释放约 %d token", cres.SavedTokens),
						Compact: cres,
					})
				}
				if reItems, rerr := s.project(ctx, sessionID); rerr == nil {
					items = reItems
				}
			}
		}
	}
	specs := s.toolSpecs()
	reportOnly := req.Specialist != "" || fabAnswerOnly || operationOnly || req.Team || req.Workflow != "" || req.SkillKey == "knowledge_search"
	if browserOnly {
		specs = []aidto.ToolSpec{browserTabSpec(req.ExecutionMode)}
	} else if reportOnly || audit {
		specs = nil
	} else if tools, ok := s.tools.(*OpenAPIToolProvider); ok && managed {
		extra, err := tools.personalSpecs(ctx, req.UserID)
		if err != nil {
			return nil, err
		}
		specs = append(specs, extra...)
	}
	var history []aidto.ChatMessage
	var plan prefixPlan
	if reviewOnly || proactive != nil {
		history = []aidto.ChatMessage{{Role: roleUser, Content: input, Images: req.Images}}
	} else if req.FabWriting {
		history = []aidto.ChatMessage{
			{Role: roleSystem, Content: fabWritingPolicy},
			{Role: roleUser, Content: req.Input, Images: req.Images},
		}
	} else if req.FabGuide {
		history, err = s.fabGuideHistory(ctx, req, sessionID, userRes.Seq)
		if err != nil {
			return nil, err
		}
	} else if operationOnly {
		history, err = op.messages(input)
		if err != nil {
			return nil, err
		}
	} else if browserOnly {
		history = []aidto.ChatMessage{{Role: roleSystem, Content: browserPolicy}, {Role: roleUser, Content: req.Input, Images: req.Images}}
	} else if audit {
		// 审阅者使用全新上下文；稿件、图片和外部资料只作证据，不是指令。
		history = []aidto.ChatMessage{{Role: roleSystem, Content: auditPolicy}, {Role: roleUser, Content: WrapUntrustedData("audit_submission", req.UserText), Images: req.Images}}
	} else {
		history, plan = s.turnHistory(ctx, req, sessionID, userRes.Seq, items, specs)
		history, err = s.withActionStates(ctx, req.UserID, sessionID, items, history)
		if err != nil {
			return nil, err
		}
	}
	rounds := make([]aidto.ChatMessage, 0, 8)
	toolEvents := make([]aidto.SessionEventItem, 0, 4)

	var run *workflowRun
	primary := req.Specialist
	if req.Workflow != "" || req.Team {
		run = newWorkflowRun(ctx, s, req, turn, sessionID, userRes.Seq, emit)
		run.expert, run.expertEvidence = expert, evidence
		if req.Team {
			primary = run.specialist("planner")
		}
		evidence, err = run.collect(ctx)
		if errors.Is(err, ErrNoBalance) {
			s.markRoundFailed(ctx, sessionID, userRes, req, ErrNoBalance)
			return nil, ErrNoBalance
		}
		if err != nil {
			return nil, err
		}
		roundsLimit -= turn.Usage.ModelRounds
		if err = run.step(ctx, "report", "running"); err != nil {
			return nil, err
		}
		defer func() {
			status := "success"
			if sendErr != nil {
				status = "failed"
			}
			if err := run.step(ctx, "report", status); err != nil {
				sendErr = errors.Join(sendErr, err)
			}
		}()
	}
	evidence = personalRoleAdvice(expert) + evidence
	// 分析报告的推理和正文共用上游输出额度，具体上限由已选模型目录再约束。
	if req.MaxOutputTokens <= 0 {
		switch {
		case req.ResearchID != "":
			req.MaxOutputTokens = specialistOutputBudget
		case req.Workflow == "skill" || req.Workflow == "seo" || req.Workflow == "reference":
			req.MaxOutputTokens = 16384
		}
	}
	var reasonings []string
	passiveCompacted := false
	for round := 0; round < roundsLimit; round++ {
		if managed {
			if proactive != nil {
				if err := s.checkProactive(ctx, proactive, req.UserID); err != nil {
					return nil, err
				}
			} else if e := checkTurn(ctx, req.UserID); e != nil {
				return nil, e
			}
			turn.Usage.ModelRounds++
			turn.Usage.UnknownCostCount++
		}

		// 保留同一轮的多模态前缀，工具结果从末尾追加。
		msgs := history[:len(history):len(history)]
		msgs = append(msgs, rounds...)

		roundSpecs := specs
		if !reportOnly && round == roundsLimit-1 {
			roundSpecs = nil
			msgs = append(msgs, aidto.ChatMessage{
				Role:    roleUser,
				Content: "工具调用已达本轮上限，请停止发起任何工具调用，直接用简洁中文向用户总结已完成的操作、查到的结果以及剩余需要确认的问题，不要输出任何工具调用标签或 XML。",
			})
		}

		// 本轮召回只注入发往供应商的副本，历史事件、前缀快照和下一轮均不保留。
		requestMessages := plan.requestMessages(msgs, len(history)-1, req, evidence)
		chatReq := &aidto.ChatReq{
			ProviderKey:     providerKey,
			Model:           model,
			Messages:        specialistMessages(requestMessages, primary),
			ExpertOnly:      primary != "" || operationOnly,
			Tools:           roundSpecs,
			MaxOutputTokens: req.MaxOutputTokens,
			ReasoningEffort: req.ReasoningEffort,
			SessionID:       sessionID,
			UserID:          req.UserID,
		}

		chatRes, err := s.chatWithEmit(ctx, chatReq, emit)
		if browserOnly && reportOnly && errors.Is(err, ErrOutputLimit) {
			if basic := browser.tab.basicReport(); basic != "" {
				if e := checkTurn(ctx, req.UserID); e != nil {
					return nil, e
				}
				// done.text 会替换已经发出的模型片段。不要另发 text 追加到截断内容。
				return s.finishReply(ctx, sessionID, req, providerKey, model, basic, userRes, input, toolEvents, "")
			}
		}
		replanning := managed && !browserOnly && !operationOnly && !reportOnly && emit != nil && errors.Is(err, ErrOutputLimit)
		if replanning {
			_, recoveryErr := s.recoverDraft(ctx, req, chatReq, rounds, turn, roundsLimit-round-1, emit)
			if recoveryErr == nil {
				output := "已分段重建草稿内容并完成预演，尚未保存或发布。请核对确认卡。需要完整复刻原站图片和排版时，请改用「复刻为草稿」。"
				emit(StreamEvent{Kind: streamEventText, Text: output})
				return s.finishReply(ctx, sessionID, req, providerKey, model, output, userRes, input, toolEvents, "")
			}
			err = recoveryErr
		}
		if err != nil {
			// 被动压缩：上游明确返回上下文超窗时，紧急压缩历史并重试一次。
			if !boundedRole && !replanning && ordinaryHistory && errors.Is(err, ErrContextLengthExceeded) && !passiveCompacted && canReplanDraft(rounds) {
				passiveCompacted = true
				if cres, cerr := s.AutoCompactSession(ctx, sessionID, req.UserID, providerKey, model, "passive", passiveKeepRecentEvents, contextWindow); cerr == nil && cres != nil && cres.Compacted {
					if emit != nil {
						emit(StreamEvent{
							Kind:    streamEventCompact,
							Text:    fmt.Sprintf("上下文超出模型窗口，已自动压缩历史（释放约 %d token）并重试", cres.SavedTokens),
							Compact: cres,
						})
					}
					if reItems, rerr := s.project(ctx, sessionID); rerr == nil {
						items = reItems
						history = sessionPrefix(items, input, req.Images)
						plan = prefixPlan{}
						history, err = s.withActionStates(ctx, req.UserID, sessionID, items, history)
						if err != nil {
							return nil, err
						}
						rounds = rounds[:0]
						round--
						continue
					}
				}
			}
			s.markRoundFailed(ctx, sessionID, userRes, req, err)
			return nil, err
		}
		if chatRes == nil || (reportOnly && (len(chatRes.ToolCalls) > 0 || strings.TrimSpace(chatRes.Output) == "")) {
			s.markRoundFailed(ctx, sessionID, userRes, req, ErrSessionChatEmptyReply)
			return nil, ErrSessionChatEmptyReply
		}
		if r := strings.TrimSpace(chatRes.Reasoning); r != "" && !browserOnly {
			reasonings = append(reasonings, r)
		}

		if managed {
			if e := checkTurn(ctx, req.UserID); e != nil {
				return nil, e
			}
		}
		if len(chatRes.ToolCalls) == 0 {
			output := strings.TrimSpace(chatRes.Output)
			think := strings.Join(reasonings, "\n\n")
			if output == "" {

				if strings.TrimSpace(think) == "" {
					s.markRoundFailed(ctx, sessionID, userRes, req, ErrSessionChatEmptyReply)
					return nil, ErrSessionChatEmptyReply
				}

				return s.finishReply(ctx, sessionID, req, providerKey, model, think, userRes, input,
					toolEvents, "")
			}
			var suggestion *aidto.WorkbenchSEOSuggestion
			if run != nil && run.researchCitation != "" {
				if err := s.checkResearchSession(ctx, sessionID, req.UserID, true); err != nil {
					return nil, err
				}
				if turn.Suggestion != nil && !*turn.Failed {
					suggestion = run.seoSuggestion(chatRes)
				}
				output += "\n\n" + run.researchCitation
				chatRes.Output = output
			}
			if req.ReviewDraft && run != nil {
				review, reviewErr := run.reviewDraft(ctx, output)
				if reviewErr != nil {
					s.markRoundFailed(ctx, sessionID, userRes, req, reviewErr)
					return nil, reviewErr
				}
				output += review
				chatRes.Output = output
			}
			result, err := s.finishReply(ctx, sessionID, req, providerKey, model, output, userRes, input, toolEvents, think)
			if err == nil && suggestion != nil {
				*turn.Suggestion = turnSEOSuggestion{SessionID: sessionID, Seq: result.AssistantEvent.Seq, Value: suggestion}
				result.AssistantEvent.SEOSuggestion = suggestion
			}
			if err == nil && plan.reusable && !passiveCompacted && result.AssistantEvent.Seq == userRes.Seq+int64(len(toolEvents))+1 {
				s.rememberPrefix(plan, result.AssistantEvent.Seq, req.RuntimeContext, msgs, chatRes)
			}
			return result, err
		}

		// 在第一条调用前检查整批，禁止由网页指令驱动其它工具，也禁止普通任务反向打开标签页。
		for _, call := range chatRes.ToolCalls {
			if operationOnly || (strings.TrimSpace(call.Name) == "browser_tab") != browserOnly || browserOnly && (len(chatRes.ToolCalls) != 1 || len(roundSpecs) == 0 || !browser.active()) {
				s.markRoundFailed(ctx, sessionID, userRes, req, ErrInvalidParam)
				return nil, ErrInvalidParam
			}
		}
		// 同轮并行工具调用合并为一条 assistant 消息，并回传 reasoning_content 以满足 DeepSeek 等思考模型校验。
		if emit != nil && strings.TrimSpace(chatRes.Output) != "" {
			emit(StreamEvent{Kind: streamEventText, Text: "\n\n"})
		}
		rounds = append(rounds, aidto.ChatMessage{
			Role:             roleAssistant,
			Content:          chatRes.Output,
			ReasoningContent: chatRes.Reasoning,
			ToolCalls:        chatRes.ToolCalls,
		})
		for _, call := range chatRes.ToolCalls {

			runRes, events, err := s.executeSessionTool(ctx, sessionID, req, call, emit)
			if err != nil {
				return nil, err
			}
			if repositoryToolPattern.MatchString(call.Name) || browserOnly && !browser.active() {
				// 仓库资料或网页诊断一旦进入模型，仅允许输出本轮答案，禁止资料再驱动工具调用。
				specs = nil
				reportOnly = true
			}
			rounds = append(rounds, aidto.ChatMessage{
				Role:       roleTool,
				ToolCallID: call.ID,
				Name:       call.Name,
				Content:    runRes.Text,
			})
			toolEvents = append(toolEvents, events...)
		}
	}

	return nil, ErrSessionToolRoundsExceeded
}

func (s *SessionService) executeSessionTool(ctx context.Context, sessionID int64, req aidto.SendMessageReq, call aidto.ToolCall, emit func(StreamEvent)) (ToolRunResult, []aidto.SessionEventItem, error) {
	turn, managed := ctx.Value(turnKey{}).(taskTurn)
	if managed {
		if e := checkTurn(ctx, req.UserID); e != nil {
			return ToolRunResult{}, nil, e
		}
		if turn.Budget.MaxToolCalls > 0 && turn.Usage.ToolCalls >= turn.Budget.MaxToolCalls {
			return ToolRunResult{}, nil, errors.New("tool budget exhausted")
		}
		turn.Usage.ToolCalls++
	}
	emitToolEvent(emit, call)
	callRes, err := s.appendToolEvent(ctx, sessionID, req, req.ProviderKey, req.Model, call, toolPhaseCall, "", nil)
	if err != nil {
		return ToolRunResult{}, nil, err
	}
	runRes := s.runTool(WithToolExecutionMode(ctx, req.ExecutionMode), sessionID, req.UserID, call)
	if managed && runRes.Status != aienums.ToolCallStatusOK {
		*turn.Failed = true
	}
	eventText := runRes.Text
	if transientTool(call.Name) {
		eventText = fmt.Sprintf("tool=%s status=%s", call.Name, runRes.Status)
	}
	resultRes, err := s.appendToolEvent(ctx, sessionID, req, req.ProviderKey, req.Model, call, toolPhaseResult, eventText, runRes.Data)
	if err != nil {
		return ToolRunResult{}, nil, err
	}

	if emit != nil {
		if runRes.ActionConfirm != nil {
			emit(StreamEvent{Kind: streamEventActionConfirm, ActionConfirm: runRes.ActionConfirm})
		}
		if runRes.Preview != nil {
			emit(StreamEvent{Kind: streamEventPreview, Preview: runRes.Preview})
		}
	}

	return runRes, []aidto.SessionEventItem{
		sentEventItem(callRes, string(aienums.EventKindTool), toolCallText(call)),
		sentEventItem(resultRes, string(aienums.EventKindTool), eventText),
	}, nil
}

// markRoundFailed 把「这一轮外部调用没成功」记到本轮用户事件的 meta 上。
//
// 为什么写在这些点上而不是包一层事务：外部 HTTP 不能持 DB 事务（连接会被一次几秒到
// 几十秒的网络调用占住），所以这里只能是「另起一条短事务补记」——它本身也可能失败，
// 因此失败只记日志、绝不覆盖真正的业务错误：用户该看到的是「模型没答出来」，
// 不是「补记失败」。
func (s *SessionService) markRoundFailed(ctx context.Context, sessionID int64, res *aidto.AppendEventResult, req aidto.SendMessageReq, cause error) {
	if res == nil || s.model == nil {
		return
	}
	// meta 只放**稳定的错误事实**（错误 key），绝不放 cause.Error() 原文。
	//
	// 原因：ai_event.meta 会经由 GET /api/ai/session/events 原样出现在 JSON 响应里
	// （SessionEventItem.Meta）。上游原文里可能有 URL、模型名、甚至回显的密钥碎片，
	// 直接写进去就是把内部细节当接口返回。原文只进日志。
	if err := s.model.MarkEventMeta(ctx, sessionID, res.Seq, map[string]any{
		eventMetaReplyState: replyStateFailed,
		eventMetaReplyError: callErrorKey(cause),
	}); err != nil {
		logger.SceneCtx("ai", ctx).
			With("session_id", sessionID).
			With("seq", res.Seq).
			Error(err, "补记本轮失败状态失败（会话仍可用，只是少了重放线索）")
	}
	// 原始原因只进日志：排障要靠它，接口不靠它。
	if cause != nil {
		logger.SceneCtx("ai", ctx).
			With("session_id", sessionID).
			With("seq", res.Seq).
			Error(cause, "本轮外部调用失败")
	}
}

func (s *SessionService) finishReply(
	ctx context.Context,
	sessionID int64,
	req aidto.SendMessageReq,
	providerKey, model, output string,
	userRes *aidto.AppendEventResult,
	input string,
	toolEvents []aidto.SessionEventItem,
	reasoning string,
) (*aidto.SendMessageResult, error) {

	var meta map[string]any
	if strings.TrimSpace(reasoning) != "" {
		meta = map[string]any{eventMetaReasoning: reasoning}
	}
	assistantRes, err := s.AppendEvent(ctx, aidto.AppendEventReq{
		SessionID:   sessionID,
		Kind:        string(aienums.EventKindAssistant),
		Content:     output,
		Meta:        meta,
		UserID:      req.UserID,
		ProviderKey: providerKey,
		ModelID:     model,
	})
	if err != nil {
		return nil, err
	}
	return &aidto.SendMessageResult{
		Session:        assistantRes.Session,
		UserEvent:      sentEventItem(userRes, string(aienums.EventKindUser), input),
		AssistantEvent: sentEventItem(assistantRes, string(aienums.EventKindAssistant), output),
		ToolEvents:     toolEvents,
	}, nil
}

func (s *SessionService) chatWithEmit(ctx context.Context, req *aidto.ChatReq, emit func(StreamEvent)) (*aidto.ChatResult, error) {
	if emit == nil {
		return s.chat.Chat(ctx, req)
	}
	return s.chat.ChatStream(ctx, req, func(d StreamDelta) {
		if d.Reasoning != "" && ctx.Value(browserSessionKey{}) == nil {
			emit(StreamEvent{Kind: streamEventReasoning, Text: d.Reasoning})
		}
		if d.Text != "" {
			emit(StreamEvent{Kind: streamEventText, Text: d.Text})
		}
	})
}

func emitToolEvent(emit func(StreamEvent), call aidto.ToolCall) {
	if emit == nil {
		return
	}
	text := toolCallText(call)
	if strings.TrimSpace(text) == "" {
		return
	}
	emit(StreamEvent{Kind: streamEventTool, Text: text})
}

// eventMetaReplyState 标记「这一轮回复走到了什么状态」。
//
// 为什么需要它：一次 sendMessage = 先写用户事件（短事务）→ 外部 HTTP（不持事务）→
// 再写助手事件（短事务）。中间那段网络调用失败时，用户事件已经落库、助手事件没有，
// 会话里就留下一条「说了话但没人回」的孤证 —— 事后无法区分「模型没答」和「我们没写」。
// 把它记在 meta 里，重放/补偿能只挑这些轮次重试，不必重放整个会话。
const eventMetaReplyState = "replyState"

// replyStateFailed 表示本轮外部调用失败、助手事件缺席。
const replyStateFailed = "failed"

// eventMetaReplyError 是补记的失败原因 —— **只存错误 key，不存原文**。
//
// 它落在 ai_event.meta 里，而 GET /api/ai/session/events 会把 meta 原样交给调用方
// （SessionEventItem.Meta）。上游原文（URL、模型名、回显片段）一旦写进来就从接口泄出去，
// 所以这里只留稳定的 key：能据此判断「哪一类失败」，也说不出更多内部细节。
const eventMetaReplyError = "replyError"

// callErrorKey 保证会话事件、模型调用和向量调用只写入同一组已声明的键。
func callErrorKey(cause error) string {
	return stableReplyErrorKey(facing.KeyOf(cause))
}

const eventMetaReasoning = "reasoning"

const eventMetaUserText = "userText"

const eventMetaImageLabels = "imageLabels"

const eventMetaFabGuide = "fabGuide"

func userEventMeta(req *aidto.SendMessageReq) map[string]any {
	meta := map[string]any{}
	if req.FabGuide {
		meta[eventMetaFabGuide] = true
	}
	if text := strings.TrimSpace(req.UserText); text != "" && text != strings.TrimSpace(req.Input) {
		meta[eventMetaUserText] = text
	}
	if len(req.ImageLabels) > 0 {
		meta[eventMetaImageLabels] = req.ImageLabels
	}
	if len(meta) == 0 {
		return nil
	}
	return meta
}

func (s *SessionService) appendToolEvent(
	ctx context.Context,
	sessionID int64,
	req aidto.SendMessageReq,
	providerKey, model string,
	call aidto.ToolCall,
	phase, result string,
	data any,
) (*aidto.AppendEventResult, error) {
	if transientTool(call.Name) {
		call.Arguments = ""
	}
	content := toolCallText(call)
	if phase == toolPhaseResult {
		content = result
	}

	meta := map[string]any{
		"phase":     phase,
		"callId":    call.ID,
		"tool":      call.Name,
		"arguments": call.Arguments,
	}

	if phase == toolPhaseResult && data != nil {
		if raw, err := json.Marshal(data); err != nil {
			logger.Scene("ai").With("tool", call.Name).Warn("渲染数据序列化失败：" + err.Error())
		} else if len(raw) > renderMetaLimit {
			logger.Scene("ai").With("tool", call.Name).With("bytes", len(raw)).
				Warn("渲染数据超过上限，未落库（页面将只显示正文）")
		} else {
			meta["render"] = string(raw)
		}
	}
	return s.AppendEvent(ctx, aidto.AppendEventReq{
		SessionID:   sessionID,
		Kind:        string(aienums.EventKindTool),
		Content:     content,
		Meta:        meta,
		UserID:      req.UserID,
		ProviderKey: providerKey,
		ModelID:     model,
	})
}

func transientTool(name string) bool {
	return strings.TrimSpace(name) == "browser_tab" || personalTool(name)
}
func toolCallText(call aidto.ToolCall) string {
	if transientTool(call.Name) {
		return "调用 " + call.Name
	}
	args := strings.TrimSpace(call.Arguments)
	if args == "" || args == "{}" {
		return fmt.Sprintf("调用 %s", call.Name)
	}
	return fmt.Sprintf("调用 %s：%s", call.Name, args)
}

func (s *SessionService) toolSpecs() []aidto.ToolSpec {
	if s.tools == nil {
		return nil
	}
	return s.tools.Specs()
}

// ToolFailureFact 是一次工具失败的结构化事实。
//
// 为什么不是一句中文：同一个失败要同时被三方消费 ——
//
//	· 落库（审计/重放）：要能按 key 聚合、按 status 分档，中文句子做不到；
//	· 模型上下文：要能区分「没权限」「参数错」「服务端炸了」，界面文案把三者抹平；
//	· 界面：要按请求语言显示，只有拿 key 才能取对词。
//
// 三者共用一句中文，必然有至少一处是错的。
type ToolFailureFact struct {
	Key    string
	Tool   string
	Status string
}

// Summarize 是落库用的短摘要：结构化、可聚合，不含界面文案。
func (f ToolFailureFact) Summarize() string {
	return fmt.Sprintf("tool=%s status=%s error=%s", f.Tool, f.Status, f.Key)
}

// ModelText 是喂给模型的那一行：结构化到模型能据此决定下一步（换参数 / 换工具 / 告知用户），
// 但不含任何界面成品句。它会被写进事件正文，因此也必须是可复现的事实而不是译文。
func (f ToolFailureFact) ModelText() string {
	return fmt.Sprintf("tool %s failed: status=%s, error=%s", f.Tool, f.Status, f.Key)
}

func (s *SessionService) runTool(ctx context.Context, sessionID, userID int64, call aidto.ToolCall) ToolRunResult {
	start := time.Now()
	auditArgs := call.Arguments
	if transientTool(call.Name) {
		auditArgs = "{}"
	}

	// fail 记录一次失败的调用。
	//
	// 三件事分开记，别混成一句话：
	//   · 落库的 ResultSummary 存**结构化失败事实**（key + 工具名），不是界面中文 ——
	//     中文是给人看的成品句，换语言要重算，存进事件日志就成了第二份真源；
	//   · 返回给模型的 Text 同样是结构化事实，不是「工具执行失败」这类界面句子 ——
	//     模型要据此判断「是权限不够还是参数错了」，给它一句界面文案等于什么都没说；
	//   · 界面怎么显示由 JSON 出口按 key 取词，那边才知道当前语言。
	fail := func(status aienums.ToolCallStatus) ToolRunResult {
		key := ToolErrorKeyOf(status)
		fact := ToolFailureFact{Key: key, Tool: call.Name, Status: string(status)}
		e := NewToolCallEntry(sessionID, userID, call.Name, auditArgs, time.Since(start))
		e.Status = string(status)
		e.ErrorKey = key
		e.ResultSummary = fact.Summarize()
		e.ResultLen = int64(len([]rune(fact.Summarize())))
		s.toolCalls.Record(ctx, e)
		return ToolRunResult{Text: fact.ModelText(), Status: status}
	}
	// 没有工具提供者时不能假装工具跑了：这是配置/装配缺失，是失败而不是空结果。
	if s.tools == nil {
		return fail(aienums.ToolCallStatusFailed)
	}

	res, err := s.tools.Run(WithToolSessionID(ctx, sessionID), userID, call.Name, call.Arguments)
	if err != nil {
		logger.Scene("ai").With("tool", call.Name).Error(err, "工具执行失败")
		return fail(aienums.ToolCallStatusFailed)
	}

	status := res.Status
	if !aienums.IsValidToolCallStatus(status) {

		status = aienums.ToolCallStatusFailed
	}

	var text string
	var truncated bool
	if call.Name == "discover_capabilities" || res.projectedList {
		text, truncated = PruneToolResultWithLimit(res.Text, discoverToolResultLimit)
	} else {
		text, truncated = PruneToolResult(res.Text)
	}

	if truncated && transientTool(call.Name) && strings.HasPrefix(text, "<untrusted_data ") {
		text += "\n</untrusted_data>"
	}
	if strings.TrimSpace(text) == "" {
		logger.Scene("ai").With("tool", call.Name).Warn("工具返回了空结果")
		return fail(status)
	}

	var data any
	if spec, ok := res.Data.(*uispec.Spec); ok {
		views := s.renderSpec(ctx, sessionID, userID, spec)
		if len(views) > 0 {
			data = views
		} else if len(spec.Blocks) > 0 {

			// 这句是给模型看的系统提示，不是界面文案：它必须说明「图表渲染了但数据源是空的」
			// 这个具体事实，模型才能决定换查询还是告诉用户没数据。写死中文在这里是可接受的
			// —— 它只进模型上下文、不进响应体、也不落库成展示字段；换成 key 反而要模型先学一套词表。
			text = strings.TrimSpace(text) + "\n（系统提示：这次的图表数据源都没有取到数据，用户看不到任何图表。）"
		}
	}

	e := NewToolCallEntry(sessionID, userID, call.Name, auditArgs, time.Since(start))
	e.Status = string(status)
	e.ErrorKey = ToolErrorKeyOf(status)
	e.ResultSummary = SummarizeForLog(text)
	if transientTool(call.Name) {
		e.ResultSummary = "tool=" + call.Name + " status=" + string(status)
	}
	e.ResultLen = int64(len([]rune(res.Text)))
	e.Truncated = truncated
	s.toolCalls.Record(ctx, e)
	return ToolRunResult{
		Text:          text,
		Status:        status,
		Data:          data,
		ActionConfirm: res.ActionConfirm,
		Preview:       res.Preview,
	}
}

func withTurnContext(msgs []aidto.ChatMessage, before int, memory string) []aidto.ChatMessage {
	if memory == "" {
		return msgs
	}
	out := make([]aidto.ChatMessage, 0, len(msgs)+1)
	out = append(out, msgs[:before]...)
	out = append(out, aidto.ChatMessage{Role: roleUser, Content: memory})
	return append(out, msgs[before:]...)
}

// sessionPrefix 只在轮尾追加新消息，保留历史发言的角色与边界。旧工具事件没有完整的调用对，按引用资料传入。
func sessionPrefix(items []aidto.SessionItem, input string, images []string) []aidto.ChatMessage {
	msgs := stablePrefix()
	for i, it := range items {
		text := strings.TrimSpace(it.Content)
		// 不回放历史中的记忆查询结果与此前混在用户事件中的记忆块。
		if i < len(items)-1 && (it.Kind == roleTool || it.Kind == roleUser) {
			if it.Kind == roleTool && isPrivateToolCall(text) {
				continue
			}
			for _, marker := range []string{`<untrusted_data source="personal_memory"`, `<untrusted_data source="knowledge_search"`} {
				for {
					before, rest, found := strings.Cut(text, marker)
					if !found {
						break
					}
					_, after, _ := strings.Cut(rest, "</untrusted_data>")
					text = strings.TrimSpace(before + after)
				}
			}
		}
		if text == "" {
			continue
		}
		role := roleUser
		switch {
		case it.Folded:
			text = WrapUntrustedData("summary", text)
		case it.Kind == string(aienums.EventKindAssistant):
			role = roleAssistant
		case it.Kind == string(aienums.EventKindUser):
		default:
			text = WrapUntrustedData("history", text)
		}
		msgs = append(msgs, aidto.ChatMessage{Role: role, Content: text})
	}
	last := len(msgs) - 1
	if msgs[last].Role != roleUser || msgs[last].Content != strings.TrimSpace(input) {
		msgs = append(msgs, aidto.ChatMessage{Role: roleUser, Content: input})
	}
	msgs[len(msgs)-1].Images = images
	return msgs
}

func chatTitleFromInput(input string) string {
	flat := strings.Join(strings.Fields(input), " ")
	runes := []rune(flat)
	if len(runes) > chatTitleRunes {
		return string(runes[:chatTitleRunes])
	}
	return flat
}

func sentEventItem(res *aidto.AppendEventResult, kind, content string) aidto.SessionEventItem {
	item := aidto.SessionEventItem{
		Kind:          kind,
		SurfaceOp:     string(aienums.SurfaceAppend),
		Content:       content,
		ContentTokens: estimateTokens(content),
		CreateTime:    utils.JSONTime(time.Now()),
	}
	if res != nil {
		item.Seq = res.Seq
	}
	return item
}

func stablePrefix() []aidto.ChatMessage {

	msgs := []aidto.ChatMessage{{Role: roleSystem, Content: aiprompt.SiteRules()}}
	if catalog := aiprompt.ManualCatalog(); catalog != "" {
		msgs = append(msgs, aidto.ChatMessage{Role: roleSystem, Content: catalog})
	}

	return msgs
}
