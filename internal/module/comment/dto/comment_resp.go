package commentdto

import "go_wp/pkg/utils"

type Item struct {
	ID int64 `json:"id"`

	AuthorName string `json:"authorName,omitempty"`

	Body string `json:"body"`

	Rating *int `json:"rating,omitempty"`

	VerifiedPurchase bool `json:"verifiedPurchase,omitempty"`

	IsReply bool `json:"isReply,omitempty"`

	CreatedAt utils.JSONTime `json:"createdAt"`

	Replies []Item `json:"replies,omitempty"`
}

// RatingTier 是单个星级分档的分布统计。
type RatingTier struct {
	Stars int `json:"stars"`
	Count int `json:"count"`
	Pct   int `json:"pct"`
}

// RatingSummary 是某实体已过审评分评论的聚合分布。
type RatingSummary struct {
	Average float64      `json:"average"`
	Total   int          `json:"total"`
	Tiers   []RatingTier `json:"tiers"`
}

type ListResp struct {
	Items []Item `json:"items"`

	Total int64 `json:"total"`
	Page  int   `json:"page"`

	PageSize int `json:"pageSize"`

	HasMore bool `json:"hasMore"`

	CommentsEnabled bool `json:"commentsEnabled"`

	RatingSummary *RatingSummary `json:"ratingSummary,omitempty"`
}

type SubmitResp struct {
	ID int64 `json:"id"`

	Status string `json:"status"`

	Message string `json:"message"`
}

// CommentOptionResp 只交枚举值与选中事实；选项文案由模板取词，后端不预取。
type CommentOptionResp struct {
	Value      string
	LabelKey   string
	LabelFallb string
	Selected   bool
}

// CommentFilterValues 是当前列表的筛选范围，用于生成分页事实。
type CommentFilterValues struct {
	Project     string
	Status      string
	Statuses    []string
	EntityType  string
	EntityTypes []string
	EntityID    string

	// EntityKeyword 是用户手输的对象关键词：回填输入框，并随分页链接一起带走。
	EntityKeyword string

	Keyword string
}

type AdminItem struct {
	ID               int64
	Body             string
	EntityType       string
	EntityID         string
	UserID           uint64
	AuthorName       string
	Rating           *int
	VerifiedPurchase bool
	Locale           string
	Status           string

	CreateTime utils.JSONTime

	ReviewedAt *utils.JSONTime

	ReviewerID *uint64

	IsReply bool
}

type AdminListResp struct {
	Items    []AdminItem
	Total    int64
	Page     int
	PageSize int
}

type ReviewResp struct {
	Affected int64

	Status string
}

type EntityType struct {
	Type string

	// Key 是文案词条 key，Fallback 是缺词兜底。
	// 后端只交事实，成品译文由调用方（模板）按请求语言取。
	Key string

	Label string
}
