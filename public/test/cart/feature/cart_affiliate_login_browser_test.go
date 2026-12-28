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

	"golang.org/x/crypto/bcrypt"

	affiliatedto "go_wp/internal/module/affiliate/dto"
	affiliateservice "go_wp/internal/module/affiliate/service"
	orderdto "go_wp/internal/module/order/dto"
	projectservice "go_wp/internal/module/project/service"
	usermodel "go_wp/internal/module/user/model"
	"go_wp/internal/routers"
	"go_wp/pkg/database"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

func TestAffiliateGuestReferralSurvivesLoginBrowser(t *testing.T) {
	if os.Getenv("GOWP_AFFILIATE_BROWSER") != "1" {
		t.Skip("设置GOWP_AFFILIATE_BROWSER=1验证匿名推荐、真实登录、购买归因")
	}
	script, err := filepath.Abs("testdata/affiliate_login_browser.py")
	if err != nil {
		t.Fatal(err)
	}
	f, engine, assembly := newStorefrontOrderBrowser(t)
	db := f.db
	product, variant := f.addProduct(t, "推荐来源登录商品", 10, 20)
	const host = "referral.example.test"
	site := support.ActivateBrowserSite(t, db, f.projectID, host)
	f.enableCommerce(t, site)
	if _, err := assembly.ReloadHosts(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	publishBrowserProducts(t, f, site, product)
	hash, err := bcrypt.GenerateFromPassword([]byte("Referral-Test-Password-42"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	seller := usermodel.UserEntity{Username: "real-referrer", Email: "referrer@example.invalid", Password: string(hash), Status: 1}
	buyer := usermodel.UserEntity{Username: "real-referral-buyer", Email: "referral-buyer@example.invalid", Password: string(hash), Status: 1}
	if err := db.Create(&seller).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&buyer).Error; err != nil {
		t.Fatal(err)
	}
	service := affiliateservice.NewService(db, f.orders, f.projects, projectservice.NewSiteService(db, nil))
	scope := affiliatedto.ScopeReq{ProjectID: f.projectID, SiteID: site}
	if err := service.SaveProgram(t.Context(), &affiliatedto.ProgramReq{ScopeReq: scope, Enabled: true, RateBP: 1000, HoldDays: 0, WindowDays: 30}); err != nil {
		t.Fatal(err)
	}
	if err := service.Join(t.Context(), f.projectID, site, seller.ID); err != nil {
		t.Fatal(err)
	}
	view, err := service.Workspace(t.Context(), &scope, seller.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	member := view.Members[0]
	if err := service.SetMember(t.Context(), &affiliatedto.MemberReq{ScopeReq: scope, ID: member.ID, Status: "approved"}); err != nil {
		t.Fatal(err)
	}
	// 通过真实页面创建/构建/激活链发布登录组件。
	if err := support.SeedTestAdmin(t, db, support.TestAdminUsername, support.TestAdminPassword); err != nil {
		t.Fatal(err)
	}
	admin, err := support.LoginAdminSession(t, engine, support.TestAdminUsername, support.TestAdminPassword)
	if err != nil {
		t.Fatal(err)
	}
	send := func(op string, body any) {
		t.Helper()
		rec, e := support.SendRequest(engine, support.RequestOptions{Method: http.MethodPost, Path: "/api/page/" + op, Headers: map[string]string{"Cookie": admin.Cookie, "X-CSRF-Token": admin.CSRFToken}, Body: body})
		if e != nil || rec.Code != http.StatusOK {
			t.Fatalf("页面%s失败: %v %s", op, e, rec.Body)
		}
	}
	created, e := support.SendRequest(engine, support.RequestOptions{Method: http.MethodPost, Path: "/api/page/create", Headers: map[string]string{"Cookie": admin.Cookie, "X-CSRF-Token": admin.CSRFToken}, Body: map[string]any{"projectId": f.projectID, "siteId": site, "kind": "home", "contentTargetType": "none", "draftPath": "/affiliate-login", "draftDocument": map[string]any{"settings": map[string]any{"layout": map[string]string{"mode": "full"}}, "root": json.RawMessage(`[{"id":"login","type":"core.userForms","props":{"mode":"login","showAffiliate":true}}]`)}}})
	if e != nil || created.Code != 200 {
		t.Fatalf("创建登录产物: %v %s", e, created.Body)
	}
	var page struct{ ID string }
	if err := support.DecodeResponseData(created, &page); err != nil {
		t.Fatal(err)
	}
	send("build", map[string]string{"id": page.ID, "lang": "zh-CN"})
	send("publish", map[string]string{"id": page.ID, "lang": "zh-CN"})
	server := support.NewBrowserSiteServer(t, engine, host)
	raw, err := json.Marshal(map[string]string{"origin": server.URL, "code": member.Code, "project": f.projectID, "variant": variant, "buyer": buyer.Username, "seller": seller.Username, "password": "Referral-Test-Password-42", "email": buyer.Email})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", script)
	cmd.Stdin = bytes.NewReader(raw)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("推荐真实登录浏览器失败: %v\n%s", err, output)
	}
	var result struct{ First, Copied, Self uint64 }
	if err := json.Unmarshal(output, &result); err != nil {
		t.Fatal(err)
	}
	for _, id := range []uint64{result.First, result.Copied, result.Self} {
		if _, err := f.orders.PayOrder(t.Context(), &orderdto.PayOrderReq{OrderID: id, PaymentMethod: "manual", TransactionID: "isolated-referral"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := service.SyncPending(t.Context(), f.projectID); err != nil {
		t.Fatal(err)
	}
	view, err = service.Workspace(t.Context(), &scope, seller.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Commissions) != 1 || view.Commissions[0].OrderID != result.First || view.Commissions[0].Amount != 100 {
		t.Fatalf("匿名推荐登录后应计佣，复制会话和自购不可计佣: %+v", view.Commissions)
	}
	t.Log("匿名推荐后CSRF真实轮换仍保留归因；不同签名会话复制ID和本人购买均未计佣")
}

func newStorefrontOrderBrowser(t *testing.T) (*cartFixture, *web.Router, *routers.Assembly) {
	t.Helper()
	t.Setenv("GOWP_SERVER_MODE", "test")
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	cfg := support.NewComponentTestConfig(t)
	t.Chdir(t.TempDir())
	var assembly *routers.Assembly
	engine, cleanup, err := support.SetupTestBootstrap(support.BootstrapOptions{ConfigPath: cfg, InitComponents: true, RouteRegistrar: func(r *web.Router) {
		var e error
		assembly, e = routers.BuildAssembly(t.Context(), r, nil)
		if e != nil {
			assembly.Stop()
			t.Fatal(e)
		}
	}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		assembly.Stop()
		if err := cleanup(); err != nil {
			t.Error(err)
		}
	})
	// 正式购物车/订单与测试服务共享同一隔离库，支付完成只调用本地人工记账，不外连。
	db, err := database.GetDB()
	if err != nil {
		t.Fatal(err)
	}
	return cartFixtureOnDB(t, db, offlineGateway{}), engine, assembly
}
