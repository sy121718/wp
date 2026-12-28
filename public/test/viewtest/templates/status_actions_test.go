package templates

import (
	"strings"
	"testing"

	inventorydto "go_wp/internal/module/inventory/dto"
	maildto "go_wp/internal/module/mail/dto"
	productdto "go_wp/internal/module/product/dto"
	"go_wp/pkg/pagination"
	"go_wp/pkg/view"
)

func statusActionPages(t *testing.T, write bool) map[string]string {
	t.Helper()
	access := func(path string, _ ...string) bool {
		return write && (path == "/api/product/update" || path == "/admin/mail/automation/status")
	}
	var products []*productdto.ProductResp
	for _, st := range []string{"draft", "published", "archived", "unexpected"} {
		row := groupDProductRow()
		row.ID, row.Status = st, st
		products = append(products, row)
	}
	productPage := assertGroupDPage(t, "products", productCatalogData(map[string]any{"Products": products, "canAccess": access}), "</html>")
	mailPage := assertGroupDPage(t, "mail/mail_automation.html", groupDData(map[string]any{
		"canAccess": access, "Items": []maildto.AutomationItem{{ID: 1, Status: "draft", NextStatus: "active"}, {ID: 2, Status: "paused", NextStatus: "active"}, {ID: 3, Status: "active", NextStatus: "paused"}, {ID: 4, Status: "unexpected"}},
		"Pagination": pagination.NewPage(4, 1, 20), "req_path": "/admin/mail/automation",
	}), "</html>")
	return map[string]string{"/admin/products": productPage, "/admin/mail/automation": mailPage}
}

func TestStatusActionsRespectPermissions(t *testing.T) {
	for _, write := range []bool{false, true} {
		pages := statusActionPages(t, write)
		for path, out := range pages {
			assertUniqueFormIDs(t, out)
			for _, forbidden := range []string{"product-st-unexpected", "automation-status-4", "/admin/mail/automations/bulk-delete"} {
				if strings.Contains(out, forbidden) {
					t.Errorf("%s 存在无权或无效动作 %s", path, forbidden)
				}
			}
			targets := map[string]string{"product-st-draft": "published", "product-st-published": "archived", "product-st-archived": "published"}
			if path == "/admin/mail/automation" {
				targets = map[string]string{"automation-status-1": "active", "automation-status-2": "active", "automation-status-3": "paused"}
			}
			if path == "/admin/products" {
				if strings.Contains(out, `id="products-bulk-status"`) != write {
					t.Fatal("批量状态表单权限不一致")
				}
				for _, value := range []string{"published", "archived"} {
					if strings.Contains(out, `form="products-bulk-status" name="status" value="`+value+`"`) != write {
						t.Errorf("缺少或越权输出批量目标 %s", value)
					}
				}
			}
			for id, target := range targets {
				if !write {
					if strings.Contains(out, `="`+id+`"`) {
						t.Errorf("只读页出现 %s", id)
					}
					continue
				}
				_, body := findFormByID(t, out, id)
				if !strings.Contains(body, `name="status" value="`+target+`"`) || strings.Count(out, `form="`+id+`"`) != 1 {
					t.Errorf("%s 的按钮或目标错误 %s", id, body)
				}
			}
		}
	}
}

func TestInventoryDispatchActions(t *testing.T) {
	for _, tc := range []struct {
		page, action, detail string
		inbound              bool
	}{
		{"inventory_outbound", "/outbound/ship-form", "/outbound/detail", false},
		{"inventory_return_inbound", "/return-inbound/receive-form", "/return-inbound/detail", true},
	} {
		for _, write := range []bool{false, true} {
			status := "shipped"
			if tc.inbound {
				status = "received"
			}
			out := assertGroupDPage(t, "inventory/"+tc.page+".html", groupDData(map[string]any{
				"canAccess": func(path string, m ...string) bool { return write || !strings.HasPrefix(path, "/api/") },
				"resource": func(u, method string) *view.Resource {
					if !write && strings.HasPrefix(u, "/admin/inventory"+tc.action+"?") {
						return nil
					}
					return &view.Resource{URL: u, Title: u}
				},
				"SelectedProject": "p1", "Status": "", "Keyword": "", "WarehouseID": "", "Warehouses": []inventorydto.OutboundOptionResp{}, "StatusOptions": []inventorydto.OutboundOptionResp{},
				"Pagination": pagination.NewPage(2, 1, 20), "req_path": "/admin/inventory",
				"List": []inventorydto.OutboundOrderResp{{ID: "new", Status: "pending", CanShip: !tc.inbound, CanReceive: tc.inbound}, {ID: "done", Status: status}},
			}), "</html>")
			if (strings.Count(out, tc.action) == 1) != write || strings.Count(out, tc.detail) != 1 || strings.Contains(out, tc.action+"?id=done") {
				t.Errorf("%s 入口错误，写权限 %v", tc.page, write)
			}
		}
	}
}

func TestInventoryStaleDrawersAreReadOnly(t *testing.T) {
	for _, tc := range []struct {
		file string
		data map[string]any
	}{
		{"outbound_ship", map[string]any{"Outbound": inventorydto.OutboundOrderResp{Status: "shipped"}}},
		{"return_inbound_receive", map[string]any{"Inbound": inventorydto.OutboundOrderResp{Status: "received"}}},
		{"transfer_action", map[string]any{"Action": "approve", "Transfer": inventorydto.TransferRowResp{Status: "pending", Actions: inventorydto.TransferActions{CanShip: true}}}},
	} {
		out := assertGroupDPage(t, "inventory/drawers/inventory_"+tc.file+".html", groupDData(tc.data), "data-drawer-readonly")
		if strings.Contains(out, "<form") || !strings.Contains(out, "状态不允许") {
			t.Errorf("%s 失效操作仍可提交或缺少状态提示：%s", tc.file, out)
		}
	}
}

func TestInventoryTransferCancelWithoutApprove(t *testing.T) {
	out := assertGroupDPage(t, "inventory/inventory_transfers.html", groupDData(map[string]any{
		"SelectedProject": "p1", "Keyword": "", "StatusOptions": []inventorydto.OptionResp{}, "Projects": []inventorydto.ProjectOptionResp{}, "Pagination": pagination.NewPage(2, 1, 20), "req_path": "/admin/inventory/transfers",
		"canAccess": func(path string, m ...string) bool { return path == "/api/inventory/transfer/cancel" },
		"Rows":      []inventorydto.TransferRowResp{{ID: "open", Status: "pending", Actions: inventorydto.TransferActions{CanCancel: true, CanShip: true}}, {ID: "done", Status: "completed"}},
	}), `action="/admin/inventory/transfers/bulk-cancel"`, `name="ids" value="open"`)
	if strings.Contains(out, "bulk-approve") || strings.Contains(out, `name="ids" value="done"`) {
		t.Fatal("仅取消权限不应出现审批表单或已完成单据勾选入口")
	}
}
