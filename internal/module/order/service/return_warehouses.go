package orderservice

import (
	"context"
	"strings"

	inventorycontract "go_wp/internal/module/inventory/contract"
	orderdto "go_wp/internal/module/order/dto"
)

type ReturnWarehouseReader interface {
	ListWarehouses(context.Context, *inventorycontract.ListWarehouseReq) ([]*inventorycontract.WarehouseResp, error)
}

// ReturnWarehouses 拒绝和补退款不涉及入库，只有审核可自动收货与确认收货时读取。
func ReturnWarehouses(ctx context.Context, reader ReturnWarehouseReader, r *orderdto.ReturnResp, action string) ([]orderdto.ReturnWarehouseResp, error) {
	if reader == nil || !(action == "approve" && r.CanApprove || action == "receive" && r.CanReceive) {
		return nil, nil
	}
	list, err := reader.ListWarehouses(ctx, &inventorycontract.ListWarehouseReq{ProjectID: r.ProjectID})
	if err != nil {
		return nil, err
	}
	out := make([]orderdto.ReturnWarehouseResp, 0, len(list))
	for _, w := range list {
		if w == nil || w.ProjectID != r.ProjectID || strings.TrimSpace(w.ID) == "" || (w.Status != "" && w.Status != "active") {
			continue
		}
		out = append(out, orderdto.ReturnWarehouseResp{ID: w.ID, Name: w.Name, Code: w.Code, IsDefault: w.IsDefault})
	}
	return out, nil
}
