package purchasedto

import (
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/utils"
)

type PurchaseLineReq struct {
	VariantID string  `json:"variantId" form:"variantId" binding:"required"`
	ProductID string  `json:"productId" form:"productId"`
	SKUCode   string  `json:"skuCode" form:"skuCode"`
	Quantity  int     `json:"quantity" form:"quantity"`
	UnitPrice float64 `json:"unitPrice" form:"unitPrice"`
	Sort      int     `json:"sort" form:"sort"`
	Remark    string  `json:"remark" form:"remark"`
}

type CreatePurchaseOrderReq struct {
	ProjectID   string            `json:"projectId" form:"projectId"`
	Code        string            `json:"code" form:"code"`
	SourceID    string            `json:"sourceId" form:"sourceId"`
	WarehouseID string            `json:"warehouseId" form:"warehouseId"`
	ExpectedAt  *utils.JSONTime   `json:"expectedAt" form:"expectedAt"`
	Remark      string            `json:"remark" form:"remark"`
	OperatorID  string            `json:"-" form:"-"`
	AsDraft     bool              `json:"asDraft" form:"asDraft"`
	Metadata    json.RawMessage   `json:"metadata" form:"metadata"`
	Lines       []PurchaseLineReq `json:"lines" form:"lines"`

	// 整单额外费用（元）：收货时按件数分摊进单位到岸成本。
	ShippingFee *float64 `json:"shippingFee" form:"shippingFee"`
	TaxFee      *float64 `json:"taxFee" form:"taxFee"`
	OtherFee    *float64 `json:"otherFee" form:"otherFee"`
	// Currency 是采购币种；空 = 采购设置默认币种 / 站点主币种。
	Currency string `json:"currency" form:"currency"`
}

type UpdatePurchaseOrderReq struct {
	ID              string            `json:"id" form:"id" binding:"required"`
	ProjectID       string            `json:"projectId" form:"projectId"`
	SourceID        *string           `json:"sourceId" form:"sourceId"`
	WarehouseID     *string           `json:"warehouseId" form:"warehouseId"`
	ExpectedAt      *utils.JSONTime   `json:"expectedAt" form:"expectedAt"`
	ClearExpectedAt bool              `json:"clearExpectedAt" form:"clearExpectedAt"`
	Remark          *string           `json:"remark" form:"remark"`
	OperatorID      *string           `json:"-" form:"-"`
	Metadata        json.RawMessage   `json:"metadata" form:"metadata"`
	ReplaceLines    bool              `json:"replaceLines" form:"replaceLines"`
	Lines           []PurchaseLineReq `json:"lines" form:"lines"`

	// 整单额外费用；留空 = 不改。它们只在收货时参与单位到岸成本的分摊。
	ShippingFee *float64 `json:"shippingFee" form:"shippingFee"`
	TaxFee      *float64 `json:"taxFee" form:"taxFee"`
	OtherFee    *float64 `json:"otherFee" form:"otherFee"`
}

// PurchaseAssignFormReq 是采购单分配表单：管理员与角色都可多选。
type PurchaseAssignFormReq struct {
	ProjectID string   `form:"projectId"`
	RecordID  string   `form:"recordId"`
	AdminIDs  []uint64 `form:"adminIds"`
	RoleCodes []string `form:"roleCodes"`
}

type PurchaseOrderPageQuery struct {
	ListQuery string `form:"-" json:"-" listquery:"project,status[],sourceId[],keyword,page,limit"`
	ID        string `form:"id" binding:"required"`
	ProjectID string `form:"project"`
}

type GetPurchaseOrderReq struct {
	ID        string `form:"id" binding:"required"`
	ProjectID string `form:"projectId"`
}

type ListPurchaseOrderReq struct {
	ProjectID string   `form:"projectId"`
	Status    string   `form:"-"`
	Statuses  []string `form:"status"`
	SourceID  string   `form:"-"`
	SourceIDs []string `form:"sourceId"`
	Keyword   string   `form:"keyword"`
	Page      int      `form:"page"`
	Size      int      `form:"size"`
	// IDs 是页面可见范围过滤，只由服务端填充。
	IDs []string `form:"-" json:"-"`
}

type ReceiptLineReq struct {
	LineID    string   `json:"lineId" form:"lineId" binding:"required"`
	Quantity  int      `json:"quantity" form:"quantity"`
	UnitPrice *float64 `json:"unitPrice" form:"unitPrice"`
}

type RegisterReceiptReq struct {
	ProjectID   string           `json:"projectId" form:"projectId"`
	OrderID     string           `json:"orderId" form:"orderId" binding:"required"`
	WarehouseID string           `json:"warehouseId" form:"warehouseId"`
	RequestID   string           `json:"requestId" form:"requestId"`
	Remark      string           `json:"remark" form:"remark"`
	OperatorID  string           `json:"-" form:"-"`
	ReceivedAt  *utils.JSONTime  `json:"receivedAt" form:"receivedAt"`
	Lines       []ReceiptLineReq `json:"lines" form:"lines" binding:"required"`

	// AttachmentIDs 是收货凭证（媒体库附件 id）；收货必须有凭证。
	AttachmentIDs []int64 `json:"attachmentIds" form:"attachmentIds"`
}

type ProductionInboundReq struct {
	ProjectID   string `json:"projectId" form:"projectId"`
	SourceID    string `json:"sourceId" form:"sourceId" binding:"required"`
	WarehouseID string `json:"warehouseId" form:"warehouseId"`
	ProductID   string `json:"productId" form:"productId"`
	VariantID   string `json:"variantId" form:"variantId" binding:"required"`
	SKUCode     string `json:"skuCode" form:"skuCode"`
	Quantity    int    `json:"quantity" form:"quantity"`

	UnitCost   *float64        `json:"unitCost" form:"unitCost"`
	RequestID  string          `json:"requestId" form:"requestId"`
	Remark     string          `json:"remark" form:"remark"`
	OperatorID string          `json:"-" form:"-"`
	ReceivedAt *utils.JSONTime `json:"receivedAt" form:"receivedAt"`
}

type ListPurchaseHistoryReq struct {
	ProjectID string `form:"projectId"`
	SKUCode   string `form:"skuCode"`
	VariantID string `form:"variantId"`
	SourceID  string `form:"sourceId"`
	OrderID   string `form:"orderId"`
	Page      int    `form:"page"`
	Size      int    `form:"size"`
}

type PurchaseStatusReq struct {
	ProjectID string `json:"projectId" form:"projectId"`
	ID        string `json:"id" form:"id" binding:"required"`
	Remark    string `json:"remark" form:"remark"`
}

type PurchaseListQueryReq struct {
	ListQuery string   `form:"-" json:"-" listquery:"status[],sourceId[],keyword,page,limit"`
	ProjectID string   `form:"project"`
	Status    string   `form:"-"`
	Statuses  []string `form:"status"`
	SourceID  string   `form:"-"`
	SourceIDs []string `form:"sourceId"`
	Keyword   string   `form:"keyword"`
	Page      int      `form:"page"`
	Limit     int      `form:"limit"`
}

// PurchaseNewQueryReq 是采购新建页的查询参数：从库存预警「去采购」带出首行预填。
type PurchaseNewQueryReq struct {
	ListQuery string `form:"-" json:"-" listquery:"project,status[],sourceId[],keyword,page,limit"`
	ProjectID string `form:"project"`
	SKUCode   string `form:"skuCode"`
	Qty       string `form:"qty"`
}

// PurchaseAssignQueryReq 是采购单分配抽屉的查询参数。
type PurchaseAssignQueryReq struct {
	ProjectID string `form:"projectId"`
	RecordID  string `form:"recordId"`
}

// PurchaseSettingsForm 是采购设置页表单。
type PurchaseSettingsForm struct {
	ProjectID             string `form:"projectId"`
	DefaultCurrency       string `form:"defaultCurrency"`
	DefaultTermDays       string `form:"defaultTermDays"`
	MatchTolerancePct     string `form:"matchTolerancePct"`
	DueAlertDays          string `form:"dueAlertDays"`
	CodePrefix            string `form:"codePrefix"`
	RequireReceiptVoucher string `form:"requireReceiptVoucher"`
}

// BillForm 是记账单抽屉表单。
type BillForm struct {
	ProjectID     string  `form:"projectId"`
	BillNo        string  `form:"billNo"`
	SourceID      string  `form:"sourceId"`
	Currency      string  `form:"currency"`
	Amount        float64 `form:"amount"`
	BookedAt      string  `form:"bookedAt"`
	OrderID       string  `form:"orderId"`
	AttachmentIDs []int64 `form:"attachmentIds"`
	Remark        string  `form:"remark"`
}

// PaymentForm 是登记付款抽屉表单。
type PaymentForm struct {
	ProjectID         string  `form:"projectId"`
	PaymentNo         string  `form:"paymentNo"`
	SourceID          string  `form:"sourceId"`
	BillID            string  `form:"billId"`
	OrderID           string  `form:"orderId"`
	Currency          string  `form:"currency"`
	Amount            float64 `form:"amount"`
	BillAppliedAmount float64 `form:"billAppliedAmount"`
	Method            string  `form:"method"`
	PaidAt            string  `form:"paidAt"`
	AttachmentIDs     []int64 `form:"attachmentIds"`
	Remark            string  `form:"remark"`
}

// FinanceDrawerQuery 是账单/付款抽屉的查询参数。
type FinanceDrawerQuery struct {
	Project  string `form:"project" validate:"required"`
	SourceID string `form:"sourceId" validate:"required"`
	OrderID  string `form:"orderId"`
	// BillID 从「未结账单」页签的登记付款入口带过来，抽屉里自动选中该账单。
	BillID string `form:"billId"`
}

// PurchaseReturnItemReq 是采购退货单行请求（支持可选关联原收货行与原批次追溯扣减）。
type PurchaseReturnItemReq struct {
	SKUCode       string   `json:"skuCode" form:"skuCode"`
	Quantity      int      `json:"quantity" form:"quantity"`
	UnitCost      *float64 `json:"unitCost,omitempty" form:"unitCost"`
	ReceiptItemID string   `json:"receiptItemId,omitempty" form:"receiptItemId"`
	SourceBatchID string   `json:"sourceBatchId,omitempty" form:"sourceBatchId"`
}

// PurchaseReturnForm 是采购退货抽屉的表单（平行数组成对提交 SKU × 数量，可选携带原收货行与原批次）。
type PurchaseReturnForm struct {
	ProjectID     string   `form:"projectId"`
	OrderID       string   `form:"orderId"`
	WarehouseID   string   `form:"warehouseId"`
	ReasonCode    string   `form:"reasonCode"`
	Reason        string   `form:"reason"`
	SKUCode       []string `form:"skuCode"`
	Quantity      []string `form:"quantity"`
	ReceiptItemID []string `form:"receiptItemId"`
	SourceBatchID []string `form:"sourceBatchId"`
	AttachmentIDs []int64  `form:"attachmentIds"`
}

// PurchaseReturnQuery 是采购退货抽屉的查询参数。
type PurchaseReturnQuery struct {
	WarehouseID string `form:"warehouseId"`
	ProjectID   string `form:"projectId"`
	OrderID     string `form:"orderId" binding:"required"`
}

// PurchaseReturnDetailQuery 是采购退货详情抽屉的查询参数。
type PurchaseReturnDetailQuery struct {
	ID        string `form:"id" binding:"required"`
	ProjectID string `form:"project"`
}
