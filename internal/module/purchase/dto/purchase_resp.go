package purchasedto

import (
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
)

type PurchaseLineResp struct {
	ID                  string  `json:"id"`
	SKUCode             string  `json:"skuCode"`
	Quantity            int     `json:"quantity"`
	ReceivedQuantity    int     `json:"receivedQuantity"`
	OutstandingQuantity int     `json:"outstandingQuantity"`
	UnitPrice           float64 `json:"unitPrice"`
	Sort                int     `json:"sort"`
	Remark              string  `json:"remark"`
}

type PurchaseOrderResp struct {
	CanReceipt bool `json:"-"`

	ID            string `json:"id"`
	ProjectID     string `json:"projectId"`
	Code          string `json:"code"`
	SourceID      string `json:"sourceId"`
	SourceName    string `json:"sourceName"`
	SourceType    string `json:"sourceType"`
	WarehouseID   string `json:"warehouseId"`
	WarehouseName string `json:"warehouseName"`

	Status     string          `json:"status"`
	OrderedAt  utils.JSONTime  `json:"orderedAt"`
	ExpectedAt *utils.JSONTime `json:"expectedAt"`
	Remark     string          `json:"remark"`
	OperatorID string          `json:"operatorId"`

	TotalQuantity       int                 `json:"totalQuantity"`
	ReceivedQuantity    int                 `json:"receivedQuantity"`
	OutstandingQuantity int                 `json:"outstandingQuantity"`
	ProgressPercent     int                 `json:"progressPercent"`
	Lines               []*PurchaseLineResp `json:"lines"`
	CreatedAt           utils.JSONTime      `json:"createdAt"`
	UpdatedAt           utils.JSONTime      `json:"updatedAt"`
	ShippingFee         float64             `json:"shippingFee"`
	TaxFee              float64             `json:"taxFee"`
	OtherFee            float64             `json:"otherFee"`
	// Frozen 表示单据已完结冻结：录错只能走更正（不提供解冻 / 反完结）。
	Frozen bool `json:"frozen"`
}

type ReceiptItemResp struct {
	ID        string  `json:"id,omitempty"`
	LineID    string  `json:"lineId"`
	SKUCode   string  `json:"skuCode"`
	Quantity  int     `json:"quantity"`
	UnitPrice float64 `json:"unitPrice"`
	BatchID   string  `json:"batchId,omitempty"`
}

type ReceiptResp struct {
	ID              string         `json:"id"`
	Code            string         `json:"code"`
	Kind            string         `json:"kind"`
	OrderID         string         `json:"orderId"`
	OrderCode       string         `json:"orderCode"`
	SourceID        string         `json:"sourceId"`
	SourceName      string         `json:"sourceName"`
	WarehouseID     string         `json:"warehouseId"`
	WarehouseName   string         `json:"warehouseName"`
	Status          string         `json:"status"`
	MovementBatchID string         `json:"movementBatchId"`
	Remark          string         `json:"remark"`
	OperatorID      string         `json:"operatorId"`
	ReceivedAt      utils.JSONTime `json:"receivedAt"`

	Idempotent bool               `json:"idempotent"`
	Items      []*ReceiptItemResp `json:"items"`

	// AttachmentIDs 是收货凭证（媒体库附件 id）；空表示未上传。
	AttachmentIDs []int64 `json:"attachmentIds"`
}

type PurchaseHistoryResp struct {
	ReceiptID       string         `json:"receiptId"`
	ReceiptCode     string         `json:"receiptCode"`
	Kind            string         `json:"kind"`
	OrderID         string         `json:"orderId"`
	OrderCode       string         `json:"orderCode"`
	SourceID        string         `json:"sourceId"`
	SourceName      string         `json:"sourceName"`
	SourceType      string         `json:"sourceType"`
	WarehouseID     string         `json:"warehouseId"`
	WarehouseName   string         `json:"warehouseName"`
	SKUCode         string         `json:"skuCode"`
	Quantity        int            `json:"quantity"`
	UnitPrice       float64        `json:"unitPrice"`
	MovementBatchID string         `json:"movementBatchId"`
	Remark          string         `json:"remark"`
	OperatorID      string         `json:"operatorId"`
	ReceivedAt      utils.JSONTime `json:"receivedAt"`
}

type PurchaseOrderPageResp struct {
	FilterStatuses []string             `json:"-"`
	FilterSources  []string             `json:"-"`
	FilterKeyword  string               `json:"-"`
	Pagination     pagination.Page      `json:"-"`
	List           []*PurchaseOrderResp `json:"list"`
	Total          int64                `json:"total"`
	Page           int                  `json:"page"`
	Limit          int                  `json:"limit"`
}
