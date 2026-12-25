package aiservice

import (
	"context"
	"fmt"
	"math"
	"strings"

	aidto "go_wp/internal/module/ai/dto"
	aiprompt "go_wp/internal/module/ai/prompt"
	"go_wp/pkg/logger"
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
	if contextWindow <= 0 {
		contextWindow = s.contextWindowOf(ctx, providerKey, model)
	}
	sysTools := s.systemToolsTokens()
	out := &aidto.SessionContextStatusResp{
		SessionID:         sessionID,
		ProviderKey:       strings.TrimSpace(providerKey),
		Model:             strings.TrimSpace(model),
		ContextWindow:     contextWindow,
		SystemToolsTokens: sysTools,
	}

	if sessionID > 0 && s != nil && s.model != nil {
		sess, err := s.model.FindSessionByID(ctx, sessionID)
		if err != nil {
			return nil, err
		}
		if sess == nil || (ownerID > 0 && sess.CreateBy != ownerID) {
			return nil, ErrSessionNotFound
		}
		out.CompactCount = sess.CompactCount
		if out.ProviderKey == "" {
			out.ProviderKey = sess.ProviderKey
		}
		if out.Model == "" {
			out.Model = sess.ModelID
		}
		if contextWindow <= 0 || (providerKey == "" && model == "") {
			out.ContextWindow = s.contextWindowOf(ctx, out.ProviderKey, out.Model)
		}
		items, err := s.project(ctx, sessionID)
		if err != nil {
			return nil, err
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

		plan, perr := s.FoldPlan(ctx, aidto.FoldPlanReq{SessionID: sessionID, KeepRecent: DefaultKeepRecent}, ownerID)
		if perr == nil && plan != nil {
			out.CanCompact = plan.Worthwhile
			out.EstimatedSave = plan.EstimatedSave
			out.Reason = plan.Reason
		}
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
	return out, nil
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
