package knowledgedto

// ProjectOption 是工程选择项。
type ProjectOption = struct {
	ID   string
	Name string
}

// DocumentRow 是知识文档列表的一行。
type DocumentRow struct {
	Scope      string
	ID         string
	DocKey     string
	Title      string
	DocType    string
	VersionNo  int
	ChunkCount int
	SourceURI  string
	UpdatedAt  string
}

// KnowledgePageResp 是知识文档库页数据。
type KnowledgePageResp struct {
	Projects  []ProjectOption
	Selected  string
	Documents []DocumentRow
}

// KnowledgeRetrievalPageResp 是检索测试页数据。
type KnowledgeRetrievalPageResp struct {
	Projects        []ProjectOption
	Selected        string
	VectorAvailable bool
}

// KnowledgeVectorsPageResp 是向量空间页数据。
type KnowledgeVectorsPageResp struct {
	Projects        []ProjectOption
	Selected        string
	Spaces          []EmbeddingSpaceRow
	Providers       []EmbeddingProviderOption
	VectorAvailable bool
}

// EmbeddingProviderOption 是可选择的 embedding 供应商。
type EmbeddingProviderOption struct {
	ID     int64
	Name   string
	Models []string
}

// EmbeddingSpaceRow 是向量空间列表的一行。
type EmbeddingSpaceRow struct {
	ID          string
	SpaceKey    string
	Name        string
	ProviderKey string
	Model       string
	Dimensions  int
	Status      string
	LastError   string
	Embeddings  int
	CanBuild    bool
}

// SearchHitRow 是一条可引用检索结果。
type SearchHitRow struct {
	Scope       string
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
	Mode  string
	Hits  []SearchHitRow
}

// BuildSpaceJobResp 是知识库向量空间构建任务与空间的当前状态（持久任务可查询）。
type BuildSpaceJobResp struct {
	ProjectID   string `json:"projectId"`
	SpaceID     string `json:"spaceId"`
	SpaceStatus string `json:"spaceStatus"`
	LastError   string `json:"lastError"`
	JobID       int64  `json:"jobId"`
	JobState    string `json:"jobState"`
	Attempt     int    `json:"attempt"`
	MaxAttempts int    `json:"maxAttempts"`
	JobError    string `json:"jobError"`
	UpdatedAt   string `json:"updatedAt"`
}
