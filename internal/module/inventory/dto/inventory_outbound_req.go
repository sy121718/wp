package inventorydto

import (
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/pagination"
)

// OutboundOrderQuery 是仓库出库单 / 退货入库单的查询参数。
type OutboundOrderQuery struct {
	ProjectID   string `form:"projectId"`
	Status      string `form:"status"`
	Keyword     string `form:"keyword"`
	WarehouseID string `form:"warehouseId"`
	Page        int    `form:"page"`
	Size        int    `form:"size"`
}

// OutboundOrderIDReq 按 id 读单条出库单 / 退货入库单。
type OutboundOrderIDReq struct {
	ProjectID string `form:"projectId"`
	ID        string `form:"id" binding:"required"`
}

// OutboundOrderResp 是出库单的页面视图。
type OutboundOrderResp struct {
	CanShip, CanReceive bool `json:"-"`
	ID                  string
	Code                string
	SourceRef           string
	Status              string
	ReceiverName        string
	ReceiverPhone       string
	ReceiverAddress     string
	CarrierName         string
	TrackingNo          string
	ShippingCostText    string
	HasVoucher          bool
	WeightText          string
	Remark              string
	FrozenAt            string
	Items               []*OutboundItemResp
	CreateTime          string
}

// OutboundItemResp 是出库单明细视图：商品型号 / 口味 与 实际出库 SKU 分列。
type OutboundItemResp struct {
	ID                   string
	ProductName          string
	VariantLabel         string
	Disposition          string
	SKUCode              string
	Quantity             int
	ShippedQuantity      int
	WarehouseID          string
	WarehouseName        string
	UnitCostSnapshotText string
}

// OutboundOrderPageResp 是出库单列表页数据。
type OutboundOrderPageResp struct {
	Title           string `view:"title"`
	ProjectID       string
	SelectedProject string
	Projects        []projectcontract.ProjectResp
	List            []*OutboundOrderResp
	Total           int64
	Page            int
	Size            int
	Status          string
	Keyword         string
	StatusOptions   []OutboundOptionResp
	WarehouseID     string
	Warehouses      []OutboundOptionResp
	Pagination      pagination.Page
	FilterQuery     string
}

// OutboundOptionResp 是状态下拉项。
type OutboundOptionResp struct {
	Value string
	Label string
}

// ShipOutboundReq 是仓库发包提交：按明细选实发仓与实发数量，必带凭证。
type ShipOutboundReq struct {
	ProjectID     string  `form:"projectId"`
	ID            string  `form:"id" binding:"required"`
	CarrierName   string  `form:"carrierName"`
	TrackingNo    string  `form:"trackingNo"`
	ShippingCost  string  `form:"shippingCost"`
	Weight        string  `form:"weight"`
	Remark        string  `form:"remark"`
	AttachmentIDs []int64 `form:"attachmentIds"`
	// VouchersText 是抽屉里的逗号分隔凭证 ID（与 attachmentIds 平行；控制器归并）。
	VouchersText   string   `form:"vouchers"`
	ItemID         []string `form:"itemId"`
	ItemWarehouse  []string `form:"itemWarehouse"`
	ItemShipQty    []string `form:"itemShipQty"`
	ItemBatchPicks []string `form:"itemBatchPicks"`
	OperatorID     string   `form:"-" json:"-"`
	OperatorName   string   `form:"-" json:"-"`
}

// ReturnInboundLineReq 是退货入库提交时的一行处置。
type ReturnInboundLineReq struct {
	ItemID      string `json:"itemId" form:"itemId"`
	Quantity    string `json:"quantity" form:"quantity"`
	Disposition string `json:"disposition" form:"disposition"`
	WarehouseID string `json:"warehouseId" form:"warehouseId"`
}

// ReceiveReturnInboundReq 是退货入库验货提交。
type ReceiveReturnInboundReq struct {
	ProjectID       string   `form:"projectId"`
	ID              string   `form:"id" binding:"required"`
	Remark          string   `form:"remark"`
	AttachmentIDs   []int64  `form:"attachmentIds"`
	VouchersText    string   `form:"vouchers"`
	LineItemID      []string `form:"lineItemId"`
	LineQuantity    []string `form:"lineQuantity"`
	LineDisposition []string `form:"lineDisposition"`
	LineWarehouse   []string `form:"lineWarehouse"`
	OperatorID      string   `form:"-" json:"-"`
	OperatorName    string   `form:"-" json:"-"`
}

// CreateOutboundReq 是订单侧创建出库单的请求。
type CreateOutboundReq struct {
	ReservationRef   string            `json:"-" form:"-"`
	ProjectID        string            `form:"projectId"`
	SourceRef        string            `form:"sourceRef"`
	ReceiverName     string            `form:"receiverName"`
	ReceiverPhone    string            `form:"receiverPhone"`
	ReceiverCountry  string            `form:"receiverCountry"`
	ReceiverProvince string            `form:"receiverProvince"`
	ReceiverCity     string            `form:"receiverCity"`
	ReceiverDistrict string            `form:"receiverDistrict"`
	ReceiverAddress  string            `form:"receiverAddress"`
	ReceiverZip      string            `form:"receiverZip"`
	CarrierName      string            `form:"carrierName"`
	TrackingNo       string            `form:"trackingNo"`
	Currency         string            `form:"currency"`
	ShippingCost     *float64          `form:"shippingCost"`
	Remark           string            `form:"remark"`
	OperatorID       string            `form:"operatorId"`
	OperatorName     string            `form:"operatorName"`
	Lines            []OutboundLineReq `json:"lines" form:"-"`
}

// OutboundLineReq 是出库单明细行（商品型号/口味展示快照 + SKU + 数量）。
type OutboundLineReq struct {
	ProductName  string `json:"productName"`
	VariantLabel string `json:"variantLabel"`
	SKUCode      string `json:"skuCode"`
	Quantity     int    `json:"quantity"`
}

// CreateReturnInboundReq 是订单侧创建退货入库单的请求。
type CreateReturnInboundReq struct {
	ProjectID    string                    `form:"projectId"`
	SourceRef    string                    `form:"sourceRef"`
	Remark       string                    `form:"remark"`
	OperatorID   string                    `form:"operatorId"`
	OperatorName string                    `form:"operatorName"`
	Lines        []ReturnInboundCreateLine `json:"lines" form:"-"`
}

// ReturnInboundCreateLine 是退货入库明细行。
type ReturnInboundCreateLine struct {
	SKUCode          string   `json:"skuCode"`
	Quantity         int      `json:"quantity"`
	UnitCostSnapshot *float64 `json:"unitCostSnapshot"`
}

// OutboundFormResp 是发包抽屉与只读详情抽屉的渲染数据。
type OutboundFormResp struct {
	SelectedProject  string
	Outbound         *OutboundOrderResp
	Warehouses       []*WarehouseResp
	BatchAllocations []BatchAllocationItemResp
	CostAdjustments  []CostAdjustmentItemResp
	IsReversed       bool
	CanReverse       bool
}

// ReturnInboundFormResp 是退货验货抽屉的渲染数据。
type ReturnInboundFormResp struct {
	SelectedProject string
	Inbound         *OutboundOrderResp
	Warehouses      []*WarehouseResp
}
