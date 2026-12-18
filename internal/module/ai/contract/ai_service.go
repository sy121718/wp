package aicontract

import (
	"context"

	"go_wp/internal/module/ai/dto"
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

	GetProvider(ctx context.Context, id int64) (*aidto.Provider, error)

	SaveProvider(ctx context.Context, req *aidto.SaveProviderReq) (*aidto.Provider, error)

	DeleteProvider(ctx context.Context, id int64) error

	SetProviderStatus(ctx context.Context, req *aidto.SetStatusReq) (*aidto.Provider, error)

	SaveModels(ctx context.Context, req *aidto.SaveModelsReq) (*aidto.Provider, error)

	RestoreDefaultModels(ctx context.Context, req *aidto.ProviderActionReq) (*aidto.Provider, error)

	FetchAvailableModels(ctx context.Context, req *aidto.ProviderActionReq) (*aidto.FetchModelsResult, error)

	FetchModelCandidates(ctx context.Context, req *aidto.ProviderActionReq) (*aidto.ModelCandidates, error)

	// AppendModels 把勾选的模型追加进目录并落库（去重 / 上限 / 乐观锁都在实现里）。
	// 与 SaveModels 分开是因为语义不同：保存是「以这份清单为准」，追加是「只增不删」。
	AppendModels(ctx context.Context, providerID, version, updateBy int64, selected []string) (*aidto.Provider, int, error)

	Chat(ctx context.Context, req *aidto.ChatReq) (*aidto.ChatResult, error)

	// Embed 调用 OpenAI 兼容的 /embeddings 端点，供知识库等共享能力使用。
	Embed(ctx context.Context, req *aidto.EmbeddingReq) (*aidto.EmbeddingResult, error)
}
