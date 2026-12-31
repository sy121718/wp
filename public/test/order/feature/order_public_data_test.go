package feature

import (
	"bytes"
	"context"
	"fmt"
	projectservice "go_wp/internal/module/project/service"
	userservice "go_wp/internal/module/user/service"
	"go_wp/internal/routers"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	orderdto "go_wp/internal/module/order/dto"
	orderhttp "go_wp/internal/module/order/http"
	userhttp "go_wp/internal/module/user/http"
	json "go_wp/pkg/jsonx"

	"github.com/google/uuid"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"

	"go_wp/public/test/support"
)

func TestOrderPublicDataProtocol(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	if err := support.SetupRedisForTest(t); err != nil {
		t.Skipf("Redis 不可用，跳过真实访客会话: %v", err)
	}
	router := web.New(nil)
	pageview.InstallOnRouter(router)
	users := userservice.NewService(f.db, f.mail, "go_wp", nil)
	p := &platform.Platform{DB: f.db, Router: router, BaseAPI: router, API: router.Group("/api")}
	userMod := userhttp.NewUserModule(userhttp.UserDeps{
		Platform: p,
		Mail:     f.mail, SiteName: "go_wp",
	})
	if err := userMod.Setup(); err != nil {
		t.Fatal(err)
	}
	const host = "order-protocol.example.test"
	siteID := support.ActivateBrowserSite(t, f.db, f.projectID, host)
	bindings, err := projectservice.LoadHostBindings(t.Context(), f.db, false)
	registry := projectservice.NewHostRegistry()
	if err != nil || !registry.Replace(1, bindings) {
		t.Fatalf("装载可信站点: %v", err)
	}
	orderGroup := p.BaseAPI.JSON().Group("/api/site/orders", routers.HostScopeMiddleware(registry),
		userhttp.VisitorIdentityMiddleware(users), userhttp.VisitorCSRFMiddleware())
	orderGroup.Use(mw.RequestRateLimitMiddleware(90, time.Minute), orderhttp.RequireVisitorOrderUser())
	orderHandle := orderhttp.NewPublicHandle(f.orders)
	orderGroup.GET("", orderHandle.VisitorList)
	orderGroup.GET("/detail", orderHandle.VisitorDetail)
	orderGroup.GET("/returnable", orderHandle.VisitorReturnable)
	orderGroup.GET("/returns", orderHandle.VisitorReturns)
	orderGroup.POST("/returns", orderHandle.VisitorRequestReturn)
	_, variant := f.addProduct(t, "订单JSON商品", 23.45, 10)
	orderID, _, itemID := f.paidOrder(t, "order-json-owner@example.com", variant, 3)
	otherOrder, _, _ := f.paidOrder(t, "order-json-other@example.com", variant, 1)
	for _, id := range []uint64{orderID, otherOrder} {
		if err := f.patchOrder(t.Context(), id, map[string]any{"source_site_id": siteID}); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.patchOrder(context.Background(), orderID, map[string]any{"admin_note": "后台私有备注", "ip_address": "192.0.2.45", "user_agent": "private-agent"}); err != nil {
		t.Fatal(err)
	}
	cookies := map[string]*http.Cookie{}
	csrf := ""
	request := func(method, path, contentType, body, token string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Host = host
		req.RemoteAddr = "198.51.100.47:3456"
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		if token != "" {
			req.Header.Set("X-CSRF-Token", token)
		}
		for _, cookie := range cookies {
			req.AddCookie(cookie)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s: status=%d want=%d body=%s", method, path, rec.Code, want, rec.Body.String())
		}
		if !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") || rec.Header().Get("Location") != "" || rec.Header().Get("HX-Redirect") != "" {
			t.Fatalf("订单入口必须仅返回JSON: %s", rec.Body.String())
		}
		for _, cookie := range rec.Result().Cookies() {
			cookies[cookie.Name] = cookie
		}
		if token := rec.Header().Get("X-CSRF-Token"); token != "" {
			csrf = token
		}
		if strings.HasPrefix(path, "/api/site/orders") {
			for _, bad := range []string{"adminNote", "costPrice", "ipAddress", "userAgent", "transactionId", "operatorName", "operatorType", "customerEmail", "userId", "totalLabel", "unitPriceLabel", "refundLabel", "statusLabel", "SQLSTATE", "<form", "<div", "后台私有备注", "private-agent"} {
				if strings.Contains(rec.Body.String(), `"`+bad+`":`) || strings.Contains(rec.Body.String(), bad) && (bad == "SQLSTATE" || bad == "<form" || bad == "<div" || bad == "后台私有备注" || bad == "private-agent") {
					t.Fatalf("订单出口泄漏%s: %s", bad, rec.Body.String())
				}
			}
			if want >= 400 {
				var failed struct {
					Message string `json:"message"`
				}
				if err := json.Unmarshal(rec.Body.Bytes(), &failed); err != nil || failed.Message == "" || strings.Contains(failed.Message, ".err.") {
					t.Fatalf("错误须给出可读业务文案: %s", rec.Body.String())
				}
			}
		}
		return rec
	}
	base := "/api/site/orders?projectId=" + f.projectID
	request("GET", base, "", "", "", 401)
	cookies["gowp_session"] = &http.Cookie{Name: "gowp_session", Value: "admin-session-is-not-visitor"}
	request("GET", base, "", "", "", 401)
	delete(cookies, "gowp_session")
	request("GET", "/api/site/user/session", "", "", "", 200)
	login := func(email string) {
		t.Helper()
		var account, password any
		for _, mail := range f.mail.calls {
			if mail.TemplateKey == "guest_account" && mail.To == email {
				account, password = mail.Vars["username"], mail.Vars["password"]
			}
		}
		if account == nil || password == nil {
			t.Fatal("缺少真实开号邮件夹具")
		}
		// 站点登录是显式表单协议；JSON 已被收窄拒绝。
		form := url.Values{"account": {fmt.Sprint(account)}, "password": {fmt.Sprint(password)}}
		request("POST", "/api/site/user/login", "application/x-www-form-urlencoded", form.Encode(), csrf, 200)
	}
	login("order-json-owner@example.com")
	listRec := request("GET", base+"&userId=999999&page=9&limit=1", "", "", "", 200)
	if listRec.Header().Get("Cache-Control") != "no-store" || cookies["gowp_user_session"] == nil {
		t.Fatal("订单事实须走独立访客会话且不可缓存")
	}
	var list struct {
		Data orderdto.VisitorOrderListResp `json:"data"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &list); err != nil || list.Data.Total != 1 || len(list.Data.List) != 1 || list.Data.List[0].ID != orderID {
		t.Fatalf("访客列表归属错误: %+v err=%v", list.Data, err)
	}
	if pg := list.Data.Pagination; pg.Page != 1 || pg.Pages != 1 || pg.Total != 1 || pg.Limit != 1 || pg.HasPrev || pg.HasNext || pg.HasPagination {
		t.Fatalf("越界页应回到本人最后一页，实际 %+v", pg)
	}
	path := func(name string, id uint64, project string) string {
		return fmt.Sprintf("/api/site/orders/%s?projectId=%s&orderId=%d", name, project, id)
	}
	var detail struct {
		Data orderdto.VisitorOrderDetailResp `json:"data"`
	}
	detailRec := request("GET", path("detail", orderID, f.projectID), "", "", "", 200)
	if err := json.Unmarshal(detailRec.Body.Bytes(), &detail); err != nil || detail.Data.Head.ID != list.Data.List[0].ID || detail.Data.Head.Total != list.Data.List[0].Total || detail.Data.Items[0].LineTotal != detail.Data.Head.Total {
		t.Fatalf("列表、详情与商品成交金额应相等: %+v err=%v", detail.Data, err)
	}
	if !strings.Contains(detailRec.Body.String(), `"createTime":1`) || !strings.Contains(detailRec.Body.String(), `"completedAt":null`) || detail.Data.Head.Total != 7035 {
		t.Fatal("金额须为整数分，时间须为原始毫秒或显式 null")
	}
	var notFound string
	for _, name := range []string{"detail", "returnable", "returns"} {
		foreign := request("GET", path(name, otherOrder, f.projectID), "", "", "", 404)
		// 可信Host与请求工程不一致由scope guard先拒绝，不进入订单查询。
		req := httptest.NewRequest(http.MethodGet, path(name, orderID, uuid.NewString()), nil)
		req.Host = host
		for _, cookie := range cookies {
			req.AddCookie(cookie)
		}
		denied := httptest.NewRecorder()
		router.ServeHTTP(denied, req)
		if denied.Code != http.StatusForbidden || denied.Body.Len() != 0 || denied.Header().Get("Location") != "" {
			t.Fatalf("跨工程请求必须先拒绝且不泄漏订单: %d %s", denied.Code, denied.Body.String())
		}
		notFound = foreign.Body.String()
	}
	readAvailable := func() orderdto.ReturnableResp {
		t.Helper()
		rec := request("GET", path("returnable", orderID, f.projectID), "", "", "", 200)
		var payload struct {
			Data orderdto.ReturnableResp `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		return payload.Data
	}
	before := readAvailable()
	if !before.CanRequest || before.ReturnableTotal != 3 {
		t.Fatal("付费订单的可退事实应由服务提供")
	}
	requestID := uuid.NewString()
	// 退货申请声明为表单协议：items 用 orderItemId/quantity 平行数组表达。
	baseReturnForm := func() url.Values {
		return url.Values{
			"projectId": {f.projectID}, "orderId": {fmt.Sprint(orderID)},
			"orderItemId": {fmt.Sprint(itemID)}, "quantity": {"1"},
			"reason": {"尺码不合适"}, "requestId": {requestID},
			// 客户端伪造的可信字段必须被服务端忽略。
			"userId": {"999999"}, "siteId": {uuid.NewString()},
		}
	}
	request("POST", "/api/site/orders/returns", "application/x-www-form-urlencoded", baseReturnForm().Encode(), "", 403)
	zeroQty := baseReturnForm()
	zeroQty.Set("quantity", "0")
	request("POST", "/api/site/orders/returns", "application/x-www-form-urlencoded", zeroQty.Encode(), csrf, 400)
	noReason := baseReturnForm()
	noReason.Set("reason", "")
	request("POST", "/api/site/orders/returns", "application/x-www-form-urlencoded", noReason.Encode(), csrf, 400)
	if after := readAvailable(); after.ReturnableTotal != before.ReturnableTotal {
		t.Fatal("失败申请不得占用可退数量")
	}
	created := request("POST", "/api/site/orders/returns", "application/x-www-form-urlencoded", baseReturnForm().Encode(), csrf, 200)
	var first struct {
		Data orderdto.VisitorReturnResp `json:"data"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &first); err != nil {
		t.Fatal(err)
	}
	form := url.Values{"projectId": {f.projectID}, "orderId": {fmt.Sprint(orderID)}, "orderItemId": {fmt.Sprint(itemID)}, "quantity": {"1"}, "reason": {"尺码不合适"}, "requestId": {requestID}}
	var formBody bytes.Buffer
	writer := multipart.NewWriter(&formBody)
	for key, values := range form {
		for _, value := range values {
			if err := writer.WriteField(key, value); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	replay := request("POST", "/api/site/orders/returns", writer.FormDataContentType(), formBody.String(), csrf, 200)
	var second struct {
		Data orderdto.VisitorReturnResp `json:"data"`
	}
	if err := json.Unmarshal(replay.Body.Bytes(), &second); err != nil || second.Data.ID != first.Data.ID || second.Data.RefundAmount != first.Data.RefundAmount || second.Data.RefundAmount != detail.Data.Items[0].UnitPrice {
		t.Fatalf("urlencoded 与 FormData 重试须返回同一申请和服务金额: first=%+v second=%+v err=%v", first.Data, second.Data, err)
	}
	overQty := baseReturnForm()
	overQty.Set("quantity", "2")
	request("POST", "/api/site/orders/returns", "application/x-www-form-urlencoded", overQty.Encode(), csrf, 409)
	var returns struct {
		Data orderdto.VisitorReturnListResp `json:"data"`
	}
	if err := json.Unmarshal(request("GET", path("returns", orderID, f.projectID), "", "", "", 200).Body.Bytes(), &returns); err != nil || returns.Data.Total != 1 || returns.Data.List[0].ID != first.Data.ID {
		t.Fatalf("重试只落一张申请: %+v err=%v", returns.Data, err)
	}
	if after := readAvailable(); before.ReturnableTotal-after.ReturnableTotal != first.Data.Items[0].Quantity {
		t.Fatal("可退数量变化须等于唯一申请数量")
	}

	if err := f.patchOrder(context.Background(), orderID, map[string]any{"status": "pending"}); err != nil {
		t.Fatal(err)
	}
	if readAvailable().CanRequest {
		t.Fatal("未付款不得显示可申请事实")
	}
	otherRequest := baseReturnForm()
	otherRequest.Set("requestId", uuid.NewString())
	request("POST", "/api/site/orders/returns", "application/x-www-form-urlencoded", otherRequest.Encode(), csrf, 400)

	cookies = map[string]*http.Cookie{}
	request("GET", "/api/site/user/session", "", "", "", 200)
	login("order-json-other@example.com")
	foreignReplay := request("POST", "/api/site/orders/returns", "application/x-www-form-urlencoded", baseReturnForm().Encode(), csrf, 404)
	if foreignReplay.Body.String() != notFound {
		t.Fatal("已知幂等键不能探测他人申请")
	}
}
