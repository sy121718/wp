package inventoryservice

import (
	"context"
	"errors"
	"go_wp/pkg/pagination"
	"strconv"
	"strings"

	"gorm.io/gorm"

	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	inventorymodel "go_wp/internal/module/inventory/model"
	json "go_wp/pkg/jsonx"
)

// outboundResp 组装出库单 / 退货入库单的页面视图（统一按 id 在事务内读回）。
func (s *Service) outboundResp(ctx context.Context, projectID, id string) (*inventorydto.OutboundOrderResp, error) {
	var oe *inventorymodel.OutboundOrderEntity
	var ri *inventorymodel.ReturnInboundEntity
	terr := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		// 先按出库单找：找不到（ErrRecordNotFound）不是错误，继续按退货入库单找。
		// 早先把第一段的 not found 当致命错误返回，导致退货入库单永远查不到自己的详情。
		var lerr error
		oe, lerr = s.m.LockOutboundTx(ctx, tx, projectID, id)
		if lerr != nil && !errors.Is(lerr, gorm.ErrRecordNotFound) {
			return lerr
		}
		if oe != nil && oe.ID != "" {
			return nil
		}
		oe = nil
		ri, lerr = s.m.LockReturnInboundTx(ctx, tx, projectID, id)
		if lerr != nil && !errors.Is(lerr, gorm.ErrRecordNotFound) {
			return lerr
		}
		if ri != nil && ri.ID == "" {
			ri = nil
		}
		return nil
	})
	if terr != nil {
		return nil, inventoryenums.Err(inventoryenums.ErrOutboundNotFound)
	}
	if oe != nil {
		return s.buildOutboundResp(ctx, projectID, oe)
	}
	if ri != nil {
		return s.buildReturnInboundResp(ctx, projectID, ri)
	}
	return nil, inventoryenums.Err(inventoryenums.ErrOutboundNotFound)
}

// returnInboundResp 只按退货入库单读回视图：提交验收后走这里，不再先撞一次出库单。
func (s *Service) returnInboundResp(ctx context.Context, projectID, id string) (*inventorydto.OutboundOrderResp, error) {
	var ri *inventorymodel.ReturnInboundEntity
	terr := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		var lerr error
		ri, lerr = s.m.LockReturnInboundTx(ctx, tx, projectID, id)
		return lerr
	})
	if terr != nil || ri == nil || ri.ID == "" {
		return nil, inventoryenums.Err(inventoryenums.ErrOutboundNotFound)
	}
	return s.buildReturnInboundResp(ctx, projectID, ri)
}

func (s *Service) buildOutboundResp(ctx context.Context, projectID string,
	e *inventorymodel.OutboundOrderEntity) (*inventorydto.OutboundOrderResp, error) {
	names := s.outboundWarehouseNames(ctx, projectID)
	var items []*inventorymodel.OutboundItemEntity
	if err := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		var lerr error
		items, lerr = s.m.ListOutboundItemsTx(ctx, tx, projectID, e.ID)
		return lerr
	}); err != nil {
		return nil, err
	}
	resp := &inventorydto.OutboundOrderResp{
		CanShip: e.Status == outboundStatusPending,
		ID:      e.ID, Code: e.Code, SourceRef: e.SourceRef, Status: e.Status,
		ReceiverName: e.ReceiverName, ReceiverPhone: e.ReceiverPhone,
		ReceiverAddress: receiverAddress(e), CarrierName: e.CarrierName, TrackingNo: e.TrackingNo,
		Remark: e.Remark, HasVoucher: len(e.VoucherAttachments) > 2,
		Items: make([]*inventorydto.OutboundItemResp, 0, len(items)),
	}
	if e.ShippingCost != nil {
		resp.ShippingCostText = strconv.FormatFloat(*e.ShippingCost, 'f', 2, 64)
	}
	if e.Weight != nil {
		resp.WeightText = strconv.FormatFloat(*e.Weight, 'f', 3, 64)
	}
	if e.FrozenAt != nil {
		resp.FrozenAt = e.FrozenAt.Format("2006-01-02 15:04")
	}
	resp.CreateTime = e.CreateTime.Format("2006-01-02 15:04")
	for _, it := range items {
		costText := ""
		if it.UnitCostSnapshot != nil {
			costText = strconv.FormatFloat(*it.UnitCostSnapshot, 'f', 2, 64)
		}
		resp.Items = append(resp.Items, &inventorydto.OutboundItemResp{
			ID: it.ID, ProductName: it.ProductName, VariantLabel: it.VariantLabel, SKUCode: it.SKUCode,
			Quantity: it.Quantity, ShippedQuantity: it.ShippedQuantity,
			WarehouseID: ptrText(it.WarehouseID), WarehouseName: names[ptrText(it.WarehouseID)],
			UnitCostSnapshotText: costText,
		})
	}
	return resp, nil
}

func (s *Service) buildReturnInboundResp(ctx context.Context, projectID string,
	e *inventorymodel.ReturnInboundEntity) (*inventorydto.OutboundOrderResp, error) {
	names := s.outboundWarehouseNames(ctx, projectID)
	var items []*inventorymodel.ReturnInboundItemEntity
	if err := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		var lerr error
		items, lerr = s.m.ListReturnInboundItemsTx(ctx, tx, projectID, e.ID)
		return lerr
	}); err != nil {
		return nil, err
	}
	resp := &inventorydto.OutboundOrderResp{
		CanReceive: e.Status == returnInboundStatusPending,
		ID:         e.ID, Code: e.Code, SourceRef: e.SourceRef, Status: e.Status, Remark: e.Remark,
		HasVoucher: len(e.VoucherAttachments) > 2,
		Items:      make([]*inventorydto.OutboundItemResp, 0, len(items)),
	}
	if e.FrozenAt != nil {
		resp.FrozenAt = e.FrozenAt.Format("2006-01-02 15:04")
	}
	resp.CreateTime = e.CreateTime.Format("2006-01-02 15:04")
	for _, it := range items {
		wh := ""
		if it.WarehouseID != nil {
			wh = *it.WarehouseID
		}
		costText := ""
		if it.UnitCostSnapshot != nil {
			costText = strconv.FormatFloat(*it.UnitCostSnapshot, 'f', 2, 64)
		}
		resp.Items = append(resp.Items, &inventorydto.OutboundItemResp{
			ID: it.ID, SKUCode: it.SKUCode, Quantity: it.Quantity, ShippedQuantity: it.Quantity,
			WarehouseID: wh, WarehouseName: names[wh], UnitCostSnapshotText: costText,
			Disposition: it.Disposition,
		})
	}
	return resp, nil
}

// ListOutboundOrders 仓库待出库 / 已出库列表。
func (s *Service) ListOutboundOrders(ctx context.Context, req *inventorydto.OutboundOrderQuery) (*inventorydto.OutboundOrderPageResp, error) {
	pid, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	page, limit := pagination.NormalizePageParams(req.Page, req.Size, 20, 200)
	filter := inventorymodel.OutboundRowFilter{
		ProjectID: pid, Status: strings.TrimSpace(req.Status), Keyword: strings.TrimSpace(req.Keyword),
		WarehouseID: strings.TrimSpace(req.WarehouseID),
	}
	total, lerr := s.m.CountOutboundRows(ctx, filter)
	if lerr != nil {
		return nil, lerr
	}
	pg := pagination.NewPage(total, page, limit)
	rows, lerr := s.m.ListOutboundRows(ctx, filter, limit, pagination.PageOffset(pg.Page, limit))
	if lerr != nil {
		return nil, lerr
	}
	out := &inventorydto.OutboundOrderPageResp{
		ProjectID: pid, SelectedProject: pid, Total: total, Page: pg.Page, Size: limit, Pagination: pg,
		Status: strings.TrimSpace(req.Status), Keyword: strings.TrimSpace(req.Keyword),
		WarehouseID: strings.TrimSpace(req.WarehouseID),
		List:        make([]*inventorydto.OutboundOrderResp, 0, len(rows)),
	}
	for _, e := range rows {
		if resp, rerr := s.buildOutboundResp(ctx, pid, e); rerr == nil && resp != nil {
			out.List = append(out.List, resp)
		}
	}
	return out, nil
}

// ListReturnInboundOrders 退货入库列表。
func (s *Service) ListReturnInboundOrders(ctx context.Context, req *inventorydto.OutboundOrderQuery) (*inventorydto.OutboundOrderPageResp, error) {
	pid, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	page, limit := pagination.NormalizePageParams(req.Page, req.Size, 20, 200)
	filter := inventorymodel.OutboundRowFilter{
		ProjectID: pid, Status: strings.TrimSpace(req.Status), Keyword: strings.TrimSpace(req.Keyword),
		WarehouseID: strings.TrimSpace(req.WarehouseID),
	}
	total, lerr := s.m.CountReturnInboundRows(ctx, filter)
	if lerr != nil {
		return nil, lerr
	}
	pg := pagination.NewPage(total, page, limit)
	rows, lerr := s.m.ListReturnInboundRows(ctx, filter, limit, pagination.PageOffset(pg.Page, limit))
	if lerr != nil {
		return nil, lerr
	}
	out := &inventorydto.OutboundOrderPageResp{
		ProjectID: pid, SelectedProject: pid, Total: total, Page: pg.Page, Size: limit, Pagination: pg,
		Status: strings.TrimSpace(req.Status), Keyword: strings.TrimSpace(req.Keyword),
		WarehouseID: strings.TrimSpace(req.WarehouseID),
		List:        make([]*inventorydto.OutboundOrderResp, 0, len(rows)),
	}
	for _, e := range rows {
		if resp, rerr := s.buildReturnInboundResp(ctx, pid, e); rerr == nil && resp != nil {
			out.List = append(out.List, resp)
		}
	}
	return out, nil
}

// GetOutboundOrder 读出库单详情。
func (s *Service) GetOutboundOrder(ctx context.Context, req *inventorydto.OutboundOrderIDReq) (*inventorydto.OutboundOrderResp, error) {
	pid, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	var e *inventorymodel.OutboundOrderEntity
	if lerr := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		var xerr error
		e, xerr = s.m.LockOutboundTx(ctx, tx, pid, req.ID)
		return xerr
	}); lerr != nil {
		return nil, lerr
	}
	return s.buildOutboundResp(ctx, pid, e)
}

// GetReturnInboundOrder 读退货入库单详情。
func (s *Service) GetReturnInboundOrder(ctx context.Context, req *inventorydto.OutboundOrderIDReq) (*inventorydto.OutboundOrderResp, error) {
	pid, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	var e *inventorymodel.ReturnInboundEntity
	if lerr := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		var xerr error
		e, xerr = s.m.LockReturnInboundTx(ctx, tx, pid, req.ID)
		if errors.Is(xerr, gorm.ErrRecordNotFound) {
			return inventoryenums.Err(inventoryenums.ErrReturnInboundNotFound)
		}
		return xerr
	}); lerr != nil {
		return nil, lerr
	}
	return s.buildReturnInboundResp(ctx, pid, e)
}

func receiverAddress(e *inventorymodel.OutboundOrderEntity) string {
	parts := []string{}
	for _, p := range []string{e.ReceiverCountry, e.ReceiverProvince, e.ReceiverCity, e.ReceiverDistrict, e.ReceiverAddress} {
		if strings.TrimSpace(p) != "" {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, " ")
}

var _ = json.RawMessage("[]")

// outboundWarehouseNames 取仓库名映射。
func (s *Service) outboundWarehouseNames(ctx context.Context, projectID string) map[string]string {
	out := map[string]string{}
	rows, err := s.m.ListWarehouses(ctx, projectID)
	if err != nil {
		return out
	}
	for _, w := range rows {
		if w != nil {
			out[w.ID] = w.Name
		}
	}
	return out
}

func ptrText(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
