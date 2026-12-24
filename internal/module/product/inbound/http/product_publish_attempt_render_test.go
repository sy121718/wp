package producthttp

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

func publishRecordBodyWithButtons(t *testing.T, buttons map[string]bool) string {
	t.Helper()
	view := publishRecordListStub(func(v *productcontract.PublishRecordList) {
		v.Total = 1
		v.Records = []productdto.PublishRecordRowResp{{
			ProductID: "prod-1", ProductName: "已上线商品", ProductSlug: "live",
			HasInstance: true, Online: true,
		}}
	})
	reader := &publicationReaderStub{publishView: view}
	handle := &ProductHandle{svc: reader, reader: reader}

	engine := newProductPageEngine(t)
	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: func(_ *web.Ctx, path, method string) bool {
			return buttons["product.publish_attempts"] && method == http.MethodGet && path == "/api/product/publish-attempts"
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	engine.Group("").Scene("product").GET("/admin/products/publish-records", handle.ProductPublishRecordPage).Page(ProductPublishRecordPageTemplate)
	if err := engine.Group("/admin/products/publish-records").BindViews(); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/products/publish-records?project=p1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("页面应为 200，实际 %d：%s", rec.Code, headOf(rec.Body.String()))
	}
	return rec.Body.String()
}

func TestProductPublishRecordHistoryButtonAndTemplate(t *testing.T) {
	body := publishRecordBodyWithButtons(t, map[string]bool{"product.publish_attempts": true})

	// 发布历史改走右抽屉：目标固定为抽屉内容区，片段根必须带 data-drawer-fragment。
	for _, want := range []string{
		"/api/product/publish-attempts?project=p1&amp;productId=prod-1&amp;page=1&amp;drawer=1",
		`data-drawer-src="/api/product/publish-attempts`,
		`data-drawer-open`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("页面缺少 %q", want)
		}
	}
	for _, gone := range []string{`hx-ext="json-swap"`, `data-json-template`, `data-json-rows`, `data-json-key`, `data-json-patch`} {
		if strings.Contains(body, gone) {
			t.Fatalf("页面仍残留 JSON→DOM 解释器声明 %q", gone)
		}
	}
}

// 抽屉片段必须单根带 data-drawer-fragment，否则前端会判成「无效抽屉片段」。
func TestPublishAttemptDrawerFragmentRoot(t *testing.T) {
	body, err := os.ReadFile("../../../../templates/admin/product/components/publish_attempt_drawer.html")
	if err != nil {
		t.Fatalf("读抽屉模板失败: %v", err)
	}
	if !strings.Contains(string(body), "data-drawer-fragment") {
		t.Fatal("抽屉片段根缺少 data-drawer-fragment")
	}
	if !strings.Contains(string(body), "publish_attempt_rows.html") {
		t.Fatal("抽屉片段应复用行模板，不另写一份行结构")
	}
}

func TestPublishAttemptRowsFragmentOwnsRowShape(t *testing.T) {
	body, err := os.ReadFile("../../../../templates/admin/product/components/publish_attempt_rows.html")
	if err != nil {
		t.Fatalf("读片段模板失败: %v", err)
	}
	text := string(body)
	for _, want := range []string{
		"formatTime(a.CreatedAt)", "a.OperatorName", "a.Langs", "a.ArtifactHash", "a.DurationMs",
		`t("pPubHistTNew"`, `t("pPubHistFail"`,
		`data-read-target="this"`, `data-read-swap="outerHTML"`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("发布历史片段缺少 %q", want)
		}
	}
	if strings.Contains(text, `data-read-swap="beforeend"`) {
		t.Fatal("加载更多必须自替换；beforeend 会让旧按钮留在 DOM，重复插入同一页")
	}
}

func TestProductPublishRecordHistoryHiddenWithoutButton(t *testing.T) {
	body := publishRecordBodyWithButtons(t, map[string]bool{})
	if strings.Contains(body, "/api/product/publish-attempts") {
		t.Fatal("没有 product.publish_attempts 按钮授权时不该渲染发布历史入口")
	}
	if strings.Contains(body, `data-drawer-open`) {
		t.Fatal("没有 product.publish_attempts 授权时不该渲染抽屉入口")
	}
}
