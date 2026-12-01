package maildto

import json "go_wp/pkg/jsonx"

// SegmentItem 是分群条目：条件树以 JSON 返回给编辑器。
type SegmentItem struct {
	ID            uint64          `json:"id"`
	Name          string          `json:"name"`
	ConditionJSON json.RawMessage `json:"conditionJson,omitempty"`
	Status        string          `json:"status"`
	MemberCount   int             `json:"memberCount"`
	CountedAt     string          `json:"countedAt"`
}

// SaveSegmentReq 是分群新建/编辑请求。
type SaveSegmentReq struct {
	ID            uint64          `json:"id" form:"id"`
	Name          string          `json:"name" form:"name"`
	ConditionJSON json.RawMessage `json:"conditionJson" form:"-"`
	OperatorID    uint64          `json:"-" form:"-"`
}

// SegmentListResp 是分群列表。
type SegmentListResp struct {
	Items    []SegmentItem `json:"items"`
	Total    int64         `json:"total"`
	Page     int           `json:"page"`
	PageSize int           `json:"pageSize"`
}

// SegmentPreviewReq 是分群人数预览请求。
type SegmentPreviewReq struct {
	ID            uint64          `json:"id" form:"id"`
	ConditionJSON json.RawMessage `json:"conditionJson" form:"-"`
}

// SegmentPreviewResp 是分群预览结果：人数 + 编译后的条件（不泄漏给前端）。
type SegmentPreviewResp struct {
	Total int64 `json:"total"`
}

// ListItem 是订阅列表条目。
type ListItem struct {
	ID          uint64 `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	DoubleOptIn bool   `json:"doubleOptIn"`
	IsPublic    bool   `json:"isPublic"`
}

// SaveListReq 是列表新建/编辑请求。
type SaveListReq struct {
	ID          uint64 `json:"id" form:"id"`
	Name        string `json:"name" form:"name"`
	Description string `json:"description" form:"description"`
	DoubleOptIn bool   `json:"doubleOptIn" form:"doubleOptIn"`
	IsPublic    bool   `json:"isPublic" form:"isPublic"`
	OperatorID  uint64 `json:"-" form:"-"`
}

// ListMemberItem 是联系人所属列表及订阅状态。
type ListMemberItem struct {
	ListID      uint64 `json:"listId"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Status      string `json:"status"`
}

// PreferenceCenterView 是访客偏好中心的渲染事实。
type PreferenceCenterView struct {
	Email string
	Lists []ListMemberItem
	Token string
}

// SubscribeReq 是公共订阅表单请求。
type SubscribeReq struct {
	Email     string `json:"email" form:"email"`
	ListID    uint64 `json:"listId" form:"listId"`
	ConsentIP string `json:"-" form:"-"`
}

// SubscribeResp 是订阅结果：pending 表示需邮件确认（double opt-in）。
type SubscribeResp struct {
	Status string `json:"status"`
}

// PreferenceSaveForm 是偏好中心保存表单：action 为 subscribe 或 unsubscribe。
type PreferenceSaveForm struct {
	Token   string   `form:"token"`
	Action  string   `form:"action"`
	ListIDs []uint64 `form:"listIds"`
}

// SegmentSaveForm 是分群保存表单（HTML 出口）。
type SegmentSaveForm struct {
	ID            string `form:"id"`
	Name          string `form:"name"`
	ConditionJSON string `form:"condition_json"`
}

// SegmentPreviewForm 是分群预览表单。
type SegmentPreviewForm struct {
	ConditionJSON string `form:"condition_json"`
}

// SegmentsPageResp 是分群管理页的渲染数据。
type SegmentsPageResp struct {
	Segments   []any
	Page       int
	Pagination any
	Err        any
}

// DomainAuthQuery 是域名认证检查请求。
type DomainAuthQuery struct {
	Domain   string `form:"domain"`
	Selector string `form:"selector"`
}
