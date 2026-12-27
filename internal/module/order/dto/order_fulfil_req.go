package orderdto

import (
	productcontract "go_wp/internal/module/product/contract"
	"time"
)

// PackagePlanLine 是分包方案里某包裹的订单行 × 件数。
type PackagePlanLine struct {
	OrderItemID uint64 `json:"orderItemId" form:"orderItemId"`
	Quantity    int    `json:"quantity" form:"quantity"`
}

// PackagePlanReq 是运营分包推单的一个包裹。
type PackagePlanReq struct {
	PackageNo int               `json:"packageNo" form:"packageNo"`
	Lines     []PackagePlanLine `json:"lines" form:"-"`
}

// DispatchPackagesReq 是运营分包推单：按包裹拆分发件，订单转 ready_to_ship（不扣库存）。
type DispatchPackagesReq struct {
	ProjectID string           `form:"projectId"`
	OrderID   uint64           `form:"orderId" binding:"required"`
	Remark    string           `form:"remark"`
	Packages  []PackagePlanReq `json:"packages" form:"-"`

	OperatorID   uint64 `form:"-" json:"-"`
	OperatorName string `form:"-" json:"-"`
}

// DispatchPackagesForm 是分包推单抽屉表单（每行订单项：包裹序号 + 本包件数）。
type DispatchPackagesForm struct {
	ProjectID    string   `form:"projectId"`
	OrderID      uint64   `form:"orderId" binding:"required"`
	LineItemID   []string `form:"lineItemId"`
	LinePackage  []string `form:"linePackage"`
	LineQuantity []string `form:"lineQuantity"`
}

// DispatchPackagesResp 是分包推单回执。
type DispatchPackagesResp struct {
	OrderID      uint64
	Status       string
	PackageCount int
}

// PackageSkuLine 是套餐或多 SKU 商品的一条组件构成（组件 SKU × 每套件数）。
type PackageSkuLine struct {
	SKUCode string `json:"skuCode" form:"skuCode"`
	Qty     int    `json:"qty" form:"qty"`
}

// ReplaceItemForm 是凭证换品抽屉表单（单行：旧订单行 + 新商品/变体/SKU + 可选套餐组件 + 数量 + 凭证）。
type ReplaceItemForm struct {
	AllowCustomComposition bool                                   `form:"-" json:"-"`
	Selections             []productcontract.PurchaseSelectionReq `form:"-" json:"selections,omitempty"`
	SelectionItemIDs       []string                               `form:"selectionItemId"`
	SelectionVariantIDs    []string                               `form:"selectionVariantId"`
	SelectionQuantities    []string                               `form:"selectionQuantity"`
	ProjectID              string                                 `form:"projectId"`
	OrderID                uint64                                 `form:"orderId" binding:"required"`
	OrderItemID            uint64                                 `form:"orderItemId" binding:"required"`
	NewProductID           string                                 `form:"newProductId"`
	NewVariantID           string                                 `form:"newVariantId"`
	NewSKUCode             string                                 `form:"newSkuCode"`
	Quantity               int                                    `form:"quantity"`
	Reason                 string                                 `form:"reason" binding:"required"`
	VoucherIDs             []string                               `form:"attachmentIds"`
	SkuLines               []PackageSkuLine                       `json:"skuLines" form:"-"`
	SkuLineCodes           []string                               `form:"skuLineCode"`
	SkuLineQtys            []string                               `form:"skuLineQty"`
}

// RefundNoReturnReq 是退款不退货：金额 + 必填原因。
type RefundNoReturnReq struct {
	ProjectID string  `form:"projectId"`
	OrderID   uint64  `form:"orderId" binding:"required"`
	Amount    float64 `form:"amount"`
	Reason    string  `form:"reason" binding:"required"`

	OperatorID   uint64 `form:"-" json:"-"`
	OperatorName string `form:"-" json:"-"`
}

// FinishOrderReq 是人工完结：前置全包裹已发、无进行中售后；计算利润并冻结。
type FinishOrderReq struct {
	AutoFinishAt *time.Time `form:"-" json:"-"`
	ProjectID    string     `form:"projectId"`
	OrderID      uint64     `form:"orderId" binding:"required"`
	Remark       string     `form:"remark"`

	OperatorID   uint64 `form:"-" json:"-"`
	OperatorName string `form:"-" json:"-"`
}

// PostAdjustmentReq 是完结后调整单：晚到退款/费用按独立日期记账，不改原订单利润。
type PostAdjustmentReq struct {
	ProjectID     string  `form:"projectId"`
	OrderID       uint64  `form:"orderId" binding:"required"`
	Kind          string  `form:"kind" binding:"required"`
	Currency      string  `form:"currency"`
	Amount        float64 `form:"amount"`
	Reason        string  `form:"reason" binding:"required"`
	AdjustDay     string  `form:"adjustDay"`
	AttachmentIDs []int64 `form:"attachmentIds"`

	OperatorID   uint64 `form:"-" json:"-"`
	OperatorName string `form:"-" json:"-"`
}

// OrderSettingsReq 是订单设置的业务对象（设置页读写共用一个形状）。
type OrderSettingsReq struct {
	UnpaidCancelMinutes    int
	PendingRemindDays      int
	ReturnWindowDays       int
	OrderNoPrefix          string
	AutoFinishEnabled      bool
	AutoFinishDays         int
	AllowUnreservedOrder   bool
	AutoDispatchOnReserved bool
}
