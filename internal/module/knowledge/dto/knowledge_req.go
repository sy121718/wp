package knowledgedto

// KnowledgePageQuery 是知识库页的工程查询串。
type KnowledgePageQuery struct {
	Project string `form:"project"`
}

// KnowledgeImportReq 是导入/追加知识文档版本的请求。
type KnowledgeImportReq struct {
	Project   string `form:"project" binding:"required"`
	DocKey    string `form:"doc_key" binding:"omitempty,max=100"`
	Title     string `form:"title" binding:"required,max=200"`
	DocType   string `form:"doc_type" binding:"omitempty,max=50"`
	SourceURI string `form:"source_uri" binding:"omitempty,max=2000"`
	Content   string `form:"content" binding:"required"`
}

// KnowledgeDeleteReq 是软删除文档的请求。
type KnowledgeDeleteReq struct {
	Project    string `form:"project" binding:"required"`
	DocumentID string `form:"document_id" binding:"required"`
}

// KnowledgeSearchQuery 是知识检索的查询串。
type KnowledgeSearchQuery struct {
	Project string `form:"project"`
	Q       string `form:"q" binding:"max=500"`
}
