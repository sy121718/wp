package orderdto

import "go_wp/pkg/utils"

// OrderBasic 是跨模块对账/汇总及轻量列表共用的订单基础投影（不拉地址/归因等重列）。
type OrderBasic struct {
	ID                uint64         `json:"id"`
	ProjectID         string         `json:"projectId"`
	OrderNo           string         `json:"orderNo"`
	Status            string         `json:"status"`
	FulfillmentStatus string         `json:"fulfillmentStatus"`
	Currency          string         `json:"currency"`
	Subtotal          int64          `json:"subtotal"`
	Total             int64          `json:"total"`
	BaseTotal         int64          `json:"baseTotal"`
	UserID            *uint64        `json:"userId"`
	CustomerEmail     string         `json:"customerEmail"`
	CustomerName      string         `json:"customerName"`
	CreateTime        utils.JSONTime `json:"createTime"`
}
