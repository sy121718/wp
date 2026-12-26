package feature

import (
	"net/http"
	"strings"
	"testing"
)

func breakProjectsTable(t *testing.T, f *purchaseFixture) {
	t.Helper()
	if err := f.db.Exec("ALTER TABLE projects RENAME TO projects_gone_for_load_test").Error; err != nil {
		t.Fatalf("制造装载失败（改表名）失败: %v", err)
	}
}

func assertLoadFailedPage(t *testing.T, where, body string) {
	t.Helper()
	if !strings.Contains(body, "</html>") {
		t.Fatalf("%s 的公共错误页没有渲染完整页（缺 </html>）：模板中途中断了", where)
	}
	if !strings.Contains(body, "系统内部错误") {
		t.Fatalf("%s 的公共错误页缺归口文案：页面上没有任何提示", where)
	}
	if strings.Contains(body, "uiInternalErr") {
		t.Fatalf("%s 直出了裸归口 key `MsgInternalError`（应当显示译文）", where)
	}

	if !strings.Contains(body, "data-ui-error") || strings.Contains(body, "<table") || strings.Contains(body, "projects_gone_for_load_test") {
		t.Fatalf("%s 错误页必须保留受控提示，不能渲染空列表或泄露表名", where)
	}
	assertNoInternalTokens(t, where, body)
}

func TestInventorySourcesPageLoadFailureReturns500(t *testing.T) {
	engine, f := newSourcePageEngine(t)
	if engine == nil {
		return
	}
	breakProjectsTable(t, f)

	rec := httptestGet(engine, "/admin/inventory/sources")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("装载失败应返回公共错误页（500），实际 %d：%s", rec.Code, rec.Body.String())
	}
	assertLoadFailedPage(t, "货源管理页", rec.Body.String())
}

func TestInventoryPurchasesPageLoadFailureReturns500(t *testing.T) {
	engine, f := newPurchasePageEngine(t)
	if engine == nil {
		return
	}
	breakProjectsTable(t, f)

	rec := httptestGet(engine, "/admin/inventory/purchases")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("装载失败应返回公共错误页（500），实际 %d：%s", rec.Code, rec.Body.String())
	}
	assertLoadFailedPage(t, "采购入库页", rec.Body.String())
}

func TestPurchaseOptionsLoadFailureStopsWriteForms(t *testing.T) {
	for _, tc := range []struct{ table, breakSQL string }{
		{"货源", "ALTER TABLE inventory_sources RENAME TO inventory_sources_gone"},
		{"仓库 SKU", "ALTER TABLE inventory_stocks RENAME TO inventory_stocks_gone"},
	} {
		t.Run(tc.table, func(t *testing.T) {
			engine, f := newPurchasePageEngine(t)
			if engine == nil {
				return
			}
			seedPurchasePage(t, f)
			if err := f.db.Exec(tc.breakSQL).Error; err != nil {
				t.Fatal(err)
			}
			for _, action := range []string{"new", "production"} {
				rec := httptestGet(engine, "/admin/inventory/purchases/"+action+"?project="+f.projectID)
				if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), `name="lineSku"`) {
					t.Fatalf("%s 读取选项失败不能继续提供写入表单: %d", action, rec.Code)
				}
				assertLoadFailedPage(t, action, rec.Body.String())
			}
		})
	}
}
