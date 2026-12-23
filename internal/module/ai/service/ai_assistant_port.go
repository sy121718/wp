package aiservice

import (
	"context"
	"net/http"
	"strings"

	aicontract "go_wp/internal/module/ai/contract"
	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	"go_wp/pkg/facing"
)

type assistantPort struct {
	ai       *Service
	sessions *SessionService
	pending  *PendingActionService
}

// NewAssistantPort 构造面向外部入口（如 IM 机器人）的 AI 助手窄适配器。
func NewAssistantPort(ai *Service, sessions *SessionService, pending *PendingActionService) aicontract.AssistantPort {
	return &assistantPort{ai: ai, sessions: sessions, pending: pending}
}

func (p *assistantPort) Ask(ctx context.Context, userID int64, sessionKey, input string) (*aidto.AssistantReplyResp, error) {
	if p == nil || p.ai == nil || p.sessions == nil {
		return nil, ErrSessionChatUnavailable
	}
	providers, err := p.ai.ListProviders(ctx)
	if err != nil {
		return nil, err
	}
	var providerKey, model string
	for _, item := range providers {
		if item.Status == 1 && item.HasAPIKey && aienums.IsSupportedProtocol(item.Protocol) && len(item.Models) > 0 {
			k := strings.TrimSpace(item.ProviderKey)
			m := strings.TrimSpace(item.Models[0].ID)
			if k != "" && m != "" {
				providerKey, model = k, m
				break
			}
		}
	}
	if providerKey == "" || model == "" {
		return nil, facing.WithStatus(aienums.Err(aienums.MsgFabNoModel), http.StatusServiceUnavailable)
	}

	var pending []aidto.ActionConfirmCardResp
	res, err := p.sessions.SendMessageStream(ctx, aidto.SendMessageReq{
		SessionKey:       strings.TrimSpace(sessionKey),
		ProviderKey:      providerKey,
		Model:            model,
		AllowModelSwitch: true,
		Input:            input,
		UserText:         input,
		UserID:           userID,
	}, func(ev StreamEvent) {
		if ev.Kind == streamEventActionConfirm && ev.ActionConfirm != nil {
			pending = append(pending, *ev.ActionConfirm)
		}
	})
	if err != nil {
		return nil, err
	}
	return &aidto.AssistantReplyResp{
		SessionID:      res.Session.ID,
		Answer:         strings.TrimSpace(res.AssistantEvent.Content),
		PendingActions: pending,
		ToolCallCount:  len(res.ToolEvents),
	}, nil
}

func (p *assistantPort) ConfirmAction(ctx context.Context, userID int64, actionID string) (*aidto.PendingActionConfirmResp, error) {
	if p == nil || p.pending == nil {
		return nil, ErrSessionChatUnavailable
	}
	return p.pending.Confirm(ctx, userID, actionID)
}

func (p *assistantPort) CancelAction(ctx context.Context, userID int64, actionID string) (*aidto.PendingActionConfirmResp, error) {
	if p == nil || p.pending == nil {
		return nil, ErrSessionChatUnavailable
	}
	return p.pending.Cancel(ctx, userID, actionID)
}
