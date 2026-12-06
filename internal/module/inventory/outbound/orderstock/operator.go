package orderstock

import (
	"context"

	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryservice "go_wp/internal/module/inventory/service"
	ordercontract "go_wp/internal/module/order/contract"
)

type Operator struct {
	svc *inventoryservice.Service
}

var _ ordercontract.StockOperator = (*Operator)(nil)
var _ ordercontract.StockRowLocator = (*Operator)(nil)

func New(svc *inventoryservice.Service) *Operator {
	return &Operator{svc: svc}
}

func (o *Operator) DeductStock(ctx context.Context, in *ordercontract.StockDeduction) (err error) {
	if in == nil {
		return nil
	}
	_, err = o.svc.DeductStock(ctx, &inventorydto.DeductStockReq{
		ProjectID:  in.ProjectID,
		ReasonCode: in.ReasonCode,
		SourceType: in.SourceType,
		SourceRef:  in.SourceRef,
		Remark:     in.Remark,
		Lines:      toStockLines(in.Lines),
	})
	return err
}

func (o *Operator) ChangeStock(ctx context.Context, in *ordercontract.StockAdjustment) (err error) {
	if in == nil {
		return nil
	}
	_, err = o.svc.RestockStock(ctx, &inventorydto.ChangeStockReq{
		ProjectID:  in.ProjectID,
		Direction:  "in",
		ReasonCode: in.ReasonCode,
		SourceType: in.SourceType,
		SourceRef:  in.SourceRef,
		Remark:     in.Remark,
		Lines:      toStockLines(in.Lines),
	})
	return err
}

func (o *Operator) DeductStockTx(ctx context.Context, tx *gorm.DB, in *ordercontract.StockDeduction) (err error) {
	if in == nil {
		return nil
	}
	return o.svc.DeductStockTx(ctx, tx, &inventorydto.DeductStockReq{
		ProjectID:  in.ProjectID,
		ReasonCode: in.ReasonCode,
		SourceType: in.SourceType,
		SourceRef:  in.SourceRef,
		Remark:     in.Remark,
		Lines:      toStockLines(in.Lines),
	})
}

func (o *Operator) ChangeStockTx(ctx context.Context, tx *gorm.DB, in *ordercontract.StockAdjustment) (err error) {
	if in == nil {
		return nil
	}
	return o.svc.RestockStockTx(ctx, tx, &inventorydto.ChangeStockReq{
		ProjectID:  in.ProjectID,
		Direction:  "in",
		ReasonCode: in.ReasonCode,
		SourceType: in.SourceType,
		SourceRef:  in.SourceRef,
		Remark:     in.Remark,
		Lines:      toStockLines(in.Lines),
	})
}

func (o *Operator) ReserveStockTx(ctx context.Context, tx *gorm.DB, in *ordercontract.StockReservation) (err error) {
	if in == nil {
		return nil
	}
	return o.svc.ReserveStockTx(ctx, tx, toReserveReq(in))
}

func (o *Operator) ReleaseStockTx(ctx context.Context, tx *gorm.DB, in *ordercontract.StockReservation) (err error) {
	if in == nil {
		return nil
	}
	return o.svc.ReleaseStockTx(ctx, tx, toReserveReq(in))
}

func (o *Operator) LocateStockRow(ctx context.Context, projectID, variantID, warehouseID string) (string, error) {
	return o.svc.LocateStockRow(ctx, projectID, variantID, warehouseID)
}

func toReserveReq(in *ordercontract.StockReservation) *inventorydto.ReserveStockReq {
	lines := make([]inventorydto.ReserveStockLine, 0, len(in.Lines))
	for _, l := range in.Lines {
		lines = append(lines, inventorydto.ReserveStockLine{
			ProductID:   l.ProductID,
			VariantID:   l.VariantID,
			SKUCode:     l.SKUCode,
			Quantity:    l.Quantity,
			WarehouseID: l.WarehouseID,
		})
	}
	return &inventorydto.ReserveStockReq{
		ProjectID:  in.ProjectID,
		SourceType: in.SourceType,
		SourceRef:  in.SourceRef,
		Remark:     in.Remark,
		Lines:      lines,
	}
}

func toStockLines(lines []ordercontract.StockLine) []inventorydto.StockChangeLineReq {
	if len(lines) == 0 {
		return nil
	}
	out := make([]inventorydto.StockChangeLineReq, 0, len(lines))
	for _, l := range lines {
		out = append(out, inventorydto.StockChangeLineReq{
			WarehouseID: l.WarehouseID,
			ProductID:   l.ProductID,
			VariantID:   l.VariantID,
			SKUCode:     l.SKUCode,
			Quantity:    l.Quantity,
		})
	}
	return out
}

var _ inventorycontract.OutboundOperator = (*Operator)(nil)

// CreateOutbound 建出库单。
func (o *Operator) CreateOutbound(ctx context.Context, in *inventorycontract.OutboundDraft) (string, error) {
	return o.svc.CreateOutboundDraft(ctx, in)
}

// CancelOutbound 撤销待出库单。
func (o *Operator) CancelOutbound(ctx context.Context, projectID, id string) error {
	return o.svc.CancelOutboundDraft(ctx, projectID, id)
}

// OutboundFactsBySourceRef 按引用号回读出库单事实。
func (o *Operator) OutboundFactsBySourceRef(ctx context.Context, projectID, sourceRef string) (*inventorycontract.OutboundOrderFacts, error) {
	return o.svc.OutboundFacts(ctx, projectID, sourceRef)
}

// CreateReturnInbound 建退货入库单。
func (o *Operator) CreateReturnInbound(ctx context.Context, in *inventorycontract.ReturnInboundDraft) (string, error) {
	return o.svc.CreateReturnInboundDraft(ctx, in)
}

// ReturnInboundFactsBySourceRef 按引用号回读退货入库事实（良品回库原成本）。
func (o *Operator) ReturnInboundFactsBySourceRef(ctx context.Context, projectID, sourceRef string) (*inventorycontract.ReturnInboundFacts, error) {
	return o.svc.ReturnInboundFacts(ctx, projectID, sourceRef)
}

// CreateOutboundTx 随订单事务建仓库出库单。
func (o *Operator) CreateOutboundTx(ctx context.Context, tx *gorm.DB, in *inventorycontract.OutboundDraft) (string, error) {
	return o.svc.CreateOutboundDraftTx(ctx, tx, in)
}

// CreateReturnInboundTx 随订单事务建仓库退货入库单。
func (o *Operator) CreateReturnInboundTx(ctx context.Context, tx *gorm.DB, in *inventorycontract.ReturnInboundDraft) (string, error) {
	return o.svc.CreateReturnInboundDraftTx(ctx, tx, in)
}

// OutboundFactsTx 回读订单事务内的出库事实。
func (o *Operator) OutboundFactsTx(ctx context.Context, tx *gorm.DB, projectID, sourceRef string) (*inventorycontract.OutboundOrderFacts, error) {
	return o.svc.OutboundFactsTx(ctx, tx, projectID, sourceRef)
}

// OutboundFactsByRefsTx 批量回读订单事务内多条出库单的冻结事实。
func (o *Operator) OutboundFactsByRefsTx(ctx context.Context, tx *gorm.DB, projectID string, sourceRefs []string) (map[string]*inventorycontract.OutboundOrderFacts, error) {
	return o.svc.OutboundFactsByRefsTx(ctx, tx, projectID, sourceRefs)
}

// ReturnInboundFactsTx 回读订单事务内的退货入库事实。
func (o *Operator) ReturnInboundFactsTx(ctx context.Context, tx *gorm.DB, projectID, sourceRef string) (*inventorycontract.ReturnInboundFacts, error) {
	return o.svc.ReturnInboundFactsTx(ctx, tx, projectID, sourceRef)
}

// CancelAftersaleDraftsTx 撤销仓库待处理单据。
func (o *Operator) CancelAftersaleDraftsTx(ctx context.Context, tx *gorm.DB, projectID, outboundRef, inboundRef string) error {
	return o.svc.CancelAftersaleDraftsTx(ctx, tx, projectID, outboundRef, inboundRef)
}
