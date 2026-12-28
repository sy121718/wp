package feature

import (
	"bytes"
	"fmt"
	projectcontract "go_wp/internal/module/project/contract"
	projectservice "go_wp/internal/module/project/service"
	"gorm.io/gorm"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"go_wp/internal/middleware/builtin"
	orderdto "go_wp/internal/module/order/dto"
	"go_wp/internal/templates"
	"go_wp/pkg/casbin"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

const trackHeader = "order_no,tracking_no,status,occurred_at,location,detail\r\n"

func trackingUpload(t *testing.T, pid, data string) *http.Request {
	t.Helper()
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	if err := w.WriteField("projectId", pid); err != nil {
		t.Fatal(err)
	}
	part, err := w.CreateFormFile("file", "events.csv")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = part.Write([]byte(data)); err != nil {
		t.Fatal(err)
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/admin/orders/tracking/preview", &b)
	req.Header.Set("Content-Type", w.FormDataContentType())
	return req
}

func trackingFixture(t *testing.T) (*orderFixture, *orderdto.CreateOrderResp, string) {
	t.Helper()
	f := newOrderFixture(t)
	_, v := f.addProduct(t, "轨迹测试", 30, 10)
	created, err := f.orders.CreateOrder(t.Context(), f.createBaseReq(v, 3))
	if err != nil {
		t.Fatal(err)
	}
	f.payOrder(t, created.ID)
	item := f.orderItemIDs(t, created.ID)[0]
	_, err = f.orders.ShipOrder(t.Context(), &orderdto.ShipOrderReq{ProjectID: f.projectID, OrderID: created.ID, CarrierName: "顺丰", TrackingNo: "SF001", RequestID: "tracking-one", Lines: []orderdto.ShipLineReq{{OrderItemID: item, Quantity: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.orders.DispatchPackages(t.Context(), &orderdto.DispatchPackagesReq{ProjectID: f.projectID, OrderID: created.ID, Packages: []orderdto.PackagePlanReq{{PackageNo: 1, Lines: []orderdto.PackagePlanLine{{OrderItemID: item, Quantity: 1}}}}})
	if err != nil {
		t.Fatal(err)
	}
	shipPackage(t, f, created)
	var no string
	if err := f.db.Table("order_package_plans").Select("tracking_no").Where("order_id = ? AND status = 'packed'", created.ID).Scan(&no).Error; err != nil || no == "" {
		t.Fatalf("包裹未发出 %s %v", no, err)
	}
	return f, created, trackHeader + created.OrderNo + ",SF001,delivered,2026-01-01T12:30:00+08:00,上海,前台签收\r\n" + created.OrderNo + "," + no + ",exception,2026-01-01T04:15:00Z,南京,\"延误,待跟进\"\r\n"
}

func TestTrackingBatchReplay(t *testing.T) {
	f, order, data := trackingFixture(t)
	ctx := t.Context()
	movements := f.movementCount(t)
	preview := func(data string) *orderdto.TrackingBatch {
		t.Helper()
		req := trackingUpload(t, f.projectID, data)
		if err := req.ParseMultipartForm(1 << 20); err != nil {
			t.Fatal(err)
		}
		resp, err := f.orders.PreviewTracking(ctx, &orderdto.TrackingUploadReq{ProjectID: f.projectID, File: req.MultipartForm.File["file"][0]})
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	bad := preview(data + order.OrderNo + ",WRONG,delivered,2026-01-01T04:20:00Z,,\nBAD\n")
	if bad.CanApply || bad.Invalid != 2 || bad.Revision != "" || bad.Rows[2].Issue != "unmatched" || bad.Rows[3].Line != 5 {
		t.Fatalf("行错误丢失 %+v", bad)
	}
	ok := preview("\ufeff" + data)
	if !ok.CanApply || ok.New != 2 || ok.Invalid != 0 || ok.Revision == "" {
		t.Fatalf("预览失败 %+v", ok)
	}
	apply := orderdto.TrackingApplyReq{ProjectID: f.projectID, CSV: data, Revision: ok.Revision}
	wrong := apply
	wrong.CSV = bad.CSV
	if _, err := f.orders.ApplyTracking(ctx, &wrong, 1); err == nil {
		t.Fatal("修改预览后整批仍可写入")
	}
	wrong = apply
	wrong.ProjectID = uuid.NewString()
	if _, err := f.orders.ApplyTracking(ctx, &wrong, 1); err == nil {
		t.Fatal("跨工程写入")
	}
	if got := preview(data); got.New != 2 {
		t.Fatal("拒绝前已写入")
	}
	var wg sync.WaitGroup
	counts := make(chan int, 5)
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			result, err := f.orders.ApplyTracking(ctx, &apply, 1)
			if err != nil {
				t.Error(err)
				return
			}
			counts <- result.New
		}()
	}
	wg.Wait()
	close(counts)
	n := 0
	for v := range counts {
		n += v
	}
	if n != 2 {
		t.Fatalf("并发共写入 %d", n)
	}
	if got := preview(data); got.Existing != 2 || got.New != 0 {
		t.Fatalf("重放失败 %+v", got)
	}
	conflict := preview(strings.Replace(data, "delivered", "returned", 1))
	if conflict.Invalid != 1 || conflict.Rows[0].Issue != "conflict" {
		t.Fatalf("同一时点覆盖 %+v", conflict)
	}
	b, err := f.orders.OrderDetailBlocks(ctx, f.projectID, order.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Tracking) != 2 || b.Tracking[0].Status != "delivered" || b.Tracking[1].Status != "exception" || b.Tracking[1].Detail != "延误,待跟进" || !b.CanContinue || movements != f.movementCount(t) {
		t.Fatalf("历史或部分发货状态错误 %+v", b)
	}
	// 保持工程开关不变。本站关闭后不读取轨迹表，包裹仍可正常查看和继续发货。
	site, err := projectservice.NewSiteService(f.db, nil).GetDefaultSite(ctx, f.projectID)
	if err != nil {
		t.Fatal(err)
	}
	if err = f.db.Table("orders").Where("id=?", order.ID).Update("source_site_id", site.ID).Error; err != nil {
		t.Fatal(err)
	}
	var queries atomic.Int32
	if err = f.db.Callback().Query().Before("gorm:query").Register("test:tracking_queries", func(tx *gorm.DB) {
		if tx.Statement.Table == "order_tracking_events" {
			queries.Add(1)
		}
	}); err != nil {
		t.Fatal(err)
	}
	setSite := func(mask projectcontract.FeatureSet) {
		t.Helper()
		if err := f.db.Table("sites").Where("project_id=? AND id=?", f.projectID, site.ID).Update("feature_mask", int64(mask)).Error; err != nil {
			t.Fatal(err)
		}
		if err := f.projects.ReloadFeatures(ctx); err != nil {
			t.Fatal(err)
		}
	}
	enabled := f.projects.Features(f.projectID, site.ID)
	setSite(enabled &^ projectcontract.FeatureTracking)
	off, err := f.orders.OrderDetailBlocks(ctx, f.projectID, order.ID, false)
	if err != nil || len(off.Tracking) != 0 || queries.Load() != 0 || !off.CanContinue || len(off.Packages) != len(b.Packages) {
		t.Fatalf("关闭物流导入后订单详情异常，查询次数 %d，错误 %v", queries.Load(), err)
	}
	setSite(enabled)
	on, err := f.orders.OrderDetailBlocks(ctx, f.projectID, order.ID, false)
	if err != nil || len(on.Tracking) != 2 || queries.Load() != 1 {
		t.Fatalf("重开后未读回既有轨迹，查询次数 %d，错误 %v", queries.Load(), err)
	}
	user := int64(12345)
	e := workbenchEngine(t, f, &user)
	for _, rule := range [][]string{{"12345", "/api/order/shipment/create", "POST", "order:ship"}, {"12346", "/admin/orders", "GET", "order:list"}} {
		if _, err := casbin.GetEnforcer().AddPolicy(rule); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []int64{12345, 12346, 1} {
		user = id
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, trackingUpload(t, f.projectID, data))
		if id != 1 && rec.Code != 403 || id == 1 && (rec.Code != 200 || !strings.Contains(rec.Body.String(), "SF001")) {
			t.Fatalf("角色%d 预览 %d %.500s", id, rec.Code, rec.Body.String())
		}
	}
}

func TestTrackingImportBrowser(t *testing.T) {
	if os.Getenv("GOWP_ORDER_BROWSER") != "1" {
		t.Skip("设置 GOWP_ORDER_BROWSER=1 验收物流轨迹导入")
	}
	f, order, data := trackingFixture(t)
	user := int64(1)
	engine := workbenchEngine(t, f, &user, builtin.CSRFMiddlewareWith(workbenchBrowserCSRF{}))
	// 独立模块引擎也从实际注册路由读取所有复合守卫，不能直接拿页面地址查底层授权表。
	pageview.SetAdminPort(pageview.AdminPort{CSRFToken: workbenchBrowserCSRF{}.Get, CanAccess: func(c *web.Ctx, path, method string) bool {
		allowed := func(obj, act string) bool {
			ok, err := mw.EnforceForUser(mw.GetUserID(c), obj, act)
			return err == nil && ok
		}
		if route, ok := engine.LookupRoute(method, path); ok {
			if extra, ok := route.Meta(mw.AdditionalAuthzKey).(*[]mw.AuthzTarget); ok {
				for _, v := range *extra {
					if !allowed(v.Obj, v.Act) {
						return false
					}
				}
			}
			if target, ok := route.Meta(mw.RouteAuthzMetaKey).(mw.AuthzTarget); ok && target.Obj != "" {
				return allowed(target.Obj, target.Act)
			}
		}
		return allowed(path, method)
	}})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	assets, err := templates.EmbeddedStaticFS()
	if err != nil {
		t.Fatal(err)
	}
	engine.StaticFS("/static", assets)
	server := httptest.NewServer(engine)
	defer server.Close()
	dir := os.Getenv("GOWP_COMMERCE_SCREENSHOTS")
	if dir == "" {
		dir = t.TempDir()
	}
	cmd := exec.CommandContext(t.Context(), "python3", "-c", trackingBrowser, server.URL, f.projectID, fmt.Sprint(order.ID), data, filepath.Join(dir, "tracking-preview.png"), filepath.Join(dir, "tracking-detail.png"))
	if log, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("轨迹交互失败 %v\n%s", err, log)
	}
}

const trackingBrowser = `
import sys
from playwright.sync_api import sync_playwright,expect
base,pid,order,data,before,after=sys.argv[1:]
with sync_playwright() as p:
 b=p.chromium.launch()
 page=b.new_page(viewport={"width":1440,"height":1040})
 page.set_default_timeout(6000)
 page.on("pageerror",lambda e: print(e))
 page.on("response",lambda r: print(r.url,r.status) if r.status>=400 else None)
 assert page.goto(base+"/admin/orders?project="+pid).ok
 page.locator("details:has(#tracking-preview) summary").first.click()
 page.locator("#tracking-file").set_input_files({"name":"tracking.csv","mimeType":"text/csv","buffer":data.encode()})
 page.locator("#tracking-preview button[type=submit]").first.click()
 expect(page.locator("#tracking-apply")).to_be_visible()
 page.locator("details:has(#tracking-preview)").screenshot(path=before)
 page.locator("#tracking-apply button[type=submit]").first.click()
 expect(page.locator("#tracking-result")).to_contain_text("已导入物流轨迹")
 assert page.goto(base+"/admin/orders/detail?project="+pid+"&orderId="+order).ok
 history=page.locator("section:has(h2:text-is('物流轨迹'))")
 expect(history).to_contain_text("物流异常")
 expect(history).to_contain_text("延误,待跟进")
 history.screenshot(path=after)
 b.close()
`
