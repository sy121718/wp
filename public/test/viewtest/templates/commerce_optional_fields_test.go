package templates

import (
	"maps"
	"strings"
	"testing"

	inventorydto "go_wp/internal/module/inventory/dto"
	orderdto "go_wp/internal/module/order/dto"
	productdto "go_wp/internal/module/product/dto"
	projectcontract "go_wp/internal/module/project/contract"

	"golang.org/x/net/html"
)

func TestInventoryStockTrackingStates(t *testing.T) {
	root := inventoryListDOM(t, "inventory_stock_detail", map[string]any{
		"SelectedProject": "pr1", "SelectedSKU": "sku1",
		"StockRows": []inventorydto.StockByWarehouseRowResp{
			{WarehouseID: "empty"},
			{WarehouseID: "unlimited", Present: true},
			{WarehouseID: "zero", Present: true, TrackQuantity: true},
		},
	})
	quantities := peAll(root, func(n *html.Node) bool {
		return n.Data == "input" && peAttr(n, "name") == "quantity"
	})
	if len(quantities) != 2 {
		t.Fatalf("只有已入库的两行应显示数量输入框，实际 %d 个", len(quantities))
	}
	if !peHasAttr(quantities[0], "disabled") || peAttr(quantities[0], "value") != "" {
		t.Fatal("无限库存不应提交数量")
	}
	if peHasAttr(quantities[1], "disabled") || peAttr(quantities[1], "value") != "0" {
		t.Fatal("开启跟踪时零库存必须可编辑并保留数值 0")
	}
}

func TestOrderSettlementFilter(t *testing.T) {
	settlement := &orderdto.SettlementSummary{From: "2026-01-01", To: "2026-01-31", Grain: "week", Currency: "CNY"}
	overview := &orderdto.OrderOverviewPageResp{
		SelectedProject: "p2", Projects: []projectcontract.ProjectResp{{ID: "p1"}, {ID: "p2"}}, Settlement: settlement,
		PaymentOptions: []string{"cash", "card"}, FilterPayment: "card",
		SourceOptions: []string{"direct", "email"}, FilterSource: "email",
	}
	for _, tc := range []struct {
		page  string
		data  any
		extra map[string]string
	}{
		{"overview", overview, map[string]string{"paymentMethod": "card", "utmSource": "email"}},
		{"overview", &orderdto.OrderOverviewPageResp{SelectedProject: "p2", Settlement: settlement}, map[string]string{"paymentMethod": "", "utmSource": ""}},
		{"completed", &orderdto.CompletedWorkbenchView{SelectedProject: "p2", Settlement: settlement}, nil},
	} {
		root := defectDOM(t, "admin/order/order_"+tc.page+".html", defectPageData(tc.data))
		forms := peAll(root, func(n *html.Node) bool {
			return peEl(n, "form") && peAttr(n, "action") == "/admin/orders/"+tc.page && peHasAttr(n, "data-auto-filter")
		})
		if len(forms) != 1 || peAttr(forms[0], "method") != "get" {
			t.Fatalf("%s 应有一个 GET 自动筛选表单", tc.page)
		}
		values := map[string]string{}
		for _, n := range peAll(forms[0], func(n *html.Node) bool { return peHasAttr(n, "name") }) {
			name := peAttr(n, "name")
			if peEl(n, "select") {
				options := peAll(n, func(o *html.Node) bool { return peEl(o, "option") })
				if len(options) == 0 {
					t.Fatalf("%s 缺少选项", name)
				}
				values[name] = peAttr(options[0], "value")
				for _, option := range options {
					if peHasAttr(option, "selected") {
						values[name] = peAttr(option, "value")
					}
				}
			} else if peAttr(n, "type") != "radio" || peHasAttr(n, "checked") {
				values[name] = peAttr(n, "value")
			}
		}
		want := map[string]string{"project": "p2", "from": settlement.From, "to": settlement.To, "grain": settlement.Grain, "preset": "custom"}
		maps.Copy(want, tc.extra)
		if !maps.Equal(values, want) {
			t.Errorf("%s 筛选值为 %v，期望 %v", tc.page, values, want)
		}
	}
}

func TestOrderWaterfallZeroShare(t *testing.T) {
	out, err := render(t, groupDSet(t), "admin/order/components/order_overview_waterfall.html", &orderdto.OrderOverviewPageResp{
		ProfitWaterfall: []*orderdto.OverviewRankRow{{Label: "oeWfFee", SharePct: 0}},
	}, groupDRenderScope())
	if err != nil {
		t.Fatal(err)
	}
	root, err := html.Parse(strings.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	bars := peAll(root, func(n *html.Node) bool { return peClass(n, "hbar-fill") })
	if len(bars) != 1 || peAttr(bars[0], "width") != "0.0" {
		t.Fatal("费用占比为零时应保留零宽度的进度条")
	}
}

func TestProductStockLimitZeroAndUnset(t *testing.T) {
	data := productEditPageData()
	product := data["Product"].(*productdto.ProductResp)
	item := product.Variants[0]
	item.SKULines = []productdto.VariantSKULineResp{{SKUCode: "SKU-A", Qty: 1}}
	item.StockBinding = productdto.VariantStockBindingResp{Managed: true, VariantSKULineResp: item.SKULines[0]}
	item.WarehouseAvailable = 17
	for _, limited := range []bool{false, true} {
		if limited {
			item.StockLimit = new(int)
		}
		out, err := render(t, groupDSet(t), "admin/product/product_edit", data, groupDRenderScope())
		if err != nil {
			t.Fatal(err)
		}
		root, err := html.Parse(strings.NewReader(out))
		if err != nil {
			t.Fatal(err)
		}
		rows := peAll(root, func(n *html.Node) bool {
			return peHasAttr(n, "data-variant-row") && peAttr(n, "data-variant-id") == item.ID
		})
		if len(rows) != 1 || strings.Contains(peText(rows[0]), "/ 17") != limited {
			t.Fatalf("设置上限为零时应展示仓库库存，未设置时隐藏，当前上限 %v", item.StockLimit)
		}
	}
}

func TestWarehouseThirdPartyFields(t *testing.T) {
	for _, tc := range []struct {
		name    string
		config  *inventorydto.WarehouseThirdPartyResp
		checked bool
	}{
		{"未配置", nil, false},
		{"空配置", &inventorydto.WarehouseThirdPartyResp{}, false},
		{"凭据已保存", &inventorydto.WarehouseThirdPartyResp{HasCredential: true}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := inventoryListDOM(t, "drawers/inventory_warehouse_edit", map[string]any{
				"SelectedProject": "pr1",
				"Row":             inventorydto.WarehouseRowResp{ID: "w1", Type: "third_party", ThirdParty: tc.config},
			})
			toggles := peAll(root, func(n *html.Node) bool { return peAttr(n, "data-show-if-key") == "thirdPartyConfig" })
			if len(toggles) != 1 || peHasAttr(toggles[0], "checked") != tc.checked {
				t.Fatal("第三方配置开关未反映真实配置")
			}
			fields := peAll(root, func(n *html.Node) bool { return peAttr(n, "name") == "apiCredential" })
			if len(fields) != 1 || peAttr(fields[0], "value") != "" || strings.Contains(peAttr(fields[0], "placeholder"), "****") != tc.checked {
				t.Fatal("凭据输入框应保持为空，只有已保存凭据才显示掩码提示")
			}
		})
	}
}

func TestBrandDrawerCreateAndUpdateFields(t *testing.T) {
	for _, tc := range []struct {
		mode  string
		brand *productdto.BrandResp
	}{
		{"create", nil},
		{"update", &productdto.BrandResp{ID: "brand1", Name: "品牌甲"}},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			data := map[string]any{"ProjectID": "pr1", "FormAllowed": true}
			if tc.brand != nil {
				data["Brand"] = tc.brand
			}
			root := templateDOM(t, "admin/product/drawers/product_brand_form.html", data)
			forms := peAll(root, func(n *html.Node) bool {
				return n.Data == "form" && peAttr(n, "action") == "/api/product/brand/"+tc.mode
			})
			if len(forms) != 1 {
				t.Fatalf("品牌表单提交地址未匹配 %s", tc.mode)
			}
			ids := peAll(forms[0], func(n *html.Node) bool { return peAttr(n, "name") == "id" })
			if tc.brand == nil {
				if len(ids) != 0 {
					t.Fatal("新建品牌不可提交 id")
				}
			} else if len(ids) != 1 || peAttr(ids[0], "value") != tc.brand.ID {
				t.Fatal("编辑品牌应提交当前品牌 id")
			}
		})
	}
}

func TestInventoryStockWritePermissions(t *testing.T) {
	const code = "/admin/inventory/external-sku"
	const track = "/admin/inventory/stock/tracking"
	for _, grant := range []string{"", code, track} {
		out := renderAdminEmptyProbe(t, "admin/inventory/inventory_stock_detail", map[string]any{
			"SelectedProject": "p1", "SelectedSKU": "sku", "ListQuery": "project=p1",
			"StockRows": []inventorydto.StockByWarehouseRowResp{{WarehouseID: "wh", Present: true, TrackQuantity: true, ExternalSKU: "ext-123"}},
			"canAccess": func(path string, methods ...string) bool {
				return path == grant && len(methods) == 1 && methods[0] == "POST"
			},
		})
		if !strings.Contains(out, "ext-123") {
			t.Errorf("授权 %q 时缺失外部编码", grant)
		}
		for _, path := range []string{code, track} {
			if strings.Contains(out, `action="`+path) != (grant == path) {
				t.Errorf("授权 %q 时表单 %q 可见性错误", grant, path)
			}
		}
	}
}

func TestProductCompositeStockReadOnly(t *testing.T) {
	data := productEditPageData()
	item := data["Product"].(*productdto.ProductResp).Variants[0]
	item.StockBinding = productdto.VariantStockBindingResp{Managed: true, Composite: true}
	item.SKULines = []productdto.VariantSKULineResp{{SKUCode: "STOCK-A", Qty: 2}, {SKUCode: "STOCK-B", Qty: 3}}
	data["Variant"] = item
	data["ProjectID"] = "pr1"
	data["ProductID"] = item.ProductID
	for _, name := range []string{"bind", "edit"} {
		out, err := render(t, groupDSet(t), "admin/product/drawers/variant_"+name, data, groupDRenderScope())
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(out, "STOCK-A × 2") != 1 || strings.Count(out, "STOCK-B × 3") != 1 || strings.Contains(out, `name="skuQty"`) || strings.Contains(out, `name="warehouseSku"`) {
			t.Fatalf("%s 抽屉应展示完整组合，并隐藏单项编辑控件", name)
		}
	}
}
