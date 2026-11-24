package aidto

// EmbeddingReq 是调用供应商 embeddings 端点的请求。
type EmbeddingReq struct {
	ProviderID int64    `json:"providerId"`
	Model      string   `json:"model"`
	Input      []string `json:"input"`
}
