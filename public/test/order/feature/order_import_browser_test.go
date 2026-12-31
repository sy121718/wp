package feature

import (
	"bytes"
	"context"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"

	"go_wp/internal/middleware/builtin"
	aiservice "go_wp/internal/module/ai/service"
	fxservice "go_wp/internal/module/fx/service"
	mediahttp "go_wp/internal/module/media/http"
	mediarender "go_wp/internal/module/media/render"
	mediaservice "go_wp/internal/module/media/service"
	orderhttp "go_wp/internal/module/order/http"
	orderservice "go_wp/internal/module/order/service"
	"go_wp/internal/templates"
	"go_wp/pkg/casbin"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/storage/upload"
	pageview "go_wp/pkg/view"
	viewjet "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

// TestOrderImportBrowserPreservesEditsAndCommitsOnce 从真实媒体选表，经过导入预览、失败留值和修正重试后回读PG。
func TestOrderImportBrowserPreservesEditsAndCommitsOnce(t *testing.T) {
	if os.Getenv("GOWP_ORDER_BROWSER") != "1" {
		t.Skip("设置 GOWP_ORDER_BROWSER=1 运行隔离PG、临时媒体目录和Chromium订单导入验收")
	}
	t.Setenv("GOWP_REQUIRE_PG", "1")
	f := newOrderFixture(t)
	_, variant := f.addProduct(t, "IMPORT-FIRST", 12.5, 20)
	_, second := f.addProduct(t, "IMPORT-SECOND", 19, 20)
	if err := upload.Init(upload.Config{BaseURL: "https://media.example.test", DefaultProvider: "local", LocalDir: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := upload.Close(); err != nil {
			t.Errorf("关闭隔离上传目录: %v", err)
		}
	})
	media := mediaservice.NewService(f.db, mediarender.Renderer{})
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile("file", "order-browser-import.csv")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = fmt.Fprint(part, "收件人,邮箱,电话,国家,地址,SKU,商品名,数量,单价\n浏览器导入,import-browser@example.invalid,13800001111,CN,隔离测试地址,SKU-IMPORT-FIRST,IMPORT-FIRST,2,\n"); err != nil {
		t.Fatal(err)
	}
	if err = writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/fixture-upload", &buf)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if err = req.ParseMultipartForm(1 << 20); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := req.MultipartForm.RemoveAll(); err != nil {
			t.Errorf("清理上传夹具: %v", err)
		}
	})
	attachment, err := media.Upload(t.Context(), req.MultipartForm.File["file"][0], nil)
	if err != nil {
		t.Fatal(err)
	}
	f.orders = orderservice.NewService(orderservice.ServiceDeps{DB: f.db, Features: f.projects, Product: f.products, Inventory: f.inventory, Guest: f.users, Projects: f.projects, Media: media, FX: fxservice.NewService(fxservice.Deps{DB: f.db, Projects: f.projects})})
	server := orderImportBrowserServer(t, f, media)
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "testdata/order_import_browser.py", server.URL, f.projectID, variant, second, strconv.FormatUint(attachment.ID, 10))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("订单导入浏览器失败: %v\n%s", err, out)
	} else {
		t.Logf("%s", out)
	}
	var rows []struct {
		ID              uint64
		CustomerEmail   string
		Subtotal, Total int64
	}
	if err := f.db.Table("orders").Select("id,customer_email,subtotal,total").Where("project_id=?", f.projectID).Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].CustomerEmail != "import-browser@example.invalid" || rows[0].Subtotal != 2602 || rows[0].Total != 2602 {
		t.Fatalf("导入应只建一单并精确保留2件13.01元: %+v", rows)
	}
	var item struct {
		VariantID            string
		Quantity             int
		UnitPrice, LineTotal int64
	}
	if err := f.db.Table("order_items").Select("variant_id,quantity,unit_price,line_total").Where("order_id=?", rows[0].ID).Take(&item).Error; err != nil {
		t.Fatal(err)
	}
	if item.VariantID != second || item.Quantity != 2 || item.UnitPrice != 1301 || item.LineTotal != 2602 {
		t.Fatalf("JSON组装器与持久化明细不一致: %+v", item)
	}
}

func orderImportBrowserServer(t *testing.T, f *orderFixture, media *mediaservice.Service) *httptest.Server {
	t.Helper()
	if err := casbin.InitCasbin(f.db); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := casbin.Close(); err != nil {
			t.Errorf("关闭测试权限: %v", err)
		}
	})
	e := web.New(nil)
	e.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	pageview.InstallOnRouter(e)
	e.Use(func(c *web.Ctx) {
		id := int64(1)
		if c.GetHeader("X-Fixture-Deny") == "1" {
			id = 999999
		}
		c.Set("user_id", id)
		c.Set("username", "order-import-browser")
		viewjet.AttachScope(c)
		c.Next()
	}, builtin.CSRFMiddlewareWith(workbenchBrowserCSRF{}))
	claim := mw.AdminIdempotencyMiddleware(aiservice.NewOpenAPIIdempotencyStore(f.db))
	api := e.Group("/api", mw.CasbinMiddleware()).WithMeta(mw.RouteAuthzMetaKey, mw.AuthzTarget{}).WithBeforeHandler(claim)
	p := &platform.Platform{DB: f.db, Router: e, API: api, AdminPages: e.Group("/admin").Page().WithBeforeHandler(claim)}
	(&orderhttp.OrderModule{Service: f.orders, Deps: orderhttp.OrderDeps{Platform: p, Projects: f.projects, Products: f.products, Inventory: f.inventory}}).Setup()
	// 媒体选择器读取真实媒体服务；测试身份由上述夹具提供，Casbin守卫仍独立执行。
	mh := mediahttp.NewHandle(media)
	mg := api.Scene("media").Group("/media").JSON()
	mg.GET("/list", mh.List)
	mg.GET("/category/tree", mh.CategoryTree)
	pageview.SetAdminPort(pageview.AdminPort{CSRFToken: workbenchBrowserCSRF{}.Get, CanAccess: func(c *web.Ctx, path, method string) bool {
		if route, ok := e.LookupRoute(method, path); ok {
			if target, yes := route.Meta(mw.RouteAuthzMetaKey).(mw.AuthzTarget); yes && target.Obj != "" {
				path, method = target.Obj, target.Act
			}
		}
		yes, err := mw.EnforceForUser(mw.GetUserID(c), path, method)
		return err == nil && yes
	}, Resource: func(_ *web.Ctx, path, method string) *pageview.Resource {
		if path == "/admin/orders/import/new" {
			return &pageview.Resource{Title: "Excel 批量导入订单", Icon: "upload"}
		}
		return nil
	}})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	if err := e.Group("/admin").BindViews(); err != nil {
		t.Fatal(err)
	}
	assets, err := templates.EmbeddedStaticFS()
	if err != nil {
		t.Fatal(err)
	}
	e.StaticFS("/static", assets)
	server := httptest.NewServer(e)
	t.Cleanup(server.Close)
	return server
}
