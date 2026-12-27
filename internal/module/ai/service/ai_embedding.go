package aiservice

import (
	"bytes"
	"context"
	json "go_wp/pkg/jsonx"
	"io"
	"net/http"
	"strings"
	"time"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aimodel "go_wp/internal/module/ai/model"
)

const (
	embeddingMaxInputs      = 64
	defaultEmbeddingTimeout = 30 * time.Second
)

type embeddingItem struct {
	Index     int       `json:"index"`
	Embedding []float64 `json:"embedding"`
}

// Embed 调用当前供应商的 OpenAI 兼容 embeddings 端点。
func (s *Service) Embed(ctx context.Context, req *aidto.EmbeddingReq) (res *aidto.EmbeddingResult, err error) {
	if req == nil || req.ProviderID <= 0 || strings.TrimSpace(req.Model) == "" ||
		len(req.Input) == 0 || len(req.Input) > embeddingMaxInputs {
		return nil, aienums.Err(aienums.ErrInvalidParam)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, defaultEmbeddingTimeout)
		defer cancel()
	}

	entry := &aimodel.AICallLogEntity{
		ModelID: strings.TrimSpace(req.Model),
	}
	started := time.Now()
	defer func() {
		entry.LatencyMs = time.Since(started).Milliseconds()
		if err != nil {
			entry.Status = string(aienums.CallStatusError)
			entry.ErrorKey = callErrorKey(err)
		} else {
			entry.Status = string(aienums.CallStatusOK)
		}
		if entry.ProviderKey != "" {
			s.recordCall(ctx, entry)
		}
	}()

	provider, err := s.m.FindByID(ctx, req.ProviderID)
	if err != nil {
		return nil, err
	}
	if provider == nil {
		return nil, ErrProviderNotFound
	}
	entry.ProviderKey = provider.ProviderKey
	entry.Protocol = provider.Protocol
	if provider.Status != aienums.StatusEnabled {
		return nil, aienums.Err(aienums.ErrInvalidParam)
	}
	baseURL := strings.TrimSpace(provider.BaseURL)
	if baseURL == "" {
		baseURL = BuiltinBaseURL(provider.ProviderKey)
	}
	if baseURL == "" {
		return nil, ErrBaseURLRequired
	}
	endpoint := strings.TrimRight(baseURL, "/") + "/embeddings"
	if verr := validateURL(ctx, endpoint); verr != nil {
		return nil, verr
	}
	body, err := json.Marshal(map[string]any{
		"model": strings.TrimSpace(req.Model),
		"input": req.Input,
	})
	if err != nil {
		return nil, aienums.Err(aienums.ErrInvalidParam)
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, ErrURLMalformed
	}
	httpReq.Header.Set("Content-Type", "application/json")
	applyProviderHeaders(httpReq, providerHeaders(provider.ConfigData))
	apiKey, err := s.decryptSecret(provider.APIKeyCipher)
	if err != nil {
		return nil, err
	}
	if apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+apiKey)
	}
	resp, err := s.client.Do(httpReq)
	if err != nil {
		return nil, aienums.Err(aienums.ErrEmbeddingFailed)
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, aienums.Err(aienums.ErrEmbeddingFailed)
	}
	if resp.StatusCode == http.StatusPaymentRequired {
		return nil, ErrNoBalance
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, aienums.Err(aienums.ErrEmbeddingFailed)
	}
	var parsed struct {
		Data  []embeddingItem `json:"data"`
		Usage struct {
			PromptTokens int64 `json:"prompt_tokens"`
			TotalTokens  int64 `json:"total_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(payload, &parsed); err != nil || len(parsed.Data) != len(req.Input) {
		return nil, aienums.Err(aienums.ErrEmbeddingFailed)
	}
	vectors, dimensions := orderEmbeddingVectors(parsed.Data)
	if len(vectors) == 0 {
		return nil, aienums.Err(aienums.ErrEmbeddingFailed)
	}
	entry.InputTokens = parsed.Usage.PromptTokens
	entry.TotalTokens = parsed.Usage.TotalTokens
	entry.UsageReported = parsed.Usage.PromptTokens > 0 || parsed.Usage.TotalTokens > 0
	return &aidto.EmbeddingResult{
		ProviderKey: provider.ProviderKey, Model: strings.TrimSpace(req.Model),
		Dimensions: dimensions, Vectors: vectors,
		InputTokens: parsed.Usage.PromptTokens, TotalTokens: parsed.Usage.TotalTokens,
	}, nil
}

// orderEmbeddingVectors 按上游 index 还原输入顺序；代理不返回 index 时按数组顺序。
func orderEmbeddingVectors(items []embeddingItem) ([][]float64, int) {
	indexed := false
	for _, item := range items {
		if item.Index != 0 {
			indexed = true
			break
		}
	}
	vectors := make([][]float64, len(items))
	seen := make([]bool, len(items))
	dimensions := 0
	for i, item := range items {
		position := i
		if indexed {
			position = item.Index
			if position < 0 || position >= len(items) || seen[position] {
				return nil, 0
			}
		}
		if len(item.Embedding) == 0 || (dimensions > 0 && len(item.Embedding) != dimensions) {
			return nil, 0
		}
		dimensions = len(item.Embedding)
		vectors[position] = item.Embedding
		seen[position] = true
	}
	return vectors, dimensions
}
