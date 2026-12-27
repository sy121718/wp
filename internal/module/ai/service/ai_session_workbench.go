package aiservice

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"gorm.io/gorm"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aimodel "go_wp/internal/module/ai/model"
	aiprompt "go_wp/internal/module/ai/prompt"
	"go_wp/pkg/logger"
	"go_wp/pkg/utils"
)

const (
	defaultContextWindowTokens = 128000
	defaultCompactThresholdPct = 80
	minCompactThresholdPct     = 50
	maxCompactThresholdPct     = 95
	compactSummaryMaxOutput    = 1200
	passiveKeepRecentEvents    = 2
)

type contextWindowProvider interface {
	ContextWindowOf(ctx context.Context, providerKey, model string) int64
}

func (s *SessionService) contextWindowOf(ctx context.Context, providerKey, model string) int64 {
	if s != nil && s.chat != nil {
		if p, ok := s.chat.(contextWindowProvider); ok {
			if n := p.ContextWindowOf(ctx, providerKey, model); n > 0 {
				return n
			}
		}
	}
	return defaultContextWindowTokens
}

func (s *SessionService) systemToolsTokens() int64 {
	total := estimateTokens(aiprompt.SiteRules()) + estimateTokens(aiprompt.ManualCatalog())
	specs := s.toolSpecs()
	if len(specs) > 0 {
		for _, sp := range specs {
			total += estimateTokens(sp.Name) + estimateTokens(sp.Description) + estimateTokens(string(sp.Parameters)) + 16
		}
		if total < 1200 {
			total = 1200
		}
	}
	return total
}

func normalizeCompactThresholdPct(v int) int {
	if v <= 0 {
		return defaultCompactThresholdPct
	}
	if v < minCompactThresholdPct {
		return minCompactThresholdPct
	}
	if v > maxCompactThresholdPct {
		return maxCompactThresholdPct
	}
	return v
}

// ContextStatus 计算指定会话在当前模型下的上下文窗口明细与可压缩预估。
func (s *SessionService) ContextStatus(ctx context.Context, sessionID, ownerID int64, providerKey, model string, contextWindow int64) (*aidto.SessionContextStatusResp, error) {
	var sess *aimodel.AISessionEntity
	var items []aidto.SessionItem
	if sessionID > 0 && s != nil && s.model != nil {
		var err error
		sess, err = s.model.FindSessionByID(ctx, sessionID)
		if err != nil {
			return nil, err
		}
		if sess == nil || (ownerID > 0 && sess.CreateBy != ownerID) {
			return nil, ErrSessionNotFound
		}
		if err := s.checkScopedSession(ctx, sess, ownerID); err != nil {
			return nil, err
		}
		items, err = s.project(ctx, sessionID)
		if err != nil {
			return nil, err
		}
	}
	return s.contextStatus(ctx, sess, items, providerKey, model, contextWindow), nil
}

func (s *SessionService) contextStatus(ctx context.Context, sess *aimodel.AISessionEntity, items []aidto.SessionItem, providerKey, model string, contextWindow int64) *aidto.SessionContextStatusResp {
	out := &aidto.SessionContextStatusResp{
		ProviderKey:       strings.TrimSpace(providerKey),
		Model:             strings.TrimSpace(model),
		ContextWindow:     contextWindow,
		SystemToolsTokens: s.systemToolsTokens(),
	}
	if sess != nil {
		out.SessionID = sess.ID
		out.CompactCount = sess.CompactCount
		if out.ProviderKey == "" {
			out.ProviderKey = sess.ProviderKey
		}
		if out.Model == "" {
			out.Model = sess.ModelID
		}
		var conv int64
		for i := range items {
			tk := items[i].Tokens
			if tk <= 0 {
				tk = estimateTokens(items[i].Content)
			}
			conv += tk
		}
		out.ConversationTokens = conv

		plan := foldPlanFor(sess.ID, items, DefaultKeepRecent)
		out.CanCompact = plan.Worthwhile
		out.EstimatedSave = plan.EstimatedSave
		out.Reason = plan.Reason
	}
	if contextWindow <= 0 || (sess != nil && providerKey == "" && model == "") {
		out.ContextWindow = s.contextWindowOf(ctx, out.ProviderKey, out.Model)
	}

	out.UsedTokens = out.SystemToolsTokens + out.ConversationTokens
	if out.ContextWindow > 0 {
		avail := out.ContextWindow - out.UsedTokens
		if avail < 0 {
			avail = 0
		}
		out.AvailableTokens = avail
		pct := float64(out.UsedTokens) * 100 / float64(out.ContextWindow)
		if pct > 100 {
			pct = 100
		}
		out.UsedPct = math.Round(pct*10) / 10
	}
	return out
}

// AutoCompactSession 执行主动 / 自动 / 被动三种触发来源的上下文摘要折叠。
func (s *SessionService) AutoCompactSession(ctx context.Context, sessionID, ownerID int64, providerKey, model, trigger string, keepRecent int, contextWindow int64) (*aidto.WorkbenchCompactResp, error) {
	if trigger == "" {
		trigger = "manual"
	}
	if keepRecent <= 0 {
		keepRecent = DefaultKeepRecent
	}
	if sessionID <= 0 {
		ctxStatus, _ := s.ContextStatus(ctx, 0, ownerID, providerKey, model, contextWindow)
		return &aidto.WorkbenchCompactResp{Compacted: false, Trigger: trigger, Reason: FoldReasonNoSegment, Context: ctxStatus}, nil
	}

	plan, err := s.FoldPlan(ctx, aidto.FoldPlanReq{SessionID: sessionID, KeepRecent: keepRecent}, ownerID)
	if err != nil {
		return nil, err
	}
	if trigger == "passive" && plan.Reason == FoldReasonNoSegment && keepRecent > passiveKeepRecentEvents {
		plan, err = s.FoldPlan(ctx, aidto.FoldPlanReq{SessionID: sessionID, KeepRecent: passiveKeepRecentEvents}, ownerID)
		if err != nil {
			return nil, err
		}
	}

	canProceed := plan.FromSeq > 0 && plan.ToSeq >= plan.FromSeq && (plan.Worthwhile || (trigger == "passive" && plan.SegmentTokens > 0))
	if !canProceed {
		ctxStatus, _ := s.ContextStatus(ctx, sessionID, ownerID, providerKey, model, contextWindow)
		return &aidto.WorkbenchCompactResp{
			Compacted: false,
			Trigger:   trigger,
			Reason:    plan.Reason,
			Context:   ctxStatus,
		}, nil
	}

	summary := s.summarizeForFold(ctx, ownerID, sessionID, providerKey, model, plan.Excerpt, trigger)
	if strings.TrimSpace(summary) == "" {
		ctxStatus, _ := s.ContextStatus(ctx, sessionID, ownerID, providerKey, model, contextWindow)
		return &aidto.WorkbenchCompactResp{
			Compacted: false,
			Trigger:   trigger,
			Reason:    "summary_empty",
			Context:   ctxStatus,
		}, nil
	}

	if _, err := s.Fold(ctx, aidto.FoldReq{
		SessionID: sessionID,
		FromSeq:   plan.FromSeq,
		ToSeq:     plan.ToSeq,
		Summary:   summary,
		UserID:    ownerID,
	}, ownerID); err != nil {
		return nil, err
	}

	ctxStatus, _ := s.ContextStatus(ctx, sessionID, ownerID, providerKey, model, contextWindow)
	saved := plan.EstimatedSave
	if saved < 0 {
		saved = 0
	}
	return &aidto.WorkbenchCompactResp{
		Compacted:   true,
		Trigger:     trigger,
		SavedTokens: saved,
		Context:     ctxStatus,
	}, nil
}

func (s *SessionService) summarizeForFold(ctx context.Context, ownerID, sessionID int64, providerKey, model, excerpt, trigger string) string {
	excerpt = strings.TrimSpace(excerpt)
	if excerpt == "" {
		return ""
	}
	if s.chat != nil && strings.TrimSpace(providerKey) != "" && strings.TrimSpace(model) != "" {
		res, err := s.chat.Chat(ctx, &aidto.ChatReq{
			ProviderKey: providerKey,
			Model:       model,
			SessionID:   sessionID,
			UserID:      ownerID,
			Messages: []aidto.ChatMessage{
				{
					Role:    roleSystem,
					Content: "请把以下历史对话压缩为简洁、可继续执行的事实摘要。保留已确认结论、关键 ID、路径、金额、待办与未解决约束，不要编造内容。",
				},
				{Role: roleUser, Content: excerpt},
			},
			MaxOutputTokens: compactSummaryMaxOutput,
		})
		if err == nil && res != nil && strings.TrimSpace(res.Output) != "" {
			return strings.TrimSpace(res.Output)
		}
		if err != nil {
			logger.SceneCtx("ai", ctx).With("session_id", sessionID).With("trigger", trigger).Warn("摘要折叠调用模型失败，改用结构化摘录兜底")
		}
	}
	// 被动超窗兜底或模型暂不可用时，保留截断后的结构化事实摘录，确保压缩可恢复。
	runes := []rune(excerpt)
	if len(runes) > 1200 {
		excerpt = string(runes[:1200]) + "…"
	}
	return fmt.Sprintf("（系统摘要 · %s）\n%s", trigger, excerpt)
}

type sessionCallLogLister interface {
	ListBySession(ctx context.Context, sessionID int64, limit int) ([]aimodel.AICallLogEntity, error)
}

type sessionToolCallLogLister interface {
	ListBySession(ctx context.Context, sessionID int64, limit int) ([]aimodel.AIToolCallLogEntity, error)
}

// VisibleEvents 返回经过压缩与回退（rewind）投影后的可见事件列表，供工作台恢复与回退刷新共用。
func (s *SessionService) VisibleEvents(ctx context.Context, sessionID, ownerID int64) ([]aidto.SessionEventItem, error) {
	if sessionID <= 0 || s == nil || s.model == nil {
		return []aidto.SessionEventItem{}, nil
	}
	sess, err := s.model.FindSessionByID(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if sess == nil || (ownerID > 0 && sess.CreateBy != ownerID) {
		return nil, ErrSessionNotFound
	}
	if err := s.checkScopedSession(ctx, sess, ownerID); err != nil {
		return nil, err
	}
	raw, err := s.model.ListEventsFrom(ctx, sessionID, 1, 0)
	if err != nil {
		return nil, err
	}
	events := visibleEvents(raw, projectEvents(raw))
	if err := s.sessionSuggestions(ctx, sessionID, ownerID, events); err != nil {
		return nil, err
	}
	return events, nil
}

func visibleEvents(raw []aimodel.AIEventEntity, projected []aidto.SessionItem) []aidto.SessionEventItem {
	bySeq := make(map[int64]aimodel.AIEventEntity, len(raw))
	for i := range raw {
		bySeq[raw[i].Seq] = raw[i]
	}
	out := make([]aidto.SessionEventItem, 0, len(projected))
	for _, it := range projected {
		if it.Kind == string(aienums.EventKindCompactStart) || it.Kind == string(aienums.EventKindCompactEnd) {
			continue
		}
		ev := bySeq[it.Seq]
		if ev.Kind == string(aienums.EventKindNote) && strings.TrimSpace(ev.Content) == "" {
			continue
		}
		ev.Content = dialogueContent(ev)
		out = append(out, sessionEventItemOf(ev))
	}
	return out
}

// SessionTelemetry 聚合当前会话的轮次、工具步数、累计 token、缓存命中率与输出速率。
func (s *SessionService) SessionTelemetry(ctx context.Context, sessionID, ownerID int64) (*aidto.SessionTelemetryResp, error) {
	out := &aidto.SessionTelemetryResp{}
	if sessionID <= 0 || s == nil || s.model == nil {
		return out, nil
	}
	sess, err := s.model.FindSessionByID(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if sess == nil || (ownerID > 0 && sess.CreateBy != ownerID) {
		return nil, ErrSessionNotFound
	}
	if err := s.checkScopedSession(ctx, sess, ownerID); err != nil {
		return nil, err
	}
	raw, err := s.model.ListEventsFrom(ctx, sessionID, 1, 0)
	if err != nil {
		return nil, err
	}
	return s.sessionTelemetry(ctx, sess, raw, projectEvents(raw))
}

func (s *SessionService) sessionTelemetry(ctx context.Context, sess *aimodel.AISessionEntity, raw []aimodel.AIEventEntity, projected []aidto.SessionItem) (*aidto.SessionTelemetryResp, error) {
	out := &aidto.SessionTelemetryResp{CompactCount: sess.CompactCount}
	bySeq := make(map[int64]aimodel.AIEventEntity, len(raw))
	for i := range raw {
		bySeq[raw[i].Seq] = raw[i]
	}
	for _, it := range projected {
		switch it.Kind {
		case string(aienums.EventKindUser):
			out.Turns++
		case string(aienums.EventKindTool):
			ev := bySeq[it.Seq]
			if ev.Meta == nil {
				continue
			}
			if phase, _ := ev.Meta["phase"].(string); phase == toolPhaseCall {
				out.ToolSteps++
			}
		}
	}
	if out.Turns == 0 {
		return out, nil
	}

	type timeWindow struct {
		from time.Time
		to   time.Time
	}
	var rewoundWindows []timeWindow
	for i := range raw {
		ev := raw[i]
		if ev.SurfaceOp == string(aienums.SurfaceReplace) &&
			ev.Kind == string(aienums.EventKindNote) &&
			strings.TrimSpace(ev.Content) == "" &&
			ev.ReplaceFromSeq > 0 {
			startEv, ok := bySeq[ev.ReplaceFromSeq]
			if ok && !startEv.CreateTime.IsZero() && !ev.CreateTime.IsZero() {
				rewoundWindows = append(rewoundWindows, timeWindow{from: startEv.CreateTime, to: ev.CreateTime})
			}
		}
	}

	if lister, ok := s.callLog.(sessionCallLogLister); ok && lister != nil {
		calls, err := lister.ListBySession(ctx, sess.ID, 500)
		if err != nil {
			return nil, err
		}
		var cachedIn int64
		for _, c := range calls {
			skip := false
			for _, w := range rewoundWindows {
				if !c.CreateTime.Before(w.from) && !c.CreateTime.After(w.to) {
					skip = true
					break
				}
			}
			if skip {
				continue
			}
			out.CallCount++
			out.TotalInputTokens += c.InputTokens
			out.TotalOutputTokens += c.OutputTokens
			out.TotalTokens += c.TotalTokens
			out.TotalLatencyMs += c.LatencyMs
			if c.CachedReported {
				out.HasCacheStats = true
				out.CachedTokens += c.CachedTokens
				cachedIn += c.InputTokens
			}
		}
		if out.HasCacheStats && cachedIn > 0 {
			out.UncachedTokens = max(0, cachedIn-out.CachedTokens)
			out.CacheHitPct = math.Round(float64(out.CachedTokens)*1000/float64(cachedIn)) / 10
		}
		if out.TotalLatencyMs > 0 && out.TotalOutputTokens > 0 {
			out.TokensPerSec = math.Round(float64(out.TotalOutputTokens)*10000/float64(out.TotalLatencyMs)) / 10
		}
	}
	return out, nil
}

// RewindLastTurn 通过 append-only 的 note+replace 事件隐藏最后一轮用户对话及其后续助手/工具事件，
// 保留完整审计历史不删库，并返回上一轮原始用户输入以便回到输入框重发。
func (s *SessionService) RewindLastTurn(ctx context.Context, sessionID, ownerID int64, providerKey, model string, contextWindow int64) (*aidto.WorkbenchRewindResp, error) {
	if sessionID <= 0 || s == nil || s.model == nil {
		return &aidto.WorkbenchRewindResp{Rewound: false, SessionID: sessionID, Items: []aidto.SessionEventItem{}}, nil
	}
	if err := s.checkResearchSession(ctx, sessionID, ownerID, false); err != nil {
		return nil, err
	}
	var restored string
	var rewound bool
	err := s.model.Transaction(ctx, func(tx *gorm.DB) error {
		sess, err := s.model.LockSessionByIDTx(tx, sessionID)
		if err != nil {
			return err
		}
		if sess == nil || strings.HasPrefix(sess.SessionKey, operationSessionPrefix) || (ownerID > 0 && sess.CreateBy != ownerID) {
			return ErrSessionNotFound
		}
		raw, err := s.model.ListEventsFromTx(tx, sessionID, 1)
		if err != nil {
			return err
		}
		projected := projectEvents(raw)
		if len(projected) == 0 {
			return nil
		}
		var lastUserSeq, maxSeq int64
		for _, it := range projected {
			if it.Seq > maxSeq {
				maxSeq = it.Seq
			}
			if it.Kind == string(aienums.EventKindUser) {
				lastUserSeq = it.Seq
			}
		}
		if lastUserSeq <= 0 || maxSeq < lastUserSeq {
			return nil
		}
		for i := range raw {
			if raw[i].Seq == lastUserSeq {
				restored = strings.TrimSpace(dialogueContent(raw[i]))
				break
			}
		}
		// 覆盖范围包含本轮最后一条真实事件（若压缩摘要取代过旧区间，取 max(rawMaxSeq, maxSeq) 确保末尾新事件一并收起）。
		seq, found, err := s.model.NextSeqTx(tx, sessionID)
		if err != nil {
			return err
		}
		if !found {
			return ErrSessionNotFound
		}
		ev := &aimodel.AIEventEntity{
			SessionID:      sessionID,
			Seq:            seq,
			Kind:           string(aienums.EventKindNote),
			SurfaceOp:      string(aienums.SurfaceReplace),
			ReplaceFromSeq: lastUserSeq,
			ReplaceToSeq:   seq - 1,
			Content:        "",
			ContentTokens:  0,
			Meta:           map[string]any{"rewind": true},
			UserID:         ownerID,
			ProviderKey:    strings.TrimSpace(providerKey),
			ModelID:        strings.TrimSpace(model),
		}
		if err := s.model.InsertEventTx(tx, ev); err != nil {
			return err
		}
		after, err := s.model.ListEventsFromTx(tx, sessionID, 1)
		if err != nil {
			return err
		}
		if err := s.model.RecalcAfterCompactTx(tx, sessionID, projectedTokens(after), ownerID); err != nil {
			return err
		}
		rewound = true
		return nil
	})
	if err != nil {
		return nil, err
	}
	items, _ := s.VisibleEvents(ctx, sessionID, ownerID)
	ctxStatus, _ := s.ContextStatus(ctx, sessionID, ownerID, providerKey, model, contextWindow)
	tel, _ := s.SessionTelemetry(ctx, sessionID, ownerID)
	return &aidto.WorkbenchRewindResp{
		Rewound:       rewound,
		SessionID:     sessionID,
		RestoredInput: restored,
		Items:         items,
		Context:       ctxStatus,
		Telemetry:     tel,
	}, nil
}

// ExportSession 汇总当前会话的完整原始事件、模型调用与工具调用流水，供能力复盘分析（不含任何密钥）。
func (s *SessionService) ExportSession(ctx context.Context, sessionID, ownerID int64, task *aidto.TaskResp, contextWindow int64) (*aidto.WorkbenchExportResp, error) {
	if sessionID <= 0 || s == nil || s.model == nil {
		return nil, ErrSessionNotFound
	}
	sess, err := s.model.FindSessionByID(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if sess == nil || (ownerID > 0 && sess.CreateBy != ownerID) {
		return nil, ErrSessionNotFound
	}
	if err := s.checkScopedSession(ctx, sess, ownerID); err != nil {
		return nil, err
	}
	rawEvents, err := s.model.ListEventsFrom(ctx, sessionID, 1, 0)
	if err != nil {
		return nil, err
	}
	events := make([]aidto.SessionEventItem, 0, len(rawEvents))
	for i := range rawEvents {
		events = append(events, sessionEventItemOf(rawEvents[i]))
	}
	if err := s.sessionSuggestions(ctx, sessionID, ownerID, events); err != nil {
		return nil, err
	}
	calls := make([]aidto.WorkbenchExportCallItem, 0)
	if lister, ok := s.callLog.(sessionCallLogLister); ok && lister != nil {
		if rows, cerr := lister.ListBySession(ctx, sessionID, 1000); cerr == nil {
			for _, c := range rows {
				calls = append(calls, aidto.WorkbenchExportCallItem{
					ID:             c.ID,
					ProviderKey:    c.ProviderKey,
					ModelID:        c.ModelID,
					Protocol:       c.Protocol,
					InputTokens:    c.InputTokens,
					OutputTokens:   c.OutputTokens,
					TotalTokens:    c.TotalTokens,
					CachedTokens:   c.CachedTokens,
					CachedReported: c.CachedReported,
					UsageReported:  c.UsageReported,
					LatencyMs:      c.LatencyMs,
					Status:         c.Status,
					ErrorKey:       c.ErrorKey,
					CreateTime:     c.CreateTime.UTC().Format(time.RFC3339),
				})
			}
		}
	}
	toolCalls := make([]aidto.WorkbenchExportToolCallItem, 0)
	if lister, ok := s.toolLog.(sessionToolCallLogLister); ok && lister != nil {
		if rows, terr := lister.ListBySession(ctx, sessionID, 1000); terr == nil {
			for _, tc := range rows {
				toolCalls = append(toolCalls, aidto.WorkbenchExportToolCallItem{
					ID:               tc.ID,
					ToolName:         tc.ToolName,
					ArgumentsSummary: tc.ArgumentsSummary,
					ResultSummary:    tc.ResultSummary,
					ResultLen:        tc.ResultLen,
					Truncated:        tc.Truncated,
					Status:           tc.Status,
					ErrorKey:         tc.ErrorKey,
					LatencyMs:        tc.LatencyMs,
					CreateTime:       tc.CreateTime.UTC().Format(time.RFC3339),
				})
			}
		}
	}
	ctxStatus, _ := s.ContextStatus(ctx, sessionID, ownerID, sess.ProviderKey, sess.ModelID, contextWindow)
	tel, _ := s.SessionTelemetry(ctx, sessionID, ownerID)
	sessDTO := sessionDTO(sess)
	return &aidto.WorkbenchExportResp{
		ExportedAt: time.Now().UTC().Format(time.RFC3339),
		Task:       task,
		Session:    &sessDTO,
		Context:    ctxStatus,
		Telemetry:  tel,
		Events:     events,
		Calls:      calls,
		ToolCalls:  toolCalls,
	}, nil
}

func sessionEventItemOf(ev aimodel.AIEventEntity) aidto.SessionEventItem {
	return aidto.SessionEventItem{
		Seq:            ev.Seq,
		Kind:           ev.Kind,
		SurfaceOp:      ev.SurfaceOp,
		ReplaceFromSeq: ev.ReplaceFromSeq,
		ReplaceToSeq:   ev.ReplaceToSeq,
		Content:        ev.Content,
		ContentTokens:  ev.ContentTokens,
		CreateTime:     utils.JSONTime(ev.CreateTime),
		Meta:           eventMetaForReader(ev.Meta),
	}
}
