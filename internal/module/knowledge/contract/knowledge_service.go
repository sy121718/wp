package knowledgecontract

import "context"

// SearchReq 是跨模块知识检索请求。
type SearchReq struct {
	ProjectID string
	Query     string
	Limit     int
}

// Hit 是可引用的知识片段；版本与分块编号用于回溯原文。
type Hit struct {
	DocumentID        string
	DocKey            string
	Title             string
	DocumentVersionID string
	VersionNo         int
	ChunkID           string
	ChunkNo           int
	StartOffset       int
	EndOffset         int
	Snippet           string
}

// SearchService 是其他模块可消费的知识检索契约。
type SearchService interface {
	Search(ctx context.Context, req SearchReq) ([]Hit, error)
}
