package inventoryservice

import (
	inventorydto "go_wp/internal/module/inventory/dto"
	"testing"
)

func TestStockFiltersMatchQueries(t *testing.T) {
	f, active := MovementFilter("p", &inventorydto.MovementPageReq{WarehouseIDs: []string{" 1 ", "2", "1"}, ReasonCodes: []string{" x ", "x", ""}, SKUCode: " "})
	if !active || f.ProjectID != "p" || f.WarehouseID != "" || len(f.WarehouseIDs) != 2 || f.ReasonCode != "x" || len(f.ReasonCodes) != 1 || f.SKUCode != "" {
		t.Fatalf("流水筛选错误 %+v", f)
	}
	stock, active := StockFilter("p", &inventorydto.StockSKUPageReq{Keyword: " ", WarehouseIDs: []string{""}, Page: 42})
	if active || stock.Keyword != "" || stock.Page != 42 {
		t.Fatalf("工程和页码不应激活筛选 %+v", stock)
	}
	transfer, active := TransferFilter("", inventorydto.ListTransferReq{Statuses: []string{" requested ", "requested"}})
	if !active || transfer.Status != "requested" || len(transfer.Statuses) != 1 {
		t.Fatalf("空工程也应保留筛选 %+v", transfer)
	}
}
