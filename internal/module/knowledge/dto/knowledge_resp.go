package knowledgedto

// ProjectOption 是工程选择项。
type ProjectOption struct {
	ID   string
	Name string
}

// DocumentRow 是知识文档列表的一行。
type DocumentRow struct {
	ID         string
	DocKey     string
	Title      string
	DocType    string
	VersionNo  int
	ChunkCount int
	SourceURI  string
	UpdatedAt  string
}

// KnowledgePageResp 是知识库页数据。
type KnowledgePageResp struct {
	Projects  []ProjectOption
	Selected  string
	Documents []DocumentRow
}

// SearchHitRow 是一条可引用检索结果。
type SearchHitRow struct {
	DocumentID  string
	Title       string
	DocKey      string
	VersionNo   int
	ChunkNo     int
	StartOffset int
	EndOffset   int
	Snippet     string
}

// KnowledgeSearchResp 是检索片段。
type KnowledgeSearchResp struct {
	Query string
	Hits  []SearchHitRow
}
