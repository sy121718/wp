package inventorycontract

import (
	"context"

	"gorm.io/gorm"

	inventorydto "go_wp/internal/module/inventory/dto"
)

// OutboundDraft 是订单侧请仓库出库的请求（不透明 source_ref，仓库不解析订单语义）。
type OutboundDraft struct {
	ReservationRef   string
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
type OutboundLine = inventorydto.OutboundLineReq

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
type ReturnInboundLine = inventorydto.ReturnInboundCreateLine

// OutboundOrderFacts 是订单侧按 source_ref 回读的出库单事实（成本与运单）。
type OutboundOrderFacts struct {
	Status      string
	CarrierName string
	TrackingNo  string
	// UnitCostBySKU 是实发单位成本快照（主币种）。
	UnitCostBySKU   map[string]float64
	ShippedQtyBySKU map[string]int
	// ShippingBaseCost 是实际运费的主币种快照（发货运费币种 × 冻结汇率；缺汇率时为 nil）。
	ShippingBaseCost *float64
	// ShippingCurrency / ShippingFXRate 供订单侧核对与展示。
	ShippingCurrency string
	ShippingFXRate   *float64
}

// ReturnInboundFacts 是订单侧按 source_ref 回读的退货入库事实。
type ReturnInboundFacts struct {
	Status string
	// RestockedCost 是良品回库的原出库成本合计（主币种）：仅 disposition=good 的明细计入；
	// 报废不回库、成本留在原订单。
	RestockedCost float64
}

// OutboundOperator 是订单域对仓库出库单 / 退货入库单的写读契约。
type OutboundOperator interface {
	OutboundFactsTx(ctx context.Context, tx *gorm.DB, projectID, sourceRef string) (*OutboundOrderFacts, error)
	// OutboundFactsByRefsTx 在调用方事务内按引用号批次一次回读已发包的出库单事实。
	OutboundFactsByRefsTx(ctx context.Context, tx *gorm.DB, projectID string, sourceRefs []string) (map[string]*OutboundOrderFacts, error)
	ReturnInboundFactsTx(ctx context.Context, tx *gorm.DB, projectID, sourceRef string) (*ReturnInboundFacts, error)
	CancelAftersaleDraftsTx(ctx context.Context, tx *gorm.DB, projectID, outboundRef, inboundRef string) error
	// CancelOutboundDraftsTx 在调用方事务内按确定锁序撤销多张待出库单；任一已发包则整体拒绝。
	// 已撤销或不存在的引用按幂等跳过。
	CancelOutboundDraftsTx(ctx context.Context, tx *gorm.DB, projectID string, sourceRefs []string) error
	// CreateOutboundTx 与 CreateReturnInboundTx 随调用方事务提交。
	CreateOutboundTx(ctx context.Context, tx *gorm.DB, in *OutboundDraft) (string, error)
	CreateReturnInboundTx(ctx context.Context, tx *gorm.DB, in *ReturnInboundDraft) (string, error)

	// CreateOutbound 建出库单（不扣库存）。
	CreateOutbound(ctx context.Context, in *OutboundDraft) (id string, err error)
	// CancelOutbound 取消待出库单（未发包时撤单）。
	CancelOutbound(ctx context.Context, projectID, id string) error
	// OutboundFactsBySourceRef 按引用号回读已发包的出库单事实。
	OutboundFactsBySourceRef(ctx context.Context, projectID, sourceRef string) (*OutboundOrderFacts, error)
	// CreateReturnInbound 建退货入库单（待仓库验货）。
	CreateReturnInbound(ctx context.Context, in *ReturnInboundDraft) (id string, err error)
	// ReturnInboundFactsBySourceRef 按引用号回读退货入库单事实；未验货完成返回 nil。
	ReturnInboundFactsBySourceRef(ctx context.Context, projectID, sourceRef string) (*ReturnInboundFacts, error)
}

// OutboundShippedListener 由订单域实现：仓库发包完成（出库单冻结）后回调，订单侧据此推进履约。
// 反向端口属正常接线（调用方持接口、被调方实现）。
type OutboundShippedListener interface {
	// OutboundShipped 出库单发包后通知订单域：source_ref 为订单维度引用号。
	OutboundShipped(ctx context.Context, projectID, sourceRef string) error
}

// AftersaleWarehouseListener 接收同一仓库事务中的冻结单据事件。
type AftersaleWarehouseListener interface {
	AftersaleWarehouseChangedTx(ctx context.Context, tx *gorm.DB, projectID, sourceRef string) error
}
