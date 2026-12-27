package orderdto

import productcontract "go_wp/internal/module/product/contract"

// AdjustOrderItemLine 是改单提交的一条商品明细（OrderItemID > 0 为保留/改量原行，0 为新增行）。
type AdjustOrderItemLine struct {
	Selections     []productcontract.PurchaseSelectionReq `json:"selections,omitempty"`
	OrderItemID    uint64                                 `json:"orderItemId"`
	ProductID      string                                 `json:"productId"`
	VariantID      string                                 `json:"variantId"`
	SKUCode        string                                 `json:"skuCode"`
	Quantity       int                                    `json:"quantity"`
	UnitPrice      string                                 `json:"unitPrice"`
	UnitPriceCents *int64                                 `json:"unitPriceCents,omitempty"`
	SkuLines       []PackageSkuLine                       `json:"skuLines,omitempty"`
}

// AdjustOrderItemsReq 是待发货 / 部分发货订单明细改量、删行与新增商品请求。
type AdjustOrderItemsReq struct {
	AllowCustomComposition bool                  `json:"-" form:"-"`
	ProjectID              string                `json:"projectId" binding:"required,uuid"`
	OrderID                uint64                `json:"orderId" binding:"required"`
	Reason                 string                `json:"reason" binding:"max=255"`
	Items                  []AdjustOrderItemLine `json:"items" binding:"required,min=1,max=100"`
	OperatorID             uint64                `json:"-"`
	OperatorName           string                `json:"-"`
}

// OrderItemsAdjustRowView 是「编辑商品明细」抽屉的已有订单行视图数据。
type OrderItemsAdjustRowView struct {
	ID            uint64
	ProductID     string
	VariantID     string
	ProductName   string
	VariantLabel  string
	SKU           string
	UnitPrice     int64
	UnitPriceText string
	Quantity      int
	AllocatedQty  int
	ShippedQty    int
	CanDelete     bool
	MinQuantity   int
	IsBundle      bool
	IsReship      bool
	SKULines      []PackageSkuLine
	SKULinesJSON  string
}

// OrderItemsAdjustDrawerResp 是「编辑商品明细」抽屉片段的渲染数据。
type OrderItemsAdjustDrawerResp struct {
	SelectedProject string
	Order           *OrderDetailResp
	Rows            []OrderItemsAdjustRowView
	Currency        string
	CanEdit         bool
}
