package templates

import (
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func inventoryListDOM(t *testing.T, name string, data map[string]any) *html.Node {
	t.Helper()
	return templateDOM(t, "admin/inventory/"+name, data)
}

func purchaseListDOM(t *testing.T, name string, data map[string]any) *html.Node {
	t.Helper()
	return templateDOM(t, "admin/purchase/"+name, data)
}

func templateDOM(t *testing.T, template string, data map[string]any) *html.Node {
	t.Helper()
	out, err := render(t, groupDSet(t), template, groupDData(data))
	if err != nil {
		t.Fatalf("渲染 %s: %v", template, err)
	}
	root, err := html.Parse(strings.NewReader(out))
	if err != nil {
		t.Fatalf("解析 %s: %v", template, err)
	}
	return root
}

func TestInventoryListTitleOmitsZeroCount(t *testing.T) {
	for _, tc := range []struct {
		name, template, listKey string
	}{
		{"仓库", "inventory_warehouses", "Warehouses"},
		{"原因", "inventory_reasons", "Reasons"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := map[string]any{
				"Err": "", "Ok": "", "SelectedProject": "pr1", "Projects": groupDProjects(),
				"Directions": []map[string]any{},
			}
			for _, count := range []int{0, 1} {
				rows := []map[string]any{}
				if count == 1 {
					rows = append(rows, map[string]any{
						"ID": "id1", "Name": "样例", "Code": "sample", "Status": "active",
						"StatusLabel": "启用", "DirectionLabel": "入库", "Sort": 0,
					})
				}
				data[tc.listKey] = rows
				root := inventoryListDOM(t, tc.template, data)
				titles := peAll(root, func(n *html.Node) bool { return peClass(n, "card-title") })
				if len(titles) != 0 {
					t.Fatalf("%d 行时单列表卡头不应重复渲染 .card-title，实际 %d 个", count, len(titles))
				}
			}
		})
	}
}

func TestInventoryMovementTitleOmitsZeroCount(t *testing.T) {
	data := map[string]any{
		"Err": "", "Ok": "", "SelectedProject": "pr1", "SelectedVariant": "", "SelectedSKU": "",
		"Projects": groupDProjects(), "Warehouses": []map[string]any{},
		"Reasons": []map[string]any{}, "Directions": []map[string]any{},
		"VariantOptions": []map[string]any{}, "StockRows": []map[string]any{},
		"Movements": []map[string]any{},
	}
	root := inventoryListDOM(t, "inventory_movements", data)
	titles := peAll(root, func(n *html.Node) bool { return peClass(n, "card-title") })
	if len(titles) != 0 {
		t.Fatalf("单列表页库存流水不应重复渲染 .card-title，实际 %d 个", len(titles))
	}
}

func TestPurchaseListColumnsAlign(t *testing.T) {
	for _, tc := range []struct {
		name            string
		sources, orders []map[string]any
	}{
		{"无货源", nil, nil},
		{"有货源无采购单", []map[string]any{{"ID": "s1", "Code": "S1", "Name": "货源甲", "Type": "external"}}, nil},
		{"有采购单", []map[string]any{{"ID": "s1", "Code": "S1", "Name": "货源甲", "Type": "external"}}, []map[string]any{{
			"ID": "o1", "Code": "PO-1", "SourceName": "货源甲", "SourceType": "external",
			"WarehouseName": "仓库甲", "Status": "partial",
			"ReceivedQuantity": 1, "TotalQuantity": 2, "OrderedAt": "2026-01-01", "Lines": []map[string]any{},
			"OutstandingQuantity": 1, "ProgressPercent": 50, "OutstandingTone": "warn",
			"ProgressLabel": "50%",
		}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := purchaseListDOM(t, "purchases", map[string]any{
				"Err": "", "Ok": "", "SelectedProject": "pr1", "Projects": groupDProjects(),
				"FilterStatus": "", "FilterSource": "", "FilterKeyword": "", "ReceiptRequestID": "r1",
				"Sources": tc.sources, "Orders": tc.orders, "StatusOptions": []map[string]any{},
				"Warehouses": []map[string]any{}, "DraftLines": []map[string]any{},
				"InternalSources": []map[string]any{}, "VariantOptions": []map[string]any{},
				"canAccess": func(string, ...string) bool { return true },
			})
			tables := peAll(root, func(n *html.Node) bool { return peEl(n, "table") && peClass(n, "purchase-page-table") })
			if len(tables) != 1 {
				t.Fatalf("采购表数量 = %d", len(tables))
			}
			headers := peAll(tables[0], func(n *html.Node) bool { return peEl(n, "th") })
			if len(headers) != 9 || strings.TrimSpace(peText(headers[2])) != "货源" || strings.TrimSpace(peText(headers[3])) != "类型" {
				t.Fatalf("表头列结构不正确：共 %d 列", len(headers))
			}
			body := peAll(tables[0], func(n *html.Node) bool { return peEl(n, "tbody") })
			rows := peAll(body[0], func(n *html.Node) bool { return peEl(n, "tr") })
			if len(rows) != 1 {
				t.Fatalf("tbody 行数 = %d", len(rows))
			}
			cells := peAll(rows[0], func(n *html.Node) bool { return peEl(n, "td") })
			if len(tc.orders) == 0 {
				if len(cells) != 1 || peAttr(cells[0], "colspan") != "9" {
					t.Fatalf("空态应跨 9 列，实际 %d 个单元格，colspan=%q", len(cells), peAttr(cells[0], "colspan"))
				}
				return
			}
			if len(cells) != len(headers) || strings.TrimSpace(peText(cells[2])) != "货源甲" || strings.TrimSpace(peText(cells[3])) != "外部供应商" {
				t.Fatalf("采购行应有 9 列且货源、类型分列，实际 %d 列", len(cells))
			}
			if peAttr(cells[3], "data-label") != strings.TrimSpace(peText(headers[3])) {
				t.Errorf("类型单元格的移动端标签与表头不一致")
			}
		})
	}
}
