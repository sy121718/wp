package orderdto

import "go_wp/pkg/utils"

// WorkbenchOrder 是待处理与客服查单允许携带的订单摘要。
type WorkbenchOrder struct {
	StatusFact                StatusLabelFact `json:"-"`
	Actions                   OrderActions    `json:"-"`
	ID                        uint64          `json:"order_id,string"`
	OrderNo                   string          `json:"order_no"`
	Status                    string          `json:"status"`
	Frozen                    bool            `json:"frozen"`
	CustomerName              string          `json:"customer_name"`
	ReceiverName              string          `json:"receiver_name"`
	Total                     int64           `json:"total"`
	Currency                  string          `json:"currency"`
	CreateTime                utils.JSONTime  `json:"-"`
	ShippedAt                 *utils.JSONTime `json:"-"`
	Packages, ShippedPackages int             `json:"-"`
	CanContinue               bool            `json:"-"`
	Overdue                   bool            `json:"-"`
	AftersaleActive           bool            `json:"-"`
	Items                     []WorkbenchItem `json:"items"`
}

// WorkbenchItem 是售后引用的原订单商品行快照。
type WorkbenchItem struct {
	ID          uint64 `json:"order_item_id,string"`
	ProductName string `json:"product_name"`
	SKUCode     string `json:"sku_code"`
	Quantity    int    `json:"quantity"`
}

// WorkbenchLookupQuery 绑定客服查单查询。
type WorkbenchLookupQuery struct {
	Project string `form:"project" binding:"required,uuid"`
	Keyword string `form:"q" binding:"max=100"`
}
