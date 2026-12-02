package inventoryservice

import (
	"context"
	"strconv"
	"strings"

	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	inventorymodel "go_wp/internal/module/inventory/model"
	json "go_wp/pkg/jsonx"
)

// outboundResp 组装出库单 / 退货入库单的页面视图（统一按 id 读回）。
func (s *Service) outboundResp(ctx context.Context, projectID, id string) (*inventorydto.OutboundOrderResp, error) {
	if oe, oerr := s.m.LockOutboundTx(ctx, nil, projectID, id); oerr == nil && oe != nil {
		return s.buildOutboundResp(ctx, projectID, oe)
	}
	ri, rerr := s.m.LockReturnInboundTx(ctx, nil, projectID, id)
	if rerr != nil || ri == nil {
		return nil, inventoryenums.Err(inventoryenums.ErrOutboundNotFound)
	}
	return s.buildReturnInboundResp(ctx, projectID, ri)
}

func (s *Service) buildOutboundResp(ctx context.Context, projectID string,
	e *inventorymodel.OutboundOrderEntity) (*inventorydto.OutboundOrderResp, error) {
	items, err := s.m.ListOutboundItemsTx(ctx, nil, projectID, e.ID)
	if err != nil {
		return nil, err
	}
	names := s.outboundWarehouseNames(ctx, projectID)
	resp := &inventorydto.OutboundOrderResp{
		ID: e.ID, Code: e.Code, SourceRef: e.SourceRef, Status: e.Status,
		ReceiverName: e.ReceiverName, ReceiverPhone: e.ReceiverPhone,
		ReceiverAddress: receiverAddress(e), CarrierName: e.CarrierName, TrackingNo: e.TrackingNo,
		Remark: e.Remark, HasVoucher: len(e.VoucherAttachments) > 2,
		Items:    make([]*inventorydto.OutboundItemResp, 0, len(items)),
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
			WarehouseID: it.WarehouseID, WarehouseName: names[it.WarehouseID], UnitCostSnapshotText: costText,
		})
	}
	return resp, nil
}

func (s *Service) buildReturnInboundResp(ctx context.Context, projectID string,
	e *inventorymodel.ReturnInboundEntity) (*inventorydto.OutboundOrderResp, error) {
	items, err := s.m.ListReturnInboundItemsTx(ctx, nil, projectID, e.ID)
	if err != nil {
		return nil, err
	}
	names := s.outboundWarehouseNames(ctx, projectID)
	resp := &inventorydto.OutboundOrderResp{
		ID: e.ID, Code: e.Code, SourceRef: e.SourceRef, Status: e.Status, Remark: e.Remark,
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
			VariantLabel: it.Disposition,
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
	limit, offset := outboundPageArgs(req.Page, req.Size)
	rows, total, lerr := s.m.ListOutboundRows(ctx, pid, strings.TrimSpace(req.Status), strings.TrimSpace(req.Keyword), limit, offset)
	if lerr != nil {
		return nil, lerr
	}
	out := &inventorydto.OutboundOrderPageResp{
		ProjectID: pid, SelectedProject: pid, Total: total, Page: req.Page, Size: limit,
		Status: strings.TrimSpace(req.Status), Keyword: strings.TrimSpace(req.Keyword),
		List: make([]*inventorydto.OutboundOrderResp, 0, len(rows)),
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
	limit, offset := outboundPageArgs(req.Page, req.Size)
	rows, total, lerr := s.m.ListReturnInboundRows(ctx, pid, strings.TrimSpace(req.Status), strings.TrimSpace(req.Keyword), limit, offset)
	if lerr != nil {
		return nil, lerr
	}
	out := &inventorydto.OutboundOrderPageResp{
		ProjectID: pid, SelectedProject: pid, Total: total, Page: req.Page, Size: limit,
		Status: strings.TrimSpace(req.Status), Keyword: strings.TrimSpace(req.Keyword),
		List: make([]*inventorydto.OutboundOrderResp, 0, len(rows)),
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
	e, lerr := s.m.LockOutboundTx(ctx, nil, pid, req.ID)
	if lerr != nil {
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
	e, lerr := s.m.LockReturnInboundTx(ctx, nil, pid, req.ID)
	if lerr != nil {
		return nil, lerr
	}
	return s.buildReturnInboundResp(ctx, pid, e)
}

func outboundPageArgs(page, size int) (limit, offset int) {
	limit = 20
	if size > 0 && size <= 200 {
		limit = size
	}
	if page < 1 {
		page = 1
	}
	return limit, (page - 1) * limit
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
