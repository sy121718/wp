package orderdto

import productcontract "go_wp/internal/module/product/contract"

// AftersaleCreateForm 是后台客服建单表单。金额以原币分提交（补发单价为元小数字符串）。
type AftersaleCreateForm struct {
	ProjectID        string   `form:"projectId" binding:"required,uuid"`
	OrderID          uint64   `form:"orderId" binding:"required"`
	ServiceType      string   `form:"serviceType" binding:"required,oneof=return_refund refund_only exchange reship gift"`
	Reason           string   `form:"reason" binding:"required,max=255"`
	RefundAmount     int64    `form:"refundAmount" binding:"min=0"`
	AdjustDay        string   `form:"adjustDay"`
	AttachmentIDs    []int64  `form:"attachmentIds" binding:"max=20,dive,gt=0"`
	ReturnItemIDs    []uint64 `form:"returnItemIds" binding:"max=100"`
	ReturnQuantities []int    `form:"returnQuantities" binding:"max=100"`
	ReshipItemIDs    []uint64 `form:"reshipItemIds" binding:"max=100"`
	ReshipQuantities []int    `form:"reshipQuantities" binding:"max=100"`

	// 补发换品、自定义套餐组件与补发单价（仅 serviceType == "reship" 生效）。
	ReshipSourceItemID        uint64                                 `form:"reshipSourceItemId"`
	ReshipNewProductID        string                                 `form:"reshipNewProductId"`
	AllowCustomComposition    bool                                   `form:"-" json:"-"`
	ReshipSelectionItemIDs    []string                               `form:"reshipSelectionItemId"`
	ReshipSelectionVariantIDs []string                               `form:"reshipSelectionVariantId"`
	ReshipSelectionQuantities []string                               `form:"reshipSelectionQuantity"`
	ReshipSelections          []productcontract.PurchaseSelectionReq `form:"-" json:"reshipSelections,omitempty"`
	ReshipNewVariantID        string                                 `form:"reshipNewVariantId"`
	ReshipNewSKUCode          string                                 `form:"reshipNewSkuCode"`
	ReshipNewQuantity         int                                    `form:"reshipNewQuantity" binding:"min=0"`
	ReshipUnitPrice           string                                 `form:"reshipUnitPrice"`
	ReshipUnitPriceCents      *int64                                 `form:"-" json:"-"`
	ReshipSkuLines            []PackageSkuLine                       `form:"-" json:"-"`
	ReshipSkuLineCodes        []string                               `form:"reshipSkuLineCode"`
	ReshipSkuLineQtys         []string                               `form:"reshipSkuLineQty"`

	OperatorID   uint64 `form:"-" json:"-"`
	OperatorName string `form:"-" json:"-"`
}

// AftersaleActionForm 定位客服要确认退款或作废的售后单。
type AftersaleActionForm struct {
	Original     bool   `form:"original"`
	ProjectID    string `form:"projectId" binding:"required,uuid"`
	ReturnID     uint64 `form:"returnId" binding:"required"`
	OperatorID   uint64 `form:"-" json:"-"`
	OperatorName string `form:"-" json:"-"`
}
