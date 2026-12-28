//go:build uitest

package templates

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	aidto "go_wp/internal/module/ai/dto"
	inventorydto "go_wp/internal/module/inventory/dto"
	pagedto "go_wp/internal/module/page/dto"
	skilldto "go_wp/internal/module/skill/dto"
	"go_wp/pkg/pagination"
	"go_wp/pkg/test/browser"
)

// 用实际表单的浏览器归属关系读取提交值。禁用动作必须提交零值，不能丢字段。
func TestStateToggleFormDataBrowser(t *testing.T) {
	allow := func(string, ...string) bool { return true }
	provider := groupDData(map[string]any{"Provider": aidto.Provider{ID: 9, Version: 3, DisplayName: "测试", ProviderKey: "sample", Status: 1, NextStatus: 0}, "Rows": []aidto.ModelRowResp{}})
	provider["canAccess"] = func(p string, _ ...string) bool { return p == "/api/ai/provider/status" }
	row := groupDProductRow()
	product := productCatalogData(map[string]any{"ProductID": row.ID, "Product": row, "HasProduct": true, "BackURL": "/admin/products", "SelectedProject": "pr1", "Projects": groupDProjects()})
	base := groupDData(map[string]any{
		"SelectedProject": "pr1", "Projects": groupDProjects(), "FilterWarehouse": "", "FilterProductID": "", "Warehouses": []inventorydto.WarehouseRowResp{}, "StatusOptions": []inventorydto.OptionResp{}, "HasFilter": false, "Pagination": pagination.NewPage(1, 1, 20), "req_path": "/admin/inventory/skus",
		"Rows":    []inventorydto.StockSKURowResp{{ID: "s1", Status: "disabled", NextStatus: "active", SKUCode: "SKU-1"}},
		"Reasons": []inventorydto.ReasonResp{{ID: "r1", Status: "active", NextStatus: "disabled", CanEdit: true, Name: "赠品", Code: "gift", Direction: "out"}},
	})
	skills := groupDData(map[string]any{"Selected": "pr1", "Projects": []skilldto.ProjectOption{{ID: "pr1", Name: "官网"}}, "Skills": []skilldto.SkillRow{{Key: "content_auditor", Name: "审核", Enabled: true, NextEnabled: false}}, "Runs": []skilldto.SkillRunRow{}, "canAccess": allow})
	redirects := redirectProbeData(map[string]any{"resource": postResources("/admin/page-redirects/toggle?project=pr1"), "Items": []pagedto.RedirectItemResp{{SourcePath: "/old", TargetPath: "/new", Enabled: true, NextEnabled: "0", StatusCode: 301}}, "Total": 1})
	cases := []struct {
		tpl                                       string
		data                                      map[string]any
		selector, key, idField, id, target, label string
	}{
		{"inventory/inventory_reasons.html", base, `button[form="reason-status-r1"]`, "status", "id", "r1", "disabled", "停用"},
		{"inventory/inventory_stock_skus.html", base, `button[form="sk-toggle-s1"]`, "status", "id", "s1", "active", "启用"},
		{"ai/components/provider_card.html", provider, `button[form="ai-toggle-9"]`, "status", "id", "9", "0", "停用"},
		{"ai/skills.html", skills, `form[action="/admin/ai/skills/toggle"] button[type="submit"]`, "enabled", "skill", "content_auditor", "false", "停用"},
		{"page/page_redirects.html", redirects, `button[form="redirect-toggle-0"]`, "enabled", "path", "/old", "0", "停用"},
		{"product/product_edit.html", product, `button[form="variant-toggle-v1"]`, "enabled", "id", "v1", "0", "停用"},
	}
	mux := http.NewServeMux()
	mountStaticAssets(mux)
	for _, tc := range cases {
		body := assertGroupDPage(t, tc.tpl, tc.data)
		mux.HandleFunc("/"+tc.tpl, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, body)
		})
	}
	srv := httptest.NewServer(mux)
	defer srv.Close()
	s := openRound2Browser(t, srv.URL)
	for _, tc := range cases {
		t.Run(tc.tpl, func(t *testing.T) {
			if err := s.Navigate(srv.URL + "/" + tc.tpl); err != nil {
				t.Fatal(err)
			}
			fields, err := browser.Eval[[]string](s, fmt.Sprintf(`(() => {
     const buttons = document.querySelectorAll(%q);
     if(buttons.length !== 1 || !buttons[0].form) return [];
     const b = buttons[0], data = new FormData(b.form,b);
     return [data.getAll(%q).join(','),data.getAll(%q).join(','),b.title || b.textContent.trim()];
   })()`, tc.selector, tc.idField, tc.key))
			if err != nil || len(fields) != 3 || fields[0] != tc.id || fields[1] != tc.target || !strings.Contains(fields[2], tc.label) {
				t.Errorf("提交字段或操作提示错误 %v，预期 %s %s %s，%v", fields, tc.id, tc.target, tc.label, err)
			}
		})
	}
}
