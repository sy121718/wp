package inventoryservice

import (
	"strings"

	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	"go_wp/pkg/utils"
)

func singleSelection(vals []string) string {
	if len(vals) == 1 {
		return vals[0]
	}
	return ""
}

func MovementFilter(projectID string, q *inventorydto.MovementPageReq) (*inventorydto.ListMovementReq, bool) {
	f := &inventorydto.ListMovementReq{
		ProjectID: projectID, WarehouseIDs: utils.MergeTrimmed(q.WarehouseID, q.WarehouseIDs),
		SKUCode: strings.TrimSpace(q.SKUCode), Direction: strings.TrimSpace(q.Direction),
		ReasonCodes: utils.MergeTrimmed(q.ReasonCode, q.ReasonCodes), TimeFrom: strings.TrimSpace(q.TimeFrom),
		TimeTo: strings.TrimSpace(q.TimeTo), Page: q.Page, Size: q.Limit,
	}
	f.WarehouseID = singleSelection(f.WarehouseIDs)
	f.ReasonCode = singleSelection(f.ReasonCodes)
	return f, f.TimeFrom != "" || f.TimeTo != "" || f.SKUCode != "" || len(f.WarehouseIDs) > 0 || f.Direction != "" || len(f.ReasonCodes) > 0
}

func StockFilter(projectID string, q *inventorydto.StockSKUPageReq) (*inventorydto.ListWarehouseSKUReq, bool) {
	f := &inventorydto.ListWarehouseSKUReq{ProjectID: projectID, WarehouseIDs: utils.MergeTrimmed(q.WarehouseID, q.WarehouseIDs), Keyword: strings.TrimSpace(q.Keyword),
		Status: strings.TrimSpace(q.Status), ProductID: strings.TrimSpace(q.ProductID), Page: q.Page, Size: q.Limit}
	f.WarehouseID = singleSelection(f.WarehouseIDs)
	return f, len(f.WarehouseIDs) > 0 || f.Keyword != "" || f.Status != "" || f.ProductID != ""
}

func TransferFilter(projectID string, q inventorydto.ListTransferReq) (*inventorydto.ListTransferReq, bool) {
	q.ProjectID = projectID
	q.Keyword = strings.TrimSpace(q.Keyword)
	q.Statuses = utils.MergeTrimmed(q.Status, q.Statuses)
	q.Status = singleSelection(q.Statuses)
	return &q, len(q.Statuses) > 0 || q.Keyword != ""
}

func StockStatusOptions() []inventorydto.OptionResp {
	return []inventorydto.OptionResp{{Value: inventoryenums.StatusActive}, {Value: inventoryenums.StatusDisabled}}
}

func TransferStatusOptions() []inventorydto.OptionResp {
	return []inventorydto.OptionResp{
		{Value: ""}, {Value: TransferStatusRequested}, {Value: TransferStatusPending}, {Value: TransferStatusInTransit}, {Value: TransferStatusCompleted}, {Value: TransferStatusReturned}, {Value: TransferStatusRejected}, {Value: TransferStatusCancelled},
	}
}
