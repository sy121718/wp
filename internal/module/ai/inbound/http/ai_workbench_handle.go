package aihttp

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"go_wp/internal/middleware/builtin"
	aicontract "go_wp/internal/module/ai/contract"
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
	svc      *aiservice.Service
	sessions *aiservice.SessionService
	tasks    *aiservice.TaskService
	tools    *aiservice.OpenAPIToolProvider
	wbCtx    aicontract.WorkbenchContextPort
}

func (h *aiWorkbenchHandle) Bootstrap(c *web.Ctx) (any, error) {
	ctx := c.Request().Context()
	uid := int64(builtin.CurrentUserID(c))
	projectID := strings.TrimSpace(c.Request().URL.Query().Get("projectId"))
	siteID := strings.TrimSpace(c.Request().URL.Query().Get("siteId"))

	providers := []aidto.Provider{}
	if h.svc != nil {
		if list, err := h.svc.ListWorkbenchProviders(ctx); err == nil {
			providers = list
		}
	}
	defProv, defModel, _ := aicontract.PickDefaultChatModel(providers, "", "")

	toolItems := []aidto.WorkbenchToolItem{}
	if h.tools != nil {
		for _, sp := range h.tools.Specs() {
			toolItems = append(toolItems, aidto.WorkbenchToolItem{
				Name:        sp.Name,
				Description: sp.Description,
			})
		}
	}

	projects := []aidto.WorkbenchProjectItem{}
	skills := []aidto.WorkbenchSkillItem{}
	if h.wbCtx != nil {
		if ps, err := h.wbCtx.ListProjects(ctx); err == nil {
			for _, p := range ps {
				projects = append(projects, aidto.WorkbenchProjectItem{ID: p.ID, Name: p.Name})
			}
		}
		// 未限定具体工程时，仅临时借用首个工程 ID 读取内置技能目录，不强迫前端锁定默认工程。
		skillProjectID := projectID
		if skillProjectID == "" && len(projects) > 0 {
			skillProjectID = projects[0].ID
		}
		if skillProjectID != "" {
			if sks, err := h.wbCtx.ListSkills(ctx, skillProjectID); err == nil {
				for _, sk := range sks {
					skills = append(skills, aidto.WorkbenchSkillItem{
						Key:         sk.Key,
						Name:        sk.Name,
						Description: sk.Description,
						Tools:       sk.Tools,
					})
				}
			}
		}
	}

	var suggested []string
	if uid > 0 && h.tasks != nil {
		if rows, err := h.tasks.SuggestPrompts(ctx, uid, projectID, siteID, 4); err == nil {
			suggested = rows
		}
	}

	return &aidto.WorkbenchBootstrapResp{
		Providers:        providers,
		DefaultProvider:  defProv,
		DefaultModel:     defModel,
		Tools:            toolItems,
		Skills:           skills,
		Projects:         projects,
		SuggestedPrompts: suggested,
		ReasoningLevels: []string{
			aiservice.ReasoningEffortAuto,
			aiservice.ReasoningEffortLow,
			aiservice.ReasoningEffortMedium,
			aiservice.ReasoningEffortHigh,
			aiservice.ReasoningEffortXHigh,
		},
		ExecutionModes: []string{
			aiservice.ExecModeReadOnly,
			aiservice.ExecModeConfirm,
			aiservice.ExecModeDraftOnly,
			aiservice.ExecModeFull,
		},
	}, nil
}

func (h *aiWorkbenchHandle) Context(c *web.Ctx) (any, error) {
	uid := int64(builtin.CurrentUserID(c))
	if uid <= 0 {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidToken), http.StatusUnauthorized)
	}
	q, err := binding.Query[aidto.WorkbenchContextQueryReq](c)
	if err != nil {
		return nil, err
	}
	if h.sessions == nil {
		return nil, facing.WithStatus(facing.New(aienums.ErrSessionChatUnavailable), http.StatusServiceUnavailable)
	}
	var win int64
	if h.svc != nil && (strings.TrimSpace(q.ProviderKey) != "" || strings.TrimSpace(q.Model) != "") {
		win = h.svc.ContextWindowOf(c.Request().Context(), q.ProviderKey, q.Model)
	}
	return h.sessions.ContextStatus(c.Request().Context(), q.SessionID, uid, q.ProviderKey, q.Model, win)
}

func (h *aiWorkbenchHandle) Compact(c *web.Ctx) (any, error) {
	uid := int64(builtin.CurrentUserID(c))
	if uid <= 0 {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidToken), http.StatusUnauthorized)
	}
	req, err := binding.JSON[aidto.WorkbenchCompactReq](c)
	if err != nil {
		return nil, err
	}
	if h.sessions == nil {
		return nil, facing.WithStatus(facing.New(aienums.ErrSessionChatUnavailable), http.StatusServiceUnavailable)
	}
	var win int64
	if h.svc != nil && (strings.TrimSpace(req.ProviderKey) != "" || strings.TrimSpace(req.Model) != "") {
		win = h.svc.ContextWindowOf(c.Request().Context(), req.ProviderKey, req.Model)
	}
	return h.sessions.AutoCompactSession(c.Request().Context(), req.SessionID, uid, req.ProviderKey, req.Model, "manual", aiservice.DefaultKeepRecent, win)
}

func (h *aiWorkbenchHandle) TaskTurns(c *web.Ctx) (any, error) {
	uid := int64(builtin.CurrentUserID(c))
	if uid <= 0 {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidToken), http.StatusUnauthorized)
	}
	taskID := strings.TrimSpace(c.Param("id"))
	task, err := h.tasks.Get(c.Request().Context(), uid, taskID)
	if err != nil {
		return nil, err
	}
	items := []aidto.SessionEventItem{}
	var ctxStatus *aidto.SessionContextStatusResp
	var telemetry *aidto.SessionTelemetryResp
	if task.SessionID > 0 && h.sessions != nil {
		if rows, lerr := h.sessions.VisibleEvents(c.Request().Context(), task.SessionID, uid); lerr == nil {
			items = rows
		}
		if cs, cerr := h.sessions.ContextStatus(c.Request().Context(), task.SessionID, uid, "", "", 0); cerr == nil {
			ctxStatus = cs
		}
		if tl, terr := h.sessions.SessionTelemetry(c.Request().Context(), task.SessionID, uid); terr == nil {
			telemetry = tl
		}
	}
	return &aidto.WorkbenchTurnsResp{
		Task:      task,
		SessionID: task.SessionID,
		Items:     items,
		Context:   ctxStatus,
		Telemetry: telemetry,
	}, nil
}

// Rewind 回退当前会话最后一轮对话（append-only 隐藏，不删审计行）。
func (h *aiWorkbenchHandle) Rewind(c *web.Ctx) (any, error) {
	uid := int64(builtin.CurrentUserID(c))
	if uid <= 0 {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidToken), http.StatusUnauthorized)
	}
	req, err := binding.JSON[aidto.WorkbenchRewindReq](c)
	if err != nil {
		return nil, err
	}
	if h.sessions == nil {
		return nil, facing.WithStatus(facing.New(aienums.ErrSessionChatUnavailable), http.StatusServiceUnavailable)
	}
	sessionID := req.SessionID
	if sessionID <= 0 && strings.TrimSpace(req.TaskID) != "" && h.tasks != nil {
		if task, gerr := h.tasks.Get(c.Request().Context(), uid, strings.TrimSpace(req.TaskID)); gerr == nil && task != nil {
			sessionID = task.SessionID
		}
	}
	var win int64
	if h.svc != nil && (strings.TrimSpace(req.ProviderKey) != "" || strings.TrimSpace(req.Model) != "") {
		win = h.svc.ContextWindowOf(c.Request().Context(), req.ProviderKey, req.Model)
	}
	return h.sessions.RewindLastTurn(c.Request().Context(), sessionID, uid, req.ProviderKey, req.Model, win)
}

// Export 导出当前会话的完整 JSON（任务、会话、上下文、遥测、全部事件、模型调用与工具调用流水），供复盘分析。
func (h *aiWorkbenchHandle) Export(c *web.Ctx) {
	uid := int64(builtin.CurrentUserID(c))
	if uid <= 0 {
		c.Writer().WriteHeader(http.StatusUnauthorized)
		return
	}
	q, err := binding.Query[aidto.WorkbenchExportQueryReq](c)
	if err != nil {
		c.Writer().WriteHeader(http.StatusBadRequest)
		return
	}
	if h.sessions == nil {
		c.Writer().WriteHeader(http.StatusServiceUnavailable)
		return
	}
	ctx := c.Request().Context()
	var task *aidto.TaskResp
	sessionID := q.SessionID
	if strings.TrimSpace(q.TaskID) != "" && h.tasks != nil {
		t, gerr := h.tasks.Get(ctx, uid, strings.TrimSpace(q.TaskID))
		if gerr != nil {
			c.Writer().WriteHeader(http.StatusNotFound)
			return
		}
		task = t
		if sessionID <= 0 {
			sessionID = t.SessionID
		}
	}
	if sessionID <= 0 {
		c.Writer().WriteHeader(http.StatusBadRequest)
		return
	}
	data, eerr := h.sessions.ExportSession(ctx, sessionID, uid, task, 0)
	if eerr != nil {
		c.Writer().WriteHeader(http.StatusNotFound)
		return
	}
	payload, merr := json.MarshalIndent(data, "", "  ")
	if merr != nil {
		c.Writer().WriteHeader(http.StatusInternalServerError)
		return
	}
	filename := fmt.Sprintf("ai-session-%d.json", sessionID)
	c.Writer().Header().Set("Content-Type", "application/json; charset=utf-8")
	c.Writer().Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	c.Writer().Header().Set("Cache-Control", "no-store")
	c.Writer().WriteHeader(http.StatusOK)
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
	if input == "" {
		writeWorkbenchStreamError(c, response.MsgText(c, facing.Msg{Key: aienums.MsgFabEmptyInput}))
		return
	}
	ctx := c.Request().Context()
	if h.sessions == nil || h.svc == nil {
		writeWorkbenchStreamError(c, response.MsgText(c, facing.Msg{Key: aienums.MsgFabNoModel}))
		return
	}

	providerKey := strings.TrimSpace(req.ProviderKey)
	model := strings.TrimSpace(req.Model)
	if providerKey == "" || model == "" {
		list, _ := h.svc.ListWorkbenchProviders(ctx)
		defP, defM, ok := aicontract.PickDefaultChatModel(list, providerKey, model)
		if !ok {
			writeWorkbenchStreamError(c, response.MsgText(c, facing.Msg{Key: aienums.MsgFabNoModel}))
			return
		}
		providerKey, model = defP, defM
	}

	rawImgs, _ := json.Marshal(req.Images)
	rawLabels, _ := json.Marshal(req.ImageLabels)
	images, labels, imgErr := parseFabImages(string(rawImgs), string(rawLabels))
	if imgErr != nil {
		writeWorkbenchStreamError(c, response.MsgText(c, facing.Msg{Key: imgErr.Key}))
		return
	}

	// 工作台的流式任务可能超过普通短请求的写超时，仍保留有限截止时间。
	_ = http.NewResponseController(c.Writer()).SetWriteDeadline(time.Now().Add(11 * time.Minute))
	advice, adviceErr := h.svc.WorkbenchAdvice(ctx, uid, req, providerKey, model)
	var instructions string
	if adviceErr == nil {
		instructions, adviceErr = h.svc.PageInstructions(ctx, uid, req.AssistMode, req.ProjectID, input)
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
	taskID := strings.TrimSpace(req.TaskID)
	sessionID := req.SessionID
	if taskID == "" && h.tasks != nil {
		created, cerr := h.tasks.Create(ctx, uid, &aidto.TaskCreateReq{
			SessionID:   sessionID,
			ProjectID:   strings.TrimSpace(req.ProjectID),
			SiteID:      strings.TrimSpace(req.SiteID),
			SourceEntry: "home_workbench",
			Goal:        input,
		})
		if cerr != nil || created == nil {
			writeWorkbenchStreamError(c, response.MsgText(c, facing.Msg{Key: aienums.MsgFabFailed}))
			return
		} else {
			taskID = created.ID
		}
	} else if taskID != "" && h.tasks != nil {
		task, gerr := h.tasks.Get(ctx, uid, taskID)
		if gerr != nil || task.ProjectID != strings.TrimSpace(req.ProjectID) || task.SiteID != strings.TrimSpace(req.SiteID) {
			writeWorkbenchStreamError(c, response.MsgText(c, facing.Msg{Key: aienums.MsgFabFailed}))
			return
		}
		if sessionID <= 0 && task.SessionID > 0 {
			sessionID = task.SessionID
		}
	}

	if taskID != "" && h.tasks != nil {
		ctx, err = h.tasks.BeginTurn(ctx, uid, taskID, sessionID)
		if err != nil {
			writeWorkbenchStreamError(c, response.MsgText(c, facing.Msg{Key: aienums.MsgFabFailed}))
			return
		}
	}
	flush := workbenchStreamFlusher(c)
	flush(aidto.WorkbenchStreamChunk{
		Kind:        "meta",
		TaskID:      taskID,
		SessionID:   sessionID,
		ProviderKey: providerKey,
		Model:       model,
	})

	ctx = aiservice.WithOverview(ctx, uid, req.ProjectID, req.SiteID)
	ctx = aiservice.WithToolModel(ctx, providerKey, model)
	execMode := aiservice.NormalizeExecutionMode(req.ExecutionMode)
	composedInput := h.composeWorkbenchInput(ctx, uid, req, execMode, input)
	if sessionID <= 0 {
		if memCtx := h.svc.RecallMemoryContext(ctx, uid, req.ProjectID, req.SiteID, input); memCtx != "" {
			composedInput = memCtx + "\n" + composedInput
		}
	}
	if req.FileText != "" {
		ctx = aiservice.WithProductFile(ctx, req.FileName, req.FileText)
		composedInput = aiservice.ProductFileContext(ctx, req.FileName, req.FileText, input) + "\n" + composedInput
	}
	if req.AssistMode == "team" {
		flush(aidto.WorkbenchStreamChunk{Kind: "advice", Text: advice})
		advice = aiservice.TeamContext(advice)
	}
	streamCtx, cancel := aiservice.DetachedTurn(ctx)
	connected := true
	defer cancel()

	hasPendingConfirm := false
	sessionKey := ""
	if sessionID <= 0 {
		if taskID != "" {
			sessionKey = "wb-task:" + taskID
		} else {
			sessionKey = fabSessionKeyOf(uid)
		}
	}

	res, serr := h.sessions.SendMessageStream(streamCtx, aidto.SendMessageReq{
		SessionID:           sessionID,
		SessionKey:          sessionKey,
		ProviderKey:         providerKey,
		Model:               model,
		AllowModelSwitch:    true,
		Input:               composedInput,
		TurnAdvice:          instructions + advice,
		UserText:            input,
		Images:              images,
		ImageLabels:         labels,
		ReasoningEffort:     strings.TrimSpace(req.ReasoningEffort),
		ExecutionMode:       execMode,
		AutoCompact:         req.AutoCompact,
		CompactThresholdPct: req.CompactThresholdPct,
		UserID:              uid,
	}, func(ev aiservice.StreamEvent) {
		if ev.ActionConfirm != nil {
			hasPendingConfirm = true
		}
		if connected && !flush(aidto.WorkbenchStreamChunk{
			Kind:          ev.Kind,
			TaskID:        taskID,
			SessionID:     sessionID,
			Text:          ev.Text,
			ActionConfirm: ev.ActionConfirm,
			Preview:       ev.Preview,
			Compact:       ev.Compact,
		}) {
			connected = false
		}
	})
	ctx = context.WithoutCancel(ctx)

	if serr != nil {
		if h.tasks != nil && taskID != "" {
			_ = h.tasks.MarkTurnOutcome(context.WithoutCancel(ctx), uid, taskID, aiservice.TaskStatusFailed, serr.Error())
		}
		msg := response.MsgText(c, facing.Msg{Key: aienums.MsgFabFailed})
		if serr == aiservice.ErrContextLengthExceeded {
			msg = "上下文超出当前模型窗口上限，且自动压缩未能释放足够空间。请新建任务或切换更大窗口模型。"
		}
		flush(aidto.WorkbenchStreamChunk{Kind: "error", TaskID: taskID, Text: msg})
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
		Kind:        "done",
		TaskID:      taskID,
		SessionID:   finalSessionID,
		ProviderKey: providerKey,
		Model:       model,
		Text:        strings.TrimSpace(res.AssistantEvent.Content),
		Context:     ctxStatus,
		Telemetry:   telemetry,
	})
}

func (h *aiWorkbenchHandle) composeWorkbenchInput(ctx context.Context, uid int64, req *aidto.WorkbenchStreamReq, execMode, input string) string {
	var b strings.Builder
	proj := strings.TrimSpace(req.ProjectID)
	site := strings.TrimSpace(req.SiteID)
	note := strings.TrimSpace(req.ContextNote)
	skillKey := strings.TrimSpace(req.SkillKey)
	if proj != "" {
		projName := ""
		if h.wbCtx != nil {
			if ps, err := h.wbCtx.ListProjects(ctx); err == nil {
				for _, p := range ps {
					if p.ID == proj {
						projName = strings.TrimSpace(p.Name)
						break
					}
				}
			}
		}
		if projName != "" {
			b.WriteString("（本次按站点「" + projName + "」筛选，接口参数 projectId=" + proj + "，回复用户时仅称呼「" + projName + "」，禁止露出 UUID）\n")
		} else {
			b.WriteString("（本次已指定筛选作用域，回复正文禁止输出任何内部 UUID）\n")
		}
		if site != "" {
			b.WriteString("（siteId=" + site + "，回复正文禁止输出内部 UUID）\n")
		}
	} else {
		b.WriteString("（后台全局管理视角，未限定单一站点；若具体接口需要 projectId，可先查 GET /api/v1/projects 或按目标站点传入，回复正文禁止输出任何内部 UUID）\n")
	}
	switch execMode {
	case aiservice.ExecModeFull:
		b.WriteString("（执行模式：完全权限——写操作将直接执行，无需人工确认卡；请端到端完成任务，仅在遇到无法继续的阻塞或缺少必要业务字段时询问用户）\n")
	case aiservice.ExecModeReadOnly:
		b.WriteString("（执行模式：仅查询——禁止写操作）\n")
	case aiservice.ExecModeDraftOnly:
		b.WriteString("（执行模式：仅草稿——允许草稿与预览写入，禁止发布和删除）\n")
	default:
		b.WriteString("（执行模式：预演确认——写操作先预演并生成确认卡）\n")
	}
	if note != "" {
		b.WriteString("（附加上下文：" + note + "）\n")
	}
	if skillKey != "" {
		b.WriteString(fmt.Sprintf("（优先使用技能：%s）\n", skillKey))
		if skillKey == "knowledge_search" && h.wbCtx != nil && h.svc.CanReadKnowledge(ctx, uid) {
			skillProj := proj
			if skillProj == "" {
				if ps, err := h.wbCtx.ListProjects(ctx); err == nil && len(ps) == 1 {
					skillProj = ps[0].ID
				}
			}
			if skillProj != "" {
				params, _ := json.Marshal(map[string]any{"query": input, "limit": 5})
				if out, err := h.wbCtx.RunSkill(ctx, skillProj, skillKey, string(params), uint64(uid)); err == nil && strings.TrimSpace(out) != "" {
					b.WriteString("（知识检索结果：\n" + out + "\n）\n")
				}
			}
		}
	}
	b.WriteString(input)
	return b.String()
}

func workbenchStreamFlusher(c *web.Ctx) func(aidto.WorkbenchStreamChunk) bool {
	c.Writer().Header().Set("Content-Type", "text/event-stream")
	c.Writer().Header().Set("Cache-Control", "no-cache")
	c.Writer().Header().Set("Connection", "keep-alive")
	c.Writer().Header().Set("X-Accel-Buffering", "no")
	c.Writer().WriteHeader(http.StatusOK)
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
