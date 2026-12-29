package aihttp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"go_wp/internal/middleware/builtin"
	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aiservice "go_wp/internal/module/ai/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

type aiWorkbenchHandle struct {
	daily    aiservice.DailyRunner
	svc      *aiservice.Service
	sessions *aiservice.SessionService
	tasks    *aiservice.TaskService
	tools    *aiservice.OpenAPIToolProvider
}

func (h *aiWorkbenchHandle) Bootstrap(c *web.Ctx) (any, error) {
	q, err := binding.Query[aidto.WorkbenchBootstrapQueryReq](c)
	if err != nil {
		return nil, err
	}
	return h.tasks.WorkbenchBootstrap(c.Context(), userID(c), q, h.tools)
}

func (h *aiWorkbenchHandle) Context(c *web.Ctx) (any, error) {
	uid := int64(builtin.CurrentUserID(c))
	if uid <= 0 {
		return nil, enums.AuthError(enums.ErrInvalidToken)
	}
	q, err := binding.Query[aidto.WorkbenchContextQueryReq](c)
	if err != nil {
		return nil, err
	}
	if h.sessions == nil {
		return nil, aienums.WorkbenchUnavailable()
	}
	var win int64
	if h.svc != nil && (strings.TrimSpace(q.ProviderKey) != "" || strings.TrimSpace(q.Model) != "") {
		win = h.svc.ContextWindowOf(c.Context(), q.ProviderKey, q.Model)
	}
	return h.sessions.ContextStatus(c.Context(), q.SessionID, uid, q.ProviderKey, q.Model, win)
}

func (h *aiWorkbenchHandle) Compact(c *web.Ctx) (any, error) {
	uid := int64(builtin.CurrentUserID(c))
	if uid <= 0 {
		return nil, enums.AuthError(enums.ErrInvalidToken)
	}
	req, err := binding.JSON[aidto.WorkbenchCompactReq](c)
	if err != nil {
		return nil, err
	}
	if h.sessions == nil {
		return nil, aienums.WorkbenchUnavailable()
	}
	var win int64
	if h.svc != nil && (strings.TrimSpace(req.ProviderKey) != "" || strings.TrimSpace(req.Model) != "") {
		win = h.svc.ContextWindowOf(c.Context(), req.ProviderKey, req.Model)
	}
	return h.sessions.AutoCompactSession(c.Context(), req.SessionID, uid, req.ProviderKey, req.Model, "manual", aiservice.DefaultKeepRecent, win)
}

func (h *aiWorkbenchHandle) TaskTurns(c *web.Ctx) (any, error) {
	uid := int64(builtin.CurrentUserID(c))
	if uid <= 0 {
		return nil, enums.AuthError(enums.ErrInvalidToken)
	}
	return h.tasks.TaskTurns(c.Context(), uid, c.Param("id"), h.sessions)
}

// Rewind 回退当前会话最后一轮对话（append-only 隐藏，不删审计行）。
func (h *aiWorkbenchHandle) Rewind(c *web.Ctx) (any, error) {
	uid := int64(builtin.CurrentUserID(c))
	if uid <= 0 {
		return nil, enums.AuthError(enums.ErrInvalidToken)
	}
	req, err := binding.JSON[aidto.WorkbenchRewindReq](c)
	if err != nil {
		return nil, err
	}
	if h.sessions == nil {
		return nil, aienums.WorkbenchUnavailable()
	}
	sessionID := req.SessionID
	if sessionID <= 0 && strings.TrimSpace(req.TaskID) != "" && h.tasks != nil {
		if task, gerr := h.tasks.Get(c.Context(), uid, strings.TrimSpace(req.TaskID)); gerr == nil && task != nil {
			sessionID = task.SessionID
		}
	}
	var win int64
	if h.svc != nil && (strings.TrimSpace(req.ProviderKey) != "" || strings.TrimSpace(req.Model) != "") {
		win = h.svc.ContextWindowOf(c.Context(), req.ProviderKey, req.Model)
	}
	return h.sessions.RewindLastTurn(c.Context(), sessionID, uid, req.ProviderKey, req.Model, win)
}

// Export 导出当前会话的完整 JSON（任务、会话、上下文、遥测、全部事件、模型调用与工具调用流水），供复盘分析。
func (h *aiWorkbenchHandle) Export(c *web.Ctx) {
	uid := int64(builtin.CurrentUserID(c))
	if uid <= 0 {
		c.WriteHeader(http.StatusUnauthorized)
		return
	}
	q, err := binding.Query[aidto.WorkbenchExportQueryReq](c)
	if err != nil {
		c.WriteHeader(http.StatusBadRequest)
		return
	}
	if h.sessions == nil {
		c.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	ctx := c.Context()
	var task *aidto.TaskResp
	sessionID := q.SessionID
	if strings.TrimSpace(q.TaskID) != "" && h.tasks != nil {
		t, gerr := h.tasks.Get(ctx, uid, strings.TrimSpace(q.TaskID))
		if gerr != nil {
			c.WriteHeader(http.StatusNotFound)
			return
		}
		task = t
		if sessionID <= 0 {
			sessionID = t.SessionID
		}
	}
	if sessionID <= 0 {
		c.WriteHeader(http.StatusBadRequest)
		return
	}
	data, eerr := h.sessions.ExportSession(ctx, sessionID, uid, task, 0)
	if eerr != nil {
		c.WriteHeader(http.StatusNotFound)
		return
	}
	payload, merr := json.MarshalIndent(data, "", "  ")
	if merr != nil {
		c.WriteHeader(http.StatusInternalServerError)
		return
	}
	filename := fmt.Sprintf("ai-session-%d.json", sessionID)
	c.SetHeader("Content-Type", "application/json; charset=utf-8")
	c.SetHeader("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	c.WriteHeader(http.StatusOK)
	_, _ = c.Writer().Write(payload)
}

// Stream 是首页 AI 工作台的真实 SSE 流式执行入口（串联供应商/模型/思考力度/权限档位/上下文压缩/技能与任务状态）。
func (h *aiWorkbenchHandle) Stream(c *web.Ctx) {
	uid := int64(builtin.CurrentUserID(c))
	if uid <= 0 {
		writeWorkbenchStreamError(c, response.MsgText(c, facing.Msg{Key: aienums.MsgFabFailed}))
		return
	}
	req, err := binding.JSON[aidto.WorkbenchStreamReq](c)
	if err != nil {
		writeWorkbenchStreamError(c, response.MsgText(c, facing.Msg{Key: aienums.MsgFabEmptyInput}))
		return
	}
	input := strings.TrimSpace(req.Input)
	if input == "" && req.OperationMode != "preview" {
		writeWorkbenchStreamError(c, response.MsgText(c, facing.Msg{Key: aienums.MsgFabEmptyInput}))
		return
	}
	ctx := c.Context()
	if h.sessions == nil || h.svc == nil || h.tasks == nil {
		writeWorkbenchStreamError(c, response.MsgText(c, facing.Msg{Key: aienums.MsgFabNoModel}))
		return
	}

	var providerKey, model string
	if req.OperationMode != "preview" {
		providerKey, model, err = h.svc.ResolveWorkbenchModel(ctx, req.ProviderKey, req.Model)
		if err != nil {
			writeWorkbenchStreamError(c, response.FailureText(c, aiErrScene, err))
			return
		}
	}

	rawImgs, _ := json.Marshal(req.Images)
	rawLabels, _ := json.Marshal(req.ImageLabels)
	images, labels, imgErr := parseFabImages(string(rawImgs), string(rawLabels))
	if imgErr != nil {
		writeWorkbenchStreamError(c, response.MsgText(c, facing.Msg{Key: imgErr.Key}))
		return
	}

	req.Images, req.ImageLabels = images, labels
	taskID := strings.TrimSpace(req.TaskID)
	sessionID, err := h.tasks.WorkbenchSession(ctx, uid, req)
	if err != nil {
		writeWorkbenchStreamError(c, response.FailureText(c, aiErrScene, err))
		return
	}

	ctx, err = h.tools.BindOperation(ctx, uid, req)
	if err != nil {
		writeWorkbenchStreamError(c, response.FailureText(c, aiErrScene, err))
		return
	}
	turn, err := h.svc.WorkbenchInput(ctx, uid, req)
	if err != nil {
		writeWorkbenchStreamError(c, response.FailureText(c, aiErrScene, err))
		return
	}
	ctx = aiservice.WithWorkbenchAccess(ctx, turn.Access)
	ctx, closeBrowser, err := h.svc.OpenWorkbenchBrowser(ctx, uid, req)
	if err != nil {
		writeWorkbenchStreamError(c, response.FailureText(c, aiErrScene, err))
		return
	}
	defer closeBrowser()
	// 工作台的流式任务可能超过普通短请求的写超时，仍保留有限截止时间。
	_ = http.NewResponseController(c.Writer()).SetWriteDeadline(time.Now().Add(11 * time.Minute))
	var advice string
	var adviceErr error
	if req.OperationID == "" && req.BrowserKey == "" && turn.Specialist == "" && turn.SkillInput == "" && turn.MemoryCommand == "" {
		advice, adviceErr = h.svc.WorkbenchAdvice(ctx, uid, req, providerKey, model)
	}
	var instructions string
	if req.OperationID == "" && req.BrowserKey == "" && adviceErr == nil && req.ResearchID == "" && turn.Specialist == "" && req.Workflow == "" && turn.SkillKey == "" && turn.MemoryCommand == "" {
		instructions, adviceErr = h.svc.PageInstructions(ctx, uid, req.AssistMode, req.ProjectID, input)
	}
	if errors.Is(adviceErr, aiservice.ErrNoBalance) {
		workbenchStreamFlusher(c)(workbenchTurnFailure(c, taskID, adviceErr))
		return
	}
	if adviceErr != nil {
		workbenchStreamFlusher(c)(aidto.WorkbenchStreamChunk{Kind: "assist_error"})
		return
	}
	if req.AssistMode == "canvas" {
		flush := workbenchStreamFlusher(c)
		flush(aidto.WorkbenchStreamChunk{Kind: "text", Text: advice})
		flush(aidto.WorkbenchStreamChunk{Kind: "done"})
		return
	}
	if taskID == "" {
		created, cerr := h.tasks.Create(ctx, uid, &aidto.TaskCreateReq{
			ProjectID:   strings.TrimSpace(req.ProjectID),
			SiteID:      strings.TrimSpace(req.SiteID),
			SourceEntry: "home_workbench",
			Goal:        turn.Goal,
		})
		if cerr != nil || created == nil {
			writeWorkbenchStreamError(c, response.MsgText(c, facing.Msg{Key: aienums.MsgFabFailed}))
			return
		}
		taskID = created.ID
	}

	ctx, err = h.tasks.BeginTurn(ctx, uid, taskID, sessionID)
	if err != nil {
		writeWorkbenchStreamError(c, response.FailureText(c, aiErrScene, err))
		return
	}
	flush := workbenchStreamFlusher(c)
	flush(aidto.WorkbenchStreamChunk{
		Kind:        "meta",
		TaskID:      taskID,
		SessionID:   sessionID,
		ProviderKey: providerKey,
		Model:       model,
	})

	if turn.RoleMatch != nil {
		flush(aidto.WorkbenchStreamChunk{Kind: "role_match", TaskID: taskID, SessionID: sessionID, RoleMatch: turn.RoleMatch})
	}
	ctx = aiservice.WithOverview(ctx, uid, req.ProjectID, req.SiteID)
	ctx = aiservice.WithToolModel(ctx, providerKey, model)
	ctx, composedInput := turn.WithAttachment(ctx, req.FileName, req.FileText)
	streamCtx, cancel := aiservice.DetachedTurn(ctx)
	connected := true
	defer cancel()

	hasPendingConfirm := false
	sessionKey := ""
	if sessionID == 0 {
		sessionKey = "wb-task:" + taskID
	}

	res, serr := h.sessions.SendMessageStream(streamCtx, aidto.SendMessageReq{
		SessionID:        sessionID,
		SessionKey:       sessionKey,
		ProviderKey:      providerKey,
		Model:            model,
		AllowModelSwitch: true,
		Input:            composedInput,
		RuntimeContext:   turn.RuntimeContext,
		MemoryContext:    turn.Memory,
		TurnAdvice:       turn.Knowledge + instructions + advice,
		UserText:         turn.Goal,
		Images:           images,
		ImageLabels:      labels,
		ReasoningEffort:  strings.TrimSpace(req.ReasoningEffort),
		ExecutionMode:    turn.ExecutionMode,
		SkillKey:         turn.SkillKey, SkillPlan: turn.SkillPlan, ReviewDraft: turn.ReviewDraft, MemoryCommand: turn.MemoryCommand, SkillInput: turn.SkillInput,
		Workflow: req.Workflow, Team: turn.Team,
		ResearchID: req.ResearchID, Specialist: turn.Specialist,
		RoleMatch: turn.RoleMatch, ExpertID: turn.ExpertID, ExpertVersion: turn.ExpertVersion, ExpertAuto: turn.ExpertAuto,
		AutoCompact:         req.AutoCompact,
		CompactThresholdPct: req.CompactThresholdPct,
		UserID:              uid,
	}, func(ev aiservice.StreamEvent) {
		if ev.ActionConfirm != nil {
			hasPendingConfirm = true
		}
		if connected && !flush(aidto.WorkbenchStreamChunk{
			Kind:          ev.Kind,
			WorkflowStep:  ev.WorkflowStep,
			TaskID:        taskID,
			SessionID:     sessionID,
			Text:          ev.Text,
			ActionConfirm: ev.ActionConfirm,
			Preview:       ev.Preview,
			Compact:       ev.Compact,
		}) {
			connected = false
			closeBrowser()
		}
	})
	ctx = context.WithoutCancel(ctx)

	if serr != nil {
		if h.tasks != nil && taskID != "" {
			_ = h.tasks.MarkTurnOutcome(context.WithoutCancel(ctx), uid, taskID, aiservice.TaskStatusFailed, serr.Error())
		}
		flush(workbenchTurnFailure(c, taskID, serr))
		return
	}

	finalSessionID := res.Session.ID
	if h.tasks != nil && taskID != "" {

		nextStatus := aiservice.TaskStatusCompleted
		if hasPendingConfirm {
			nextStatus = aiservice.TaskStatusWaitingConfirm
		}
		if e := h.tasks.MarkTurnOutcome(ctx, uid, taskID, nextStatus, res.AssistantEvent.Content); e != nil {
			flush(aidto.WorkbenchStreamChunk{Kind: "error", Text: response.MsgText(c, facing.Msg{Key: aienums.MsgFabFailed})})
			return
		}
	}

	var ctxStatus *aidto.SessionContextStatusResp
	if cs, cerr := h.sessions.ContextStatus(ctx, finalSessionID, uid, providerKey, model, h.svc.ContextWindowOf(ctx, providerKey, model)); cerr == nil {
		ctxStatus = cs
		flush(aidto.WorkbenchStreamChunk{Kind: "context", TaskID: taskID, SessionID: finalSessionID, Context: cs})
	}
	var telemetry *aidto.SessionTelemetryResp
	if tl, terr := h.sessions.SessionTelemetry(ctx, finalSessionID, uid); terr == nil {
		telemetry = tl
	}
	flush(aidto.WorkbenchStreamChunk{
		Kind:          "done",
		TaskID:        taskID,
		SessionID:     finalSessionID,
		ProviderKey:   providerKey,
		Model:         model,
		Text:          strings.TrimSpace(res.AssistantEvent.Content),
		SEOSuggestion: res.AssistantEvent.SEOSuggestion,
		Context:       ctxStatus,
		Telemetry:     telemetry,
	})
}

func workbenchStreamFlusher(c *web.Ctx) func(aidto.WorkbenchStreamChunk) bool {
	c.SetHeader("Content-Type", "text/event-stream")
	web.SetNoCache(c.Header())
	c.SetHeader("Connection", "keep-alive")
	c.SetHeader("X-Accel-Buffering", "no")
	c.WriteHeader(http.StatusOK)
	_ = web.Flush(c.Writer())

	return func(chunk aidto.WorkbenchStreamChunk) bool {
		payload, err := json.Marshal(chunk)
		if err != nil {
			return true
		}
		if _, werr := c.Writer().Write([]byte("data: " + string(payload) + "\n\n")); werr != nil {
			return false
		}
		_ = web.Flush(c.Writer())
		return true
	}
}

func writeWorkbenchStreamError(c *web.Ctx, text string) {
	flush := workbenchStreamFlusher(c)
	flush(aidto.WorkbenchStreamChunk{Kind: "error", Text: text})
}

func workbenchTurnFailure(c *web.Ctx, taskID string, err error) aidto.WorkbenchStreamChunk {
	var msg string
	switch {
	case errors.Is(err, aiservice.ErrNoBalance):
		msg = response.ResolveFailure(c, aienums.StatusOf(aienums.ErrNoBalance), aiErrScene, aiservice.ErrNoBalance).Message
	case errors.Is(err, aiservice.ErrRoleProtocol):
		msg = response.FailureText(c, aiErrScene, err)
	case errors.Is(err, aiservice.ErrOutputLimit):
		msg = response.ResolveFailure(c, aienums.StatusOf(aienums.ErrOutputLimit), aiErrScene, aiservice.ErrOutputLimit).Message
	case errors.Is(err, aiservice.ErrContextLengthExceeded):
		msg = response.ResolveFailure(c, aienums.StatusOf(aienums.ErrContextLimit), aiErrScene, aienums.Err(aienums.ErrContextLimit)).Message
	default:
		msg = response.MsgText(c, facing.Msg{Key: aienums.MsgFabFailed})
	}
	return aidto.WorkbenchStreamChunk{Kind: "error", TaskID: taskID, Text: msg}
}

func (h *aiWorkbenchHandle) Target(c *web.Ctx) (any, error) {
	req, err := binding.Form[aidto.WorkbenchTargetReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.WorkbenchTarget(c.Context(), userID(c), req)
}
