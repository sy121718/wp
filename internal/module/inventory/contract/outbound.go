package inventorycontract

import "context"

// OutboundDraft 是订单侧请仓库出库的请求（不透明 source_ref，仓库不解析订单语义）。
type OutboundDraft struct {
	ProjectID        string
	SourceRef        string
	ReceiverName     string
	ReceiverPhone    string
	ReceiverCountry  string
	ReceiverProvince string
	ReceiverCity     string
	ReceiverDistrict string
	ReceiverAddress  string
	ReceiverZip      string
	CarrierName      string
	TrackingNo       string
	Currency         string
	ShippingCost     *float64
	Remark           string
	OperatorID       string
	OperatorName     string
	Lines            []OutboundLine
}

// OutboundLine 是出库明细行（型号/口味展示快照 + SKU + 数量）。
type OutboundLine struct {
	ProductName  string
	VariantLabel string
	SKUCode      string
	Quantity     int
}

// ReturnInboundDraft 是订单侧请仓库退货入库的请求。
type ReturnInboundDraft struct {
	ProjectID    string
	SourceRef    string
	Remark       string
	OperatorID   string
	OperatorName string
	Lines        []ReturnInboundLine
}

// ReturnInboundLine 是退货入库明细行（SKU × 数量 + 原出库成本快照）。
type ReturnInboundLine struct {
	SKUCode          string
	Quantity         int
	UnitCostSnapshot *float64
}

// OutboundOrderFacts 是订单侧按 source_ref 回读的出库单事实（成本与运单）。
type OutboundOrderFacts struct {
	Status     string
	CarrierName string
	TrackingNo  string
	// UnitCostBySKU 是实发单位成本快照（主币种，按 SKU 求和后由订单折算净出库成本）。
	UnitCostBySKU map[string]float64
	ShippedQtyBySKU map[string]int
}

// OutboundOperator 是订单域对仓库出库单 / 退货入库单的写读契约。
type OutboundOperator interface {
	// CreateOutbound 建出库单（不扣库存）。
	CreateOutbound(ctx context.Context, in *OutboundDraft) (id string, err error)
	// CancelOutbound 取消待出库单（未发包时撤单）。
	CancelOutbound(ctx context.Context, projectID, id string) error
	// OutboundFactsBySourceRef 按引用号回读已发包的出库单事实。
	OutboundFactsBySourceRef(ctx context.Context, projectID, sourceRef string) (*OutboundOrderFacts, error)
	// CreateReturnInbound 建退货入库单（待仓库验货）。
	CreateReturnInbound(ctx context.Context, in *ReturnInboundDraft) (id string, err error)
}
