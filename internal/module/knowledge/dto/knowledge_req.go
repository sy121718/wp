package knowledgedto

// KnowledgePageQuery 是知识库页的工程查询串。
type KnowledgePageQuery struct {
	Project string `form:"project"`
}

// KnowledgeImportReq 是导入/追加知识文档版本的请求。
type KnowledgeImportReq struct {
	Project   string `form:"project" binding:"omitempty,uuid"`
	DocKey    string `form:"doc_key" binding:"omitempty,max=100"`
	Title     string `form:"title" binding:"required,max=200"`
	DocType   string `form:"doc_type" binding:"omitempty,max=50"`
	SourceURI string `form:"source_uri" binding:"omitempty,max=2000"`
	Content   string `form:"content" binding:"required"`
}

// KnowledgeDeleteReq 是软删除文档的请求。
type KnowledgeDeleteReq struct {
	Project    string `form:"project" binding:"omitempty,uuid"`
	DocumentID string `form:"document_id" binding:"required"`
}

// KnowledgeSearchQuery 是知识检索的查询串。
type KnowledgeSearchQuery struct {
	Project string `form:"project"`
	Q       string `form:"q" binding:"max=500"`
	Mode    string `form:"mode" binding:"omitempty,oneof=keyword hybrid"`
}

// EmbeddingSpaceSaveReq 是创建/更新向量空间的请求。
type EmbeddingSpaceSaveReq struct {
	Project    string `form:"project" binding:"required"`
	SpaceKey   string `form:"space_key" binding:"required,max=80"`
	Name       string `form:"name" binding:"required,max=200"`
	ProviderID int64  `form:"provider_id" binding:"required,gte=1"`
	Model      string `form:"model" binding:"required,max=200"`
}

// EmbeddingSpaceBuildReq 是构建空间向量的请求。
type EmbeddingSpaceBuildReq struct {
	Project string `form:"project" binding:"required"`
	SpaceID string `form:"space_id" binding:"required"`
}
