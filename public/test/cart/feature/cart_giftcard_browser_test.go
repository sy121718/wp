package feature

import (
	"bytes"
	"context"
	usermodel "go_wp/internal/module/user/model"
	"go_wp/internal/routers"
	"go_wp/pkg/database"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
	"golang.org/x/crypto/bcrypt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestGiftCardBrowser(t *testing.T) {
	if os.Getenv("GOWP_GIFT_BROWSER") != "1" {
		t.Skip("设置GOWP_GIFT_BROWSER=1验证后台发卡、真实登录、结账和余额")
	}
	script, err := filepath.Abs("testdata/giftcard_browser.py")
	if err != nil {
		t.Fatal(err)
	}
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
	// 正式购物车/订单与测试服务共享同一隔离库，只使用本地礼品卡，不外连。
	db, err := database.GetDB()
	if err != nil {
		t.Fatal(err)
	}
	f := cartFixtureOnDB(t, db, offlineGateway{})
	product, variant := f.addProduct(t, "真实结账礼品卡商品", 10, 20)
	f.setShippingPolicy(t, 0, 0)
	const host = "gift.example.test"
	site := support.ActivateBrowserSite(t, db, f.projectID, host)
	f.enableCommerce(t, site)
	if _, err := assembly.ReloadHosts(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	publishBrowserProducts(t, f, site, product)
	hash, err := bcrypt.GenerateFromPassword([]byte("Gift-Test-Password-42"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	buyer := usermodel.UserEntity{Username: "real-gift-buyer", Email: "gift-buyer@example.invalid", Password: string(hash), Status: 1}
	if err := db.Create(&buyer).Error; err != nil {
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
	created, e := support.SendRequest(engine, support.RequestOptions{Method: http.MethodPost, Path: "/api/page/create", Headers: map[string]string{"Cookie": admin.Cookie, "X-CSRF-Token": admin.CSRFToken}, Body: map[string]any{"projectId": f.projectID, "siteId": site, "kind": "home", "contentTargetType": "none", "draftPath": "/card-payment", "draftDocument": map[string]any{"settings": map[string]any{"layout": map[string]string{"mode": "full"}}, "root": json.RawMessage(`[{"id":"login","type":"core.userForms","props":{"mode":"login","showGiftCard":true}},{"id":"pay","type":"core.checkoutForm","props":{"showGiftCard":true},"actions":{"success":{"kind":"local","partKey":"result"}}}]`)}}})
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
	control := httptest.NewTLSServer(engine)
	defer control.Close()
	raw, err := json.Marshal(map[string]string{"origin": server.URL, "site": site, "cookie": admin.Cookie, "admin": control.URL, "uid": strconv.FormatUint(buyer.ID, 10), "project": f.projectID, "variant": variant, "buyer": buyer.Username, "password": "Gift-Test-Password-42", "email": buyer.Email})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", script)
	cmd.Stdin = bytes.NewReader(raw)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("礼品卡浏览器失败: %v\n%s", err, output)
	}
	var result struct{ Balance int64 }
	if err := db.Table("gift_cards").Where("project_id=? AND user_id=?", f.projectID, buyer.ID).Take(&result).Error; err != nil || result.Balance != 2100 {
		t.Fatalf("发卡、充值和扣卡账实不符 %v %+v", err, result)
	}
}
