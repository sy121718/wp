package commentdto

import (
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
)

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

// CommentOptionResp 只交枚举值与文案键；选项文案由模板取词，后端不预取。
type CommentOptionResp struct {
	Value      string
	LabelKey   string
	LabelFallb string
}

type ReviewRow struct {
	AdminItem
	EntityKey, EntityLabel string
	StatusKey, StatusFallb string
}

type AdminItem struct {
	CanApprove       bool `json:"-"`
	CanReject        bool `json:"-"`
	CanMarkSpam      bool `json:"-"`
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
	Pagination pagination.Page `json:"-"`
	Items      []AdminItem
	Total      int64
	Page       int
	PageSize   int
}

// Paging 直传业务层已确定的分页事实，保持原 JSON 字段不变。
func (r *AdminListResp) Paging() pagination.Page {
	return r.Pagination
}

type ReviewResp struct {
	Affected int64

	Status string
}

type EntityType struct {
	Type string

	// Key 是文案词条 key，Fallback 是缺词兜底。
	// 后端只交事实，成品译文由调用方（模板）按请求语言取。
	Key      string
	Fallback string
}
