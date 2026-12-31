package feature

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	orderdto "go_wp/internal/module/order/dto"
	orderhttp "go_wp/internal/module/order/http"
	ordermodel "go_wp/internal/module/order/model"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	userhttp "go_wp/internal/module/user/http"
	"go_wp/internal/routers"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/platform"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/pkg/web/actor"
	"go_wp/public/test/support"
	"gorm.io/gorm"
)

// TestVisitorOrdersAndReturnsRequireTrustedSite 验证同工程双站、跨工程站、本人和无来源历史的访问边界。
func TestVisitorOrdersAndReturnsRequireTrustedSite(t *testing.T) {
	t.Setenv("GOWP_REQUIRE_PG", "1")
	t.Setenv("GOWP_REQUIRE_REDIS", "1")
	if err := support.SetupRedisForTest(t); err != nil {
		t.Fatal(err)
	}
	f := newOrderFixture(t)
	_, variant := f.addProduct(t, "SITE-ISOLATION", 10, 20)
	ctx := t.Context()
	sites := projectservice.NewSiteService(f.db, nil)
	createSite := func(project, code string) string {
		t.Helper()
		domain := code + ".site-isolation.example.test"
		site, err := sites.CreateSite(ctx, &projectdto.SiteCreateReq{ProjectID: project, Code: code, Name: code, PrimaryDomain: domain, DefaultLang: "zh-CN", EnabledLangs: []string{"zh-CN"}})
		if err != nil {
			t.Fatal(err)
		}
		ds, err := sites.ListSiteDomains(ctx, project, site.ID)
		if err != nil || len(ds) != 1 {
			t.Fatalf("站点域名: %+v %v", ds, err)
		}
		if err := sites.VerifyDomainDNS(ctx, project, site.ID, domain, func(context.Context, string) ([]string, error) { return []string{ds[0].VerifyToken}, nil }); err != nil {
			t.Fatal(err)
		}
		if err := sites.ActivateSite(ctx, project, site.ID); err != nil {
			t.Fatal(err)
		}
		return site.ID
	}
	a, b := createSite(f.projectID, "alpha"), createSite(f.projectID, "beta")
	foreign, err := f.projects.Create(ctx, &projectdto.CreateReq{Name: "隔离对照工程"})
	if err != nil {
		t.Fatal(err)
	}
	c := createSite(foreign.ID, "gamma")
	oa, user, ia := f.paidOrder(t, "same-visitor@example.invalid", variant, 2)
	ob, sameUser, ib := f.paidOrder(t, "same-visitor@example.invalid", variant, 2)
	history, _, _ := f.paidOrder(t, "same-visitor@example.invalid", variant, 1)
	if err := f.patchOrder(ctx, history, map[string]any{"source_site_id": nil}); err != nil {
		t.Fatal(err)
	}
	if sameUser != user {
		t.Fatal("夹具必须同一访客")
	}
	for id, site := range map[uint64]string{oa: a, ob: b} {
		if err := f.patchOrder(ctx, id, map[string]any{"source_site_id": site}); err != nil {
			t.Fatal(err)
		}
	}
	oc := &ordermodel.OrderEntity{ProjectID: foreign.ID, SourceSiteID: &c, UserID: &user, OrderNo: "PC-" + uuid.NewString(), Status: ordermodel.OrderStatusPaid, Currency: "CNY", Total: 1000, Attribution: json.RawMessage("{}"), CreateTime: time.Now(), UpdateTime: time.Now()}
	if err := f.orderModel.Create(ctx, oc); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		project, site string
		want          uint64
	}{{f.projectID, a, oa}, {f.projectID, b, ob}, {foreign.ID, c, oc.ID}} {
		rows, err := f.orders.ListVisitorOrders(ctx, &orderdto.VisitorOrderListReq{ProjectID: tc.project, SiteID: tc.site, UserID: user})
		if err != nil || rows.Total != 1 || len(rows.List) != 1 || rows.List[0].ID != tc.want {
			t.Fatalf("站点订单范围: %+v %v", rows, err)
		}
	}
	for _, id := range []uint64{ob, history, oc.ID} {
		if _, err := f.orders.GetVisitorOrder(ctx, &orderdto.VisitorOrderDetailReq{ProjectID: f.projectID, SiteID: a, UserID: user, OrderID: id}); err == nil {
			t.Fatalf("站A不应读订单%d", id)
		}
		if _, err := f.orders.ReturnableOfOrder(ctx, &orderdto.VisitorOrderDetailReq{ProjectID: f.projectID, SiteID: a, UserID: user, OrderID: id}); err == nil {
			t.Fatalf("站A不应读退货资格%d", id)
		}
	}
	if _, err := f.orders.ListVisitorOrders(ctx, &orderdto.VisitorOrderListReq{ProjectID: f.projectID, UserID: user}); err == nil {
		t.Fatal("缺站点不可回落全工程")
	}
	if _, err := f.orders.GetVisitorOrder(ctx, &orderdto.VisitorOrderDetailReq{ProjectID: f.projectID, SiteID: a, UserID: user + 999, OrderID: oa}); err == nil {
		t.Fatal("另一访客不可读")
	}
	key := uuid.NewString()
	apply := func(site string, id, item uint64, request string) error {
		_, err := f.orders.RequestReturn(ctx, &orderdto.ReturnRequestReq{ProjectID: f.projectID, SiteID: site, UserID: user, OrderID: id, RequestID: request, Reason: "站点隔离", Items: []orderdto.ReturnItemReq{{OrderItemID: item, Quantity: 1}}})
		return err
	}
	if err := apply(a, oa, ia, key); err != nil {
		t.Fatal(err)
	}
	if err := apply(b, oa, ia, key); err == nil {
		t.Fatal("跨站不能通过重放读取或申请退货")
	}
	if err := apply(a, ob, ib, uuid.NewString()); err == nil {
		t.Fatal("站A不可申请站B退货")
	}
	if err := apply(a, history, ia, uuid.NewString()); err == nil {
		t.Fatal("无来源历史不可申请访客退货")
	}
	if err := apply(b, ob, ib, uuid.NewString()); err != nil {
		t.Fatal(err)
	}
	for _, site := range []string{a, b} {
		list, err := f.orders.ListVisitorReturns(ctx, &orderdto.VisitorReturnListReq{ProjectID: f.projectID, SiteID: site, UserID: user})
		if err != nil || list.Total != 1 {
			t.Fatalf("退货列表应只含本站: %+v %v", list, err)
		}
	}
	if _, err := f.orders.ListVisitorReturns(ctx, &orderdto.VisitorReturnListReq{ProjectID: f.projectID, SiteID: a, OrderID: ob, UserID: user}); err == nil {
		t.Fatal("跨站退货详情不可读")
	}
	// 后台无来源历史保留，不迁移/删除历史数据。
	if _, err := f.orders.GetOrder(ctx, &orderdto.GetOrderReq{ProjectID: f.projectID, OrderID: history}); err != nil {
		t.Fatalf("后台历史不可丢失: %v", err)
	}
	admin, err := f.orders.ListOrders(ctx, &orderdto.ListOrderReq{ProjectID: f.projectID, Limit: 10})
	if err != nil || admin.Total != 3 {
		t.Fatalf("后台工程历史必须保留3单: %+v %v", admin, err)
	}
	bindings, err := projectservice.LoadHostBindings(ctx, f.db, false)
	if err != nil {
		t.Fatal(err)
	}
	registry := projectservice.NewHostRegistry()
	if !registry.Replace(1, bindings) {
		t.Fatal("Host快照未装载")
	}
	router := web.New(nil)
	pageview.InstallOnRouter(router)
	p := &platform.Platform{Router: router, API: router.Group("/api")}
	if err := (&userhttp.UserModule{Service: f.users, Deps: userhttp.UserDeps{Platform: p}}).Setup(); err != nil {
		t.Fatal(err)
	}
	(&orderhttp.OrderModule{Service: f.orders, Deps: orderhttp.OrderDeps{Platform: &platform.Platform{Router: router}, PublicMiddleware: []web.Middleware{routers.HostScopeMiddleware(registry), userhttp.VisitorCSRFMiddleware()}}}).Setup()
	get := func(host, path string, want int) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Host = host
		req = req.WithContext(actor.WithVisitorID(req.Context(), user))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("Host=%s GET %s: %d want%d %s", host, path, rec.Code, want, rec.Body.String())
		}
	}
	base := "/api/site/orders"
	get("alpha.site-isolation.example.test", base+"?projectId="+f.projectID+"&siteId="+b, 200)
	for _, path := range []string{"detail", "returnable", "returns"} {
		get("alpha.site-isolation.example.test", fmt.Sprintf("%s/%s?projectId=%s&orderId=%d", base, path, f.projectID, oa), 200)
	}
	get("alpha.site-isolation.example.test", fmt.Sprintf("%s/detail?projectId=%s&orderId=%d&siteId=%s", base, f.projectID, ob, b), 404)
	get("alpha.site-isolation.example.test", fmt.Sprintf("%s/returnable?projectId=%s&orderId=%d", base, f.projectID, ob), 404)
	get("alpha.site-isolation.example.test", fmt.Sprintf("%s/returns?projectId=%s&orderId=%d", base, f.projectID, ob), 404)
	get("alpha.site-isolation.example.test", base+"?projectId="+foreign.ID, 403)
	get("unknown.site-isolation.example.test", base+"?projectId="+f.projectID, 404)
	var returns int64
	if err := f.db.Table("order_returns").Where("project_id=?", f.projectID).Count(&returns).Error; err != nil || returns != 2 {
		t.Fatalf("越权请求不得新增退货: %d %v", returns, err)
	}
	// HTTP列表必须排除站B与无来源历史，而不是只靠客户端过滤。
	req := httptest.NewRequest(http.MethodGet, base+"?projectId="+f.projectID, nil)
	req.Host = "alpha.site-isolation.example.test"
	req = req.WithContext(actor.WithVisitorID(req.Context(), user))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	var body struct {
		Data struct {
			Total int64                       `json:"total"`
			List  []orderdto.VisitorOrderResp `json:"list"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if rec.Code != 200 || body.Data.Total != 1 || len(body.Data.List) != 1 || body.Data.List[0].ID != oa || strings.Contains(rec.Body.String(), "PC-") {
		t.Fatalf("列表边界错误: %s", rec.Body.String())
	}
	t.Logf("工程A双站/B站、跨工程C站、同访客隔离通过；后台3单含null来源保留，访客A/B各1单，各1笔退货，共2笔；Host伪站点不扩大范围")
}

// TestVisitorReturnRechecksSourceSiteAfterLock 验证初读后来源变化时不得继续写退货。
func TestVisitorReturnRechecksSourceSiteAfterLock(t *testing.T) {
	f := newOrderFixture(t)
	_, variant := f.addProduct(t, "退货锁后站点复验", 10, 5)
	orderID, userID, itemID := f.paidOrder(t, "return-lock-site@example.invalid", variant, 1)
	req := f.returnReq(t, orderID, []orderdto.ReturnItemReq{{OrderItemID: itemID, Quantity: 1}})
	req.UserID = userID
	other, err := projectservice.NewSiteService(f.db, nil).CreateSite(t.Context(), &projectdto.SiteCreateReq{ProjectID: f.projectID, Code: "lock-other", Name: "锁前切换站点", PrimaryDomain: "lock-other.example.test", DefaultLang: "zh-CN", EnabledLangs: []string{"zh-CN"}})
	if err != nil {
		t.Fatal(err)
	}
	changed := false
	const callback = "test:change_return_source_before_lock"
	if err := f.db.Callback().Query().Before("gorm:query").Register(callback, func(tx *gorm.DB) {
		if changed || tx.Statement.Table != "orders" {
			return
		}
		if _, locking := tx.Statement.Clauses["FOR"]; !locking {
			return
		}
		changed = true
		if err := f.patchOrder(t.Context(), orderID, map[string]any{"source_site_id": other.ID}); err != nil {
			tx.AddError(err)
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := f.db.Callback().Query().Remove(callback); err != nil {
			t.Error(err)
		}
	})
	if _, err := f.orders.RequestReturn(t.Context(), req); err == nil {
		t.Fatal("锁后来源站点变化必须拒绝")
	}
	if !changed {
		t.Fatal("未触发订单锁前站点变更")
	}
	var count int64
	if err := f.db.Table("order_returns").Where("project_id = ? AND order_id = ?", f.projectID, orderID).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("拒绝后不得产生退货记录: count=%d err=%v", count, err)
	}
}
