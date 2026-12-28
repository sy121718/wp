package feature

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	cartdto "go_wp/internal/module/cart/dto"
	cartservice "go_wp/internal/module/cart/service"
	inventorydto "go_wp/internal/module/inventory/dto"
	orderdto "go_wp/internal/module/order/dto"
	projectcontract "go_wp/internal/module/project/contract"
	projectservice "go_wp/internal/module/project/service"
	usermodel "go_wp/internal/module/user/model"
	json "go_wp/pkg/jsonx"
	"go_wp/public/test/support"
)

func seedToolsOrder(t *testing.T, f *cartFixture, site string, uid uint64, items []orderdto.OrderItemReq) uint64 {
	t.Helper()
	ctx := t.Context()
	order, err := f.orders.CreateOrder(ctx, &orderdto.CreateOrderReq{ProjectID: f.projectID, SourceSiteID: site, SourceDomain: "orders.example.test", CustomerEmail: "buyer@example.invalid", CustomerName: "顾客", Currency: "CNY", Items: items, Shipping: orderdto.OrderAddress{Name: "顾客", Phone: "13800000000", Country: "CN", Address: "测试地址"}, UserID: &uid, AuthenticatedUserID: &uid, PricingUserID: &uid, PricingIdentityFrozen: true, AutomaticShipping: true, RequestID: uuid.NewString()})
	growthCheck(t, err)
	_, err = f.orders.PayOrder(ctx, &orderdto.PayOrderReq{OrderID: order.ID, PaymentMethod: "bacs", TransactionID: uuid.NewString()})
	growthCheck(t, err)
	if _, err = f.orders.ReorderLines(ctx, f.projectID, site, uid, order.ID); err == nil {
		t.Fatal("未完成订单允许复购")
	}
	growthCheck(t, f.db.Table("orders").Where("project_id=? AND id=?", f.projectID, order.ID).Updates(map[string]any{"status": "completed", "completed_at": time.Now().UTC()}).Error)
	growthCheck(t, f.db.Table("order_tracking_events").Create(map[string]any{"project_id": f.projectID, "order_id": order.ID, "source_kind": "shipment", "source_id": uuid.NewString(), "tracking_no": "TRACK-1024", "carrier_name": "测试承运商", "occurred_at": time.Now().UTC(), "status": "delivered", "location": "上海", "detail": "private-operator-note", "operator_id": 1}).Error)
	return order.ID
}

func toolsCustomer(t *testing.T, f *cartFixture) uint64 {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte("Reorder-Password-42"), bcrypt.MinCost)
	growthCheck(t, err)
	buyer := usermodel.UserEntity{Username: "tools-buyer", Email: "buyer@example.invalid", Password: string(hash), Status: 1}
	growthCheck(t, f.db.Create(&buyer).Error)
	return buyer.ID
}

func TestOrderToolsPublishedBrowser(t *testing.T) {
	if os.Getenv("GOWP_CART_BROWSER") != "1" {
		t.Skip("设置 GOWP_CART_BROWSER=1 验收已发布订单轨迹和再次购买")
	}
	script, err := filepath.Abs("testdata/order_tools.py")
	growthCheck(t, err)
	f, engine, assembly := newStorefrontOrderBrowser(t)
	product, v := f.addProduct(t, "复购测试", 12, 22)
	const host = "orders.example.test"
	site := support.ActivateBrowserSite(t, f.db, f.projectID, host)
	f.enableCommerce(t, site)
	_, err = assembly.ReloadHosts(t.Context(), false)
	growthCheck(t, err)
	publishBrowserProducts(t, f, site, product)
	uid := toolsCustomer(t, f)
	seedToolsOrder(t, f, site, uid, []orderdto.OrderItemReq{{VariantID: v, Quantity: 2}})
	growthCheck(t, f.db.Table("product_variants").Where("id=?", v).Update("price", 14).Error)
	growthCheck(t, support.SeedTestAdmin(t, f.db, support.TestAdminUsername, support.TestAdminPassword))
	admin, err := support.LoginAdminSession(t, engine, support.TestAdminUsername, support.TestAdminPassword)
	growthCheck(t, err)
	headers := map[string]string{"Cookie": admin.Cookie, "X-CSRF-Token": admin.CSRFToken}
	for path, enabled := range map[string]bool{"/order-tools": true, "/order-basic": false} {
		kind := "home"
		if !enabled {
			kind = "archive"
		}
		nodes := []any{map[string]any{"id": "login", "type": "core.userForms", "props": map[string]any{"mode": "login"}}, map[string]any{"id": "orders", "type": "core.orderList", "props": map[string]any{"showOrderTracking": enabled, "showReorder": enabled}}}
		rec, e := support.SendRequest(engine, support.RequestOptions{Method: http.MethodPost, Path: "/api/page/create", Headers: headers, Body: map[string]any{"projectId": f.projectID, "siteId": site, "kind": kind, "contentTargetType": "none", "draftPath": path, "draftDocument": map[string]any{"settings": map[string]any{"layout": map[string]string{"mode": "full"}}, "root": nodes}}})
		if e != nil || rec.Code != 200 {
			t.Fatalf("订单页创建失败 %v %s", e, rec.Body)
		}
		var page struct{ ID string }
		growthCheck(t, support.DecodeResponseData(rec, &page))
		for _, op := range []string{"build", "publish"} {
			rec, e = support.SendRequest(engine, support.RequestOptions{Method: http.MethodPost, Path: "/api/page/" + op, Headers: headers, Body: map[string]any{"id": page.ID, "lang": "zh-CN"}})
			if e != nil || rec.Code != 200 {
				t.Fatalf("订单页%s失败 %v %s", op, e, rec.Body)
			}
		}
	}
	server := support.NewBrowserSiteServer(t, engine, host)
	raw, err := json.Marshal(map[string]string{"origin": server.URL, "project": f.projectID})
	growthCheck(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), 65*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", script)
	cmd.Stdin = bytes.NewReader(raw)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("订单服务浏览器验收失败 %v\n%s", err, out)
	}
	t.Log(string(out))
}

func TestOrderToolsScopeAndCartPG(t *testing.T) {
	f := cartFixtureOnDB(t, support.NewMigratedPGTestDB(t), offlineGateway{})
	a, v := f.addProduct(t, "复购商品", 10, 30)
	b, w := f.addProduct(t, "同行商品", 2, 12)
	site := f.publishCartProducts(t, "orders.example.test", a, b)
	uid := toolsCustomer(t, f)
	ctx := cartservice.WithSiteScope(t.Context(), site, "orders.example.test")
	id := seedToolsOrder(t, f, site, uid, []orderdto.OrderItemReq{{VariantID: v, Quantity: 3}, {VariantID: w, Quantity: 1}})
	req := &orderdto.VisitorOrderToolsReq{ProjectID: f.projectID, SiteID: site, UserID: uid, OrderID: id, Tracking: true, Reorder: true}
	load := func() *orderdto.VisitorOrderToolsResp {
		t.Helper()
		res, err := f.orders.VisitorOrderTools(ctx, req)
		growthCheck(t, err)
		return res
	}
	buy := &cartdto.ReorderReq{ProjectID: f.projectID, OrderID: id, UserID: &uid}
	for _, bad := range []uint64{0, uid + 1} {
		req.UserID = bad
		if _, err := f.orders.VisitorOrderTools(ctx, req); err == nil {
			t.Fatal("别人可读取轨迹")
		}
		if _, err := f.orders.ReorderLines(ctx, f.projectID, site, bad, id); err == nil {
			t.Fatal("别人可复购")
		}
	}
	req.UserID = uid
	defaultSite, err := projectservice.NewSiteService(f.db, nil).GetDefaultSite(ctx, f.projectID)
	growthCheck(t, err)
	second := defaultSite.ID
	f.enableCommerce(t, second)
	req.SiteID = second
	if _, err := f.orders.VisitorOrderTools(ctx, req); err == nil {
		t.Fatal("跨站可读取轨迹")
	}
	if _, err := f.orders.ReorderLines(ctx, f.projectID, second, uid, id); err == nil {
		t.Fatal("跨站可复购")
	}
	req.SiteID = site
	f.setSiteFeatures(t, site, 0)
	if _, err := f.orders.VisitorOrderTools(ctx, req); err == nil {
		t.Fatal("关闭后可读取轨迹")
	}
	if _, err := f.cart.Reorder(ctx, buy); err == nil {
		t.Fatal("关闭后仍可复购")
	}
	f.setSiteFeatures(t, site, projectcontract.FeatureOrderTracking)
	if got := load(); got.CanReorder || len(got.Events) != 1 || got.Events[0].TrackingNo != "TRACK-1024" {
		t.Fatal("单开物流轨迹不符")
	}
	f.setSiteFeatures(t, site, projectcontract.FeatureReorder)
	if got := load(); !got.CanReorder || got.Tracking || len(got.Events) != 0 {
		t.Fatal("单开复购仍有轨迹")
	}
	growthCheck(t, f.db.Table("product_variants").Where("id=?", v).Update("price", 13).Error)
	first, err := f.cart.Add(ctx, &cartdto.CartAddReq{ProjectID: f.projectID, VariantID: v, Quantity: 1, UserID: &uid})
	growthCheck(t, err)
	buy.Cookie = first.Cookie
	growthCheck(t, f.db.Table("product_variants").Where("id=?", w).Update("enabled", false).Error)
	if got, e := f.cart.Reorder(ctx, buy); e == nil || got != nil {
		t.Fatal("同行失效时不应局部加购")
	}
	growthCheck(t, f.db.Table("product_variants").Where("id=?", w).Update("enabled", true).Error)
	growthCheck(t, f.db.Table("product_variants").Where("id=?", v).Update("stock_limit", 2).Error)
	if _, e := f.cart.Reorder(ctx, buy); e == nil {
		t.Fatal("绕过当前限购")
	}
	growthCheck(t, f.db.Table("product_variants").Where("id=?", v).Update("stock_limit", nil).Error)
	for range 2 {
		snap, e := f.cart.Reorder(ctx, buy)
		growthCheck(t, e)
		if snap.Total != 4100 || snap.ItemCount != 4 || snap.LineCount != 2 {
			t.Fatalf("重复加购或沿用历史金额 %+v", snap)
		}
		buy.Cookie = snap.Cookie
	}
	stock, err := f.inventory.GetStock(ctx, &inventorydto.GetStockReq{ProjectID: f.projectID, VariantID: v, WarehouseID: f.warehouse})
	growthCheck(t, err)
	_, err = f.inventory.ChangeStock(ctx, &inventorydto.ChangeStockReq{
		ProjectID: f.projectID, Direction: "out", ReasonCode: "damage_out", SourceType: "manual",
		Lines: []inventorydto.StockChangeLineReq{{VariantID: v, WarehouseID: f.warehouse, Quantity: stock.Quantity - stock.ReservedQuantity - 2}},
	})
	growthCheck(t, err)
	buy.Cookie = first.Cookie
	if got, e := f.cart.Reorder(ctx, buy); e == nil || got != nil {
		t.Fatal("可用库存仅剩两件时，不应按原单补足三件")
	}
}

func TestReorderGiftQuantitiesPG(t *testing.T) {
	for _, tc := range []struct {
		label string
		pct   int64
		prior bool
		want  int
	}{
		{"两件半价仍是付费商品", 50, false, 3},
		{"减价后赠品仍排除", 100, true, 1},
	} {
		t.Run(tc.label, func(t *testing.T) {
			f := cartFixtureOnDB(t, support.NewMigratedPGTestDB(t), offlineGateway{})
			p, v := f.addProduct(t, "买赠测试", 10, 20)
			site := f.publishCartProducts(t, "orders.example.test", p)
			ctx := cartservice.WithSiteScope(t.Context(), site, "orders.example.test")
			uid := toolsCustomer(t, f)
			actions := []orderdto.DiscountRuleActionReq{}
			if tc.prior {
				actions = append(actions, orderdto.DiscountRuleActionReq{Kind: "percent", Value: 60})
			}
			actions = append(actions, orderdto.DiscountRuleActionReq{Kind: "bogo", BuyQty: 1, GetQty: 2, GetPct: tc.pct})
			growthCheck(t, f.orders.SaveDiscountRule(ctx, &orderdto.DiscountRuleResp{ProjectID: f.projectID, Name: "买赠规则", Status: 1, Priority: 1, Actions: actions}))
			id := seedToolsOrder(t, f, site, uid, []orderdto.OrderItemReq{{VariantID: v, Quantity: 3}})
			f.setSiteFeatures(t, site, projectcontract.FeatureReorder)
			req := &cartdto.ReorderReq{ProjectID: f.projectID, OrderID: id, UserID: &uid}
			snap, err := f.cart.Reorder(ctx, req)
			growthCheck(t, err)
			if snap.ItemCount != tc.want || snap.Total != int64(tc.want)*1000 {
				t.Fatalf("购买件数错误，共%d件，金额%d", snap.ItemCount, snap.Total)
			}
			line := f.db.Table("order_items").Where("order_id=?", id)
			growthCheck(t, line.Update("quantity", 2).Error)
			if _, err := f.cart.Reorder(ctx, req); err == nil {
				t.Fatal("售后数量变化时猜测赠品件数")
			}
			growthCheck(t, f.db.Table("order_items").Where("order_id=?", id).Updates(map[string]any{"quantity": 3, "discount_snapshot": `{"quantity":3,"unitPrice":1000,"rules":[{"kind":"bogo","amount":1000}]}`}).Error)
			if _, err := f.cart.Reorder(ctx, req); err == nil {
				t.Fatal("历史买赠凭据未记录全免件数仍可复购")
			}
		})
	}
}
