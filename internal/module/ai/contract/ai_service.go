package aicontract

import (
	"context"

	aidto "go_wp/internal/module/ai/dto"
)

type (
	Provider                 = aidto.Provider
	ModelEntry               = aidto.ModelEntry
	ChatMessage              = aidto.ChatMessage
	ChatReq                  = aidto.ChatReq
	ChatResult               = aidto.ChatResult
	EmbeddingReq             = aidto.EmbeddingReq
	EmbeddingResult          = aidto.EmbeddingResult
	ActionConfirmCardResp    = aidto.ActionConfirmCardResp
	PendingActionConfirmResp = aidto.PendingActionConfirmResp
	AssistantReplyResp       = aidto.AssistantReplyResp
)

// AssistantPort 是供外部入口（如 IM 机器人）代表已认证管理员与后台 AI 助手对话及确认写操作的窄契约。
type AssistantPort interface {
	Ask(ctx context.Context, userID int64, sessionKey, input string) (*aidto.AssistantReplyResp, error)
	ConfirmAction(ctx context.Context, userID int64, actionID string) (*aidto.PendingActionConfirmResp, error)
	CancelAction(ctx context.Context, userID int64, actionID string) (*aidto.PendingActionConfirmResp, error)
}

type AIService interface {
	ListProviders(ctx context.Context) ([]aidto.Provider, error)

	Chat(ctx context.Context, req *aidto.ChatReq) (*aidto.ChatResult, error)
}
