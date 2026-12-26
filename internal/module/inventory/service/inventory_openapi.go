package inventoryservice

import (
	"context"
	"fmt"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	"go_wp/pkg/openapi"
	"go_wp/pkg/web/actor"
	"strings"
)

func (s *Service) WarehouseCatalog(ctx context.Context, q *inventorydto.WarehouseQuery) ([]*inventorydto.WarehouseResp, error) {
	rows, err := s.ListWarehouses(ctx, &inventorydto.ListWarehouseReq{ProjectID: q.ProjectID})
	if err != nil {
		return nil, err
	}
	// 不向代调会话交付第三方配置、密钥引用或扩展字段。
	for _, row := range rows {
		row.ThirdParty = nil
	}
	return rows, nil
}

func (s *Service) StockCatalog(ctx context.Context, q *inventorydto.StockQuery) ([]inventorydto.StockSummary, error) {
	rows, err := s.ListStocks(ctx, &inventorydto.ListStockReq{ProjectID: q.ProjectID, WarehouseID: q.WarehouseID, SKUCode: q.SKUCode, Page: q.Page, Size: 30})
	if err != nil {
		return nil, err
	}
	out := make([]inventorydto.StockSummary, 0, len(rows))
	for _, row := range rows {
		out = append(out, inventorydto.StockSummary{ID: row.ID, WarehouseID: row.WarehouseID, WarehouseCode: row.WarehouseCode, SKUCode: row.SKUCode, Name: row.Name, Status: row.Status, TrackQuantity: row.TrackQuantity, Quantity: row.Quantity, Reserved: row.ReservedQuantity, Available: row.AvailableQuantity})
	}
	return out, nil
}

func (s *Service) CreateSelfWarehouse(ctx context.Context, q *inventorydto.WarehouseCreate, dryRun bool) (*openapi.Mutation, error) {
	row, err := s.createWarehouse(ctx, &inventorydto.CreateWarehouseReq{ProjectID: q.ProjectID, Code: q.Code, Name: q.Name, Type: inventoryenums.WarehouseTypeSelf, Status: inventoryenums.StatusActive}, dryRun)
	if err != nil {
		return nil, err
	}
	out := &openapi.Mutation{DryRun: dryRun, WouldAffectCount: 1, Summary: fmt.Sprintf("新建自营可售仓库 %q（%s），首仓自动成为默认仓", row.Name, row.Code), DiffPreview: q}
	if !dryRun {
		out.ID = row.ID
	}
	return out, nil
}

func (s *Service) RenameWarehouse(ctx context.Context, q *inventorydto.WarehouseRename, dryRun bool) (*openapi.Mutation, error) {
	if q.ExpectedName == "" || strings.TrimSpace(q.Name) == q.ExpectedName {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	row, err := s.updateWarehouse(ctx, &inventorydto.UpdateWarehouseReq{ProjectID: q.ProjectID, ID: q.ID, Name: &q.Name}, dryRun, q.ExpectedName)
	if err != nil {
		return nil, err
	}
	return &openapi.Mutation{ID: row.ID, DryRun: dryRun, WouldAffectCount: 1, Summary: fmt.Sprintf("仓库 %s 从 %q 更名为 %q", row.Code, q.ExpectedName, row.Name), DiffPreview: q}, nil
}

func (s *Service) RequestTransfer(ctx context.Context, q *inventorydto.TransferRequest, dryRun bool) (*openapi.Mutation, error) {
	in := &inventorydto.CreateTransferReq{ProjectID: q.ProjectID, FromWarehouseID: q.FromWarehouseID, ToWarehouseID: q.ToWarehouseID, OperatorID: actor.From(ctx).ID, Lines: []inventorydto.TransferLineReq{{StockID: q.StockID, Quantity: q.Quantity}}}
	row, err := s.createTransfer(ctx, in, dryRun)
	if err != nil {
		return nil, err
	}
	out := &openapi.Mutation{DryRun: dryRun, WouldAffectCount: 1, Summary: fmt.Sprintf("提交调拨申请，库存项 %s 共 %d 件，从仓库 %s 到 %s，待审批、不扣库存", q.StockID, q.Quantity, q.FromWarehouseID, q.ToWarehouseID), DiffPreview: q}
	if !dryRun {
		out.ID = row.ID
	}
	return out, nil
}
