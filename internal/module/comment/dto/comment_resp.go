package commentdto

import "go_wp/pkg/utils"

type Item struct {
	ID int64

	Body string

	IsReply bool

	CreatedAt utils.JSONTime

	Replies []Item
}

type ListResp struct {
	Items []Item

	Total int64
	Page  int

	PageSize int

	HasMore bool
}

type SubmitResp struct {
	ID int64

	Status string

	Message string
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
	ID         int64
	Body       string
	EntityType string
	EntityID   string

	UserID uint64
	Status string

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
