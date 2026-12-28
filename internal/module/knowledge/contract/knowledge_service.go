package knowledgecontract

import (
	"context"
	"time"
)

// SearchReq 是跨模块知识检索请求（S04：SiteID 非空时仅返回工程共享 ∪ 本站专属，严禁跨站泄漏）。
type SearchReq struct {
	ProjectID string
	SiteID    string
	Query     string
	Limit     int
	// NaturalLanguage 允许自然语句按标题、正文及中文短语相关性检索。默认保留关键词语义。
	NaturalLanguage bool
}

// Hit 是可引用的知识片段；版本、站点范围与分块编号用于回溯原文。
type Hit struct {
	Scope             string // personal / platform / project / site，依据实际命中范围。
	DocumentID        string
	SiteID            string
	SourceType        string
	DocKey            string
	Title             string
	DocumentVersionID string
	VersionNo         int
	ChunkID           string
	ChunkNo           int
	StartOffset       int
	EndOffset         int
	Snippet           string
	ObservedAt        time.Time
}

// SearchService 是其他模块可消费的知识检索契约。
type SearchService interface {
	Search(ctx context.Context, req SearchReq) ([]Hit, error)
}
