package commentdto

type ListReq struct {
	ProjectID string `json:"projectId" form:"projectId"`

	EntityType string `json:"entityType" form:"entityType"`

	EntityID string `json:"entityId" form:"entityId"`

	Page int `json:"page" form:"page"`

	PageSize int `json:"pageSize" form:"pageSize"`
}

type SubmitReq struct {
	ProjectID  string
	EntityType string
	EntityID   string

	UserID uint64

	ParentID int64

	Body string

	IPHash string
}

// PublicSubmitReq 是访客提交评论的 JSON 请求体。
type PublicSubmitReq struct {
	ProjectID  string `json:"projectId"`
	EntityType string `json:"entityType"`
	EntityID   string `json:"entityId"`
	ParentID   int64  `json:"parentId"`
	Body       string `json:"body"`
}

type AdminListReq struct {
	ProjectID string `json:"projectId" form:"projectId"`

	Status string `json:"status" form:"status"`

	EntityType string `json:"entityType" form:"entityType"`

	Keyword  string `json:"keyword" form:"keyword"`
	Page     int    `json:"page" form:"page"`
	PageSize int    `json:"pageSize" form:"pageSize"`
}

// CommentsPageQueryReq 是评论管理页的查询串。
type CommentsPageQueryReq struct {
	ProjectID  string `form:"project"`
	Status     string `form:"status"`
	EntityType string `form:"entityType"`
	Keyword    string `form:"keyword"`
	Page       int    `form:"page"`
}

type ReviewReq struct {
	ProjectID string `json:"projectId" form:"projectId"`

	IDs []int64 `json:"ids" form:"ids"`

	Status string `json:"status" form:"status"`

	ReviewerID uint64 `json:"-" form:"-"`
}
