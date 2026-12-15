package orderdto

import "go_wp/pkg/utils"

// CustomerOrderHistoryResp 是订单详情页「客户历史」区块的事实。
type CustomerOrderHistoryResp struct {
	// MatchedBy 说明按什么关联到客户：user（登录用户 id）/ email（下单邮箱）。
	MatchedBy    string                     `json:"matchedBy"`
	OrderCount   int64                      `json:"orderCount"`
	RecentOrders []*CustomerOrderBriefResp  `json:"recentOrders"`
}

// CustomerOrderBriefResp 是一条历史订单摘要。
type CustomerOrderBriefResp struct {
	ID         uint64         `json:"id,string"`
	OrderNo    string         `json:"orderNo"`
	Status     string         `json:"status"`
	Total      int64          `json:"total"`
	Currency   string         `json:"currency"`
	CreateTime utils.JSONTime `json:"createTime"`
}
