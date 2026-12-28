package aidto

import "go_wp/pkg/pagination"

type PresetOption struct {
	Key         string
	DisplayName string
	BaseURL     string
	Protocol    string
	ModelCount  int
}

// SessionListPageResp 只包含列表的行、筛选和分页事实。
type SessionListPageResp struct {
	HasFilter     bool
	Filter        SessionQuery
	MineOnly      bool
	Rows          []SessionRowResp
	Total         int64
	Pagination    pagination.Page
	FilterOptions SessionFilterOptions
}

type SessionOverviewPageResp struct {
	Filter SessionQuery
	Usage  SessionUsage
	Trend  SessionTrend
}

type ProvidersPageResp struct {
	Presets         []PresetOption
	ProtocolOptions any
	ProviderCards   []ProviderCardResp
}

// SessionDetailPageResp 是会话独立详情页的数据：只读事实与返回列表的筛选上下文。
type SessionDetailPageResp struct {
	Detail   *SessionDetail
	Events   []SessionEventRowResp
	Filter   SessionQuery
	MineOnly bool
}

type SessionRowResp struct {
	Session Session

	Usage []SessionModelUsage

	Calls SessionCalls
}
