package aidto

// EmbeddingResult 是嵌入向量与基础用量。
type EmbeddingResult struct {
	ProviderKey string      `json:"providerKey"`
	Model       string      `json:"model"`
	Dimensions  int         `json:"dimensions"`
	Vectors     [][]float64 `json:"vectors"`
	InputTokens int64       `json:"inputTokens,omitempty"`
	TotalTokens int64       `json:"totalTokens,omitempty"`
}
