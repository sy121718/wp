//go:build uitest

package feature

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	commerceport "go_wp/internal/builder/commerceport"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go_wp/config"
	"go_wp/internal/builder/extensions/presets"
	artifactservice "go_wp/internal/module/artifact/service"
	blockservice "go_wp/internal/module/block/service"
	carthttp "go_wp/internal/module/cart/http"
	templatedto "go_wp/internal/module/contenttemplate/dto"
	templateservice "go_wp/internal/module/contenttemplate/service"
	pagedto "go_wp/internal/module/page/dto"
	pageservice "go_wp/internal/module/page/service"
	paymentcontract "go_wp/internal/module/payment/contract"
	paymentdto "go_wp/internal/module/payment/dto"
	"go_wp/internal/module/payment/outbound"
	"go_wp/internal/module/payment/outbound/drivers/externalapp"
	paymentservice "go_wp/internal/module/payment/service"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationservice "go_wp/internal/module/presentation/service"
	productdto "go_wp/internal/module/product/dto"
	producthttp "go_wp/internal/module/product/http"
	productservice "go_wp/internal/module/product/service"
	projectservice "go_wp/internal/module/project/service"
	pubservice "go_wp/internal/module/publication/service"
	userhttp "go_wp/internal/module/user/http"
	"go_wp/internal/routers"
	"go_wp/internal/templates"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/database"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/platform"
	"go_wp/pkg/test/browser"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

func shopCheck(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

type storefront struct {
	*cartFixture
	url, script, siteID string
	first, second       browserProduct
	payment             *shopPayment
}

// 临时库、临时产物与本机 Redis，装配正式访客和后台路由，不启动后台外发任务。
func newEmptyStorefront(t *testing.T) *storefront {
	t.Helper()
	if os.Getenv("TEST_REDIS_ADDR") == "" {
		t.Fatal("请指定独立测试 Redis：TEST_REDIS_ADDR")
	}
	t.Setenv("GOWP_ENV", "test")
	t.Setenv("GOWP_SERVER_MODE", "debug")
	t.Setenv("GOWP_ENABLE_DEV_LOGIN", "1")
	t.Setenv("GOWP_REQUIRE_PG", "1")
	t.Setenv("GOWP_REQUIRE_REDIS", "1")
	t.Setenv("GOWP_APP_SECRET", rand.Text()+rand.Text())
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	t.Setenv("WP_SITE_BASE_URL", "")
	cfg := support.NewComponentTestConfig(t)
	script, err := filepath.Abs("testdata/storefront.py")
	shopCheck(t, err)
	root, err := filepath.Abs("../../../../internal/templates")
	shopCheck(t, err)
	dir := t.TempDir()
	shopCheck(t, os.Mkdir(filepath.Join(dir, "internal"), 0700))
	shopCheck(t, os.Symlink(root, filepath.Join(dir, "internal/templates")))
	t.Chdir(dir)
	var assembly *routers.Assembly
	engine, cleanup, err := support.SetupTestBootstrap(support.BootstrapOptions{ConfigPath: cfg, InitComponents: true, RouteRegistrar: func(r *web.Router) {
		assembly, err = routers.BuildAssembly(t.Context(), r, nil)
		shopCheck(t, err)
		assembly.Stop()
	}})
	shopCheck(t, err)
	t.Cleanup(func() { shopCheck(t, cleanup()) })
	db, err := database.GetDB()
	shopCheck(t, err)
	// 让并发请求在应用连接池排队，不抢占本机其他测试库和管理连接。
	pool, err := db.DB()
	shopCheck(t, err)
	pool.SetMaxOpenConns(16)
	pool.SetMaxIdleConns(8)
	f := cartFixtureOnDB(t, db, nil)
	const domain = "shop.example.test"
	siteID := support.ActivateBrowserSite(t, db, f.projectID, domain)
	f.enableCommerce(t, siteID)
	_, err = assembly.ReloadHosts(t.Context(), false)
	shopCheck(t, err)
	payment := newShopPayment(t, f, engine)
	// 只为购物车注入本地支付和邮件端口。会话、商品、支付通知、发布和后台仍由完整应用处理。
	cart := web.New(nil)
	view.InstallOnRouter(cart)
	cart.SetRenderer(templates.NewJetHTMLRender("", false))
	cart.Use(routers.HostContextMiddleware(assembly.HostResolver()), view.FailureMiddleware(view.RenderFailure), func(c *web.Ctx) { view.AttachScope(c); c.Next() })
	mod := carthttp.NewCartModule(carthttp.CartDeps{Features: f.projects, Platform: &platform.Platform{Router: cart, DB: db}, Orders: f.orders, Payments: payment, Product: f.products, ModuleSettings: f.projects, PublicMiddleware: []web.Middleware{userhttp.VisitorIdentityMiddleware(f.users), userhttp.VisitorCSRFMiddleware()}})
	mod.Setup()
	shopCheck(t, cart.Group("/api/site").BindViews())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/storage/blue.svg", "/storage/red.svg", "/storage/wide.svg", "/storage/tall.svg":
			width, height := 600, 600
			if r.URL.Path == "/storage/wide.svg" {
				width = 1200
			} else if r.URL.Path == "/storage/tall.svg" {
				height = 1200
			}
			// 本机样品图不依赖开发站点的媒体库或外部 CDN。
			color := "#355b83"
			if r.URL.Path == "/storage/red.svg" {
				color = "#ac5143"
			}
			w.Header().Set("Content-Type", "image/svg+xml")
			fmt.Fprintf(w, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 600 600"><path fill="#f2efe9" d="M0 0h600v600H0z"/>
<path fill="%s" d="M247 101q53 52 106 0l92 38 76 126-76 44-26-43v231H181V266l-26 43-76-44 76-126z"/>
<path fill="none" stroke="#fff" stroke-opacity=".45" stroke-width="4" d="M230 108q70 79 140 0M181 476h238M90 247l77 43m266 0 77-43"/>
<path fill="#fff" opacity=".84" d="M334 216h49v39l-24 12-25-12z"/></svg>`, width, height, color)
			return
		}
		r.Host = domain
		if strings.HasPrefix(r.URL.Path, "/api/site/cart") {
			cart.ServeHTTP(w, r)
			return
		}
		engine.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	t.Setenv("WP_SITE_BASE_URL", server.URL)
	return &storefront{cartFixture: f, siteID: siteID, url: server.URL, script: script, payment: payment}
}

func newStorefront(t *testing.T) *storefront {
	t.Helper()
	f := newEmptyStorefront(t)
	f.first, f.second = cartBrowserProducts(t, f.cartFixture, "棉质口袋短袖", "宽松圆领短袖")
	for id, image := range map[string]string{f.first.id: "/storage/blue.svg", f.second.id: "/storage/red.svg"} {
		_, err := f.products.Update(t.Context(), &productdto.UpdateReq{ProjectID: f.projectID, ID: id, Images: []string{f.url + image}})
		shopCheck(t, err)
	}
	f.publish(t, nil, f.first.id, f.second.id)
	return f
}

func (f *storefront) publish(t *testing.T, catalog json.RawMessage, ids ...string) *presentationservice.Service {
	ctx := t.Context()
	registry, collections := core.NewEntitySourceRegistry(), core.NewCollectionRegistry()
	producthttp.RegisterProductSources(registry, collections, f.products)
	tpl := templateservice.NewService(f.db, f.projects, registry)
	blocks := blockservice.NewService(f.db, f.projects, nil)
	routes := pubservice.NewService(f.db)
	pres := presentationservice.NewService(f.db, tpl, registry, f.projects, blocks, routes, presentationservice.WithPerformanceAudit(support.MobileAudit))
	countries := func(context.Context, string) []commerceport.CheckoutCountry {
		return []commerceport.CheckoutCountry{{Code: "CN", Label: "中国"}}
	}
	sites := projectservice.NewSiteService(f.db, nil)
	pres.Link(presentationservice.PresentationLinkDeps{Sites: sites, Collections: collections, Products: f.products, CheckoutCountries: countries})
	f.products.Link(productservice.ProductLinkDeps{Templates: tpl, Presentations: pres})
	preset := func(key string) json.RawMessage {
		raw, err := (presets.BusinessPresetRegistry{}).ResolvePreset(ctx, "commerce."+key, 1)
		shopCheck(t, err)
		return raw
	}
	// 保留经典双栏的商品画廊和规格区，在下方组合现有购物车及结算组件。
	var detail, checkout struct {
		Root     []json.RawMessage `json:"root"`
		Settings json.RawMessage   `json:"settings"`
	}
	shopCheck(t, json.Unmarshal(preset("product-detail-classic"), &detail))
	shopCheck(t, json.Unmarshal(preset("cart-checkout"), &checkout))
	detail.Root = append(detail.Root, checkout.Root...)
	doc, err := json.Marshal(detail)
	shopCheck(t, err)
	tmpl, err := tpl.Create(ctx, &templatedto.CreateReq{ProjectID: f.projectID, Name: "商品详情与结算", EntityType: "product", DraftDocument: doc})
	shopCheck(t, err)
	_, err = tpl.Activate(ctx, &templatedto.ActivateReq{ID: tmpl.ID})
	shopCheck(t, err)
	targets := presentationservice.NewPublishTargetService(f.db)
	for i, id := range ids {
		_, err = targets.SetTarget(ctx, f.projectID, f.siteID, "product", id, true, nil)
		shopCheck(t, err)
		_, err = pres.CreateInstance(ctx, &presentationdto.CreateInstanceReq{ProjectID: f.projectID, SiteID: f.siteID, TemplateID: tmpl.ID, EntityType: "product", EntityID: id, URLPath: fmt.Sprintf("/products/item-%d", i+1)})
		shopCheck(t, err)
	}
	pages := pageservice.NewService(f.db, artifactservice.NewService(f.db), routes, f.projects, blocks, collections, nil, nil, pageservice.WithPerformanceAudit(support.MobileAudit))
	pages.Link(pageservice.PageLinkDeps{Sites: sites, Products: f.products, Entities: registry, CheckoutCountries: countries, Presentation: pres})
	if catalog == nil {
		catalog = preset("product-center")
	}
	page, err := pages.Create(ctx, &pagedto.CreateReq{ProjectID: f.projectID, SiteID: f.siteID, Kind: "home", ContentTargetType: "none", DraftPath: "/shop", DraftDocument: catalog})
	shopCheck(t, err)
	_, err = pages.Build(ctx, &pagedto.BuildReq{ID: page.ID})
	shopCheck(t, err)
	_, err = pages.Publish(ctx, &pagedto.PublishReq{ID: page.ID})
	shopCheck(t, err)
	return pres
}

// shopPayment 只在测试进程中构造。真实通道先登记交易，模拟商户再发送签名成功通知。
type shopPayment struct {
	*paymentservice.Service
	secret string
	engine http.Handler
	delay  atomic.Bool
}

func signature(key, stamp string, body []byte) string {
	h := hmac.New(sha256.New, []byte(key))
	h.Write([]byte(stamp + "."))
	h.Write(body)
	return hex.EncodeToString(h.Sum(nil))
}

func newShopPayment(t *testing.T, f *cartFixture, engine http.Handler) *shopPayment {
	secret := rand.Text()
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		var in struct {
			OrderNo string `json:"order_no"`
		}
		if err != nil || r.URL.Path != "/initiate" || r.Header.Get("X-GWP-Signature") != signature(secret, r.Header.Get("X-GWP-Timestamp"), body) || json.Unmarshal(body, &in) != nil || in.OrderNo == "" {
			w.WriteHeader(400)
			return
		}
		fmt.Fprintf(w, `{"action_type":"none","provider_trade_no":"local-%s"}`, in.OrderNo)
	}))
	t.Cleanup(upstream.Close)
	cfg, err := config.Current()
	shopCheck(t, err)
	svc := paymentservice.NewService(f.db, f.orders, map[string]outbound.Gateway{"external_app": externalapp.NewWithTransport(upstream.Client().Transport)}, cfg.App.Secret)
	shopCheck(t, svc.SaveChannel(t.Context(), &paymentdto.ChannelWriteReq{ProjectID: f.projectID, Code: "shop_test", Driver: "external_app", Title: "本机模拟支付", Mode: "sandbox", Enabled: true, Values: map[string]string{"app_base_url": upstream.URL, "shared_secret": secret}}))
	return &shopPayment{Service: svc, secret: secret, engine: engine}
}

// Initiate 在正式交易登记后才允许模拟通知到达。
func (s *shopPayment) Initiate(ctx context.Context, in *paymentcontract.InitiateReq) (*paymentcontract.PaymentAction, error) {
	action, err := s.Service.Initiate(ctx, in)
	if err != nil {
		return nil, err
	}
	if s.delay.Load() {
		return action, nil
	}
	return action, s.report(ctx, in)
}

func (s *shopPayment) report(ctx context.Context, in *paymentcontract.InitiateReq) error {
	data, err := json.Marshal(map[string]any{"project_id": in.ProjectID, "channel_code": in.ChannelCode, "event_type": "paid", "order_no": in.OrderNo, "provider_trade_no": "local-" + in.OrderNo, "currency": in.Currency, "amount_minor": in.AmountMinor})
	if err != nil {
		return err
	}
	req := httptest.NewRequestWithContext(ctx, "POST", "/api/site/payments/external/report", bytes.NewReader(data))
	stamp := strconv.FormatInt(time.Now().Unix(), 10)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-GWP-Timestamp", stamp)
	req.Header.Set("X-GWP-Channel", in.ChannelCode)
	req.Header.Set("X-GWP-Signature", signature(s.secret, stamp, data))
	rec := httptest.NewRecorder()
	s.engine.ServeHTTP(rec, req)
	if rec.Code != 200 || rec.Body.String() != "ok" {
		return fmt.Errorf("支付通知返回 %d: %.150s", rec.Code, rec.Body.String())
	}
	return nil
}

// TestStorefrontPublication 验证正式访问面，显式设置演示时间时可在本机操作同一隔离工程。
func TestStorefrontPublication(t *testing.T) {
	f := newStorefront(t)
	for _, path := range []string{"/shop", "/products/item-1", "/products/item-2"} {
		c := http.Client{Timeout: 10 * time.Second}
		r, err := c.Get(f.url + path)
		shopCheck(t, err)
		data, err := io.ReadAll(r.Body)
		r.Body.Close()
		shopCheck(t, err)
		if !bytes.Contains(data, []byte(`rel="canonical" href="https://shop.example.test`+path+`"`)) {
			t.Fatalf("%s 未指向发布站点的规范地址", path)
		}
		if r.StatusCode != 200 || !bytes.Contains(data, []byte("/api/site/product/")) {
			t.Fatalf("%s: %d %.150s", path, r.StatusCode, data)
		}
	}
	if os.Getenv("GOWP_SHOP_DEMO") == "1" {
		t.Logf("商品中心 %s/shop 后台 %s/admin/dev-login?to=/admin/orders%%3Fproject%%3D%s", f.url, f.url, f.projectID)
		select {
		case <-t.Context().Done():
		case <-time.After(15 * time.Minute):
		}
	}
}

// TestStorefrontBrowser 使用独立访客、后台会话，验证三种视口的真实交互及回执。
func TestStorefrontBrowser(t *testing.T) {
	f := newStorefront(t)
	orders := f.browser(t, nil)
	receipts := map[string]int64{}
	for _, no := range orders {
		receipts[no] = 1234
	}
	if len(receipts) != 3 {
		t.Fatalf("三种视口只得到 %d 个订单", len(receipts))
	}
	f.reconcile(t, receipts, 10)
	var counts struct{ PV, UV, Sessions int }
	shopCheck(t, f.db.Raw("SELECT count(*) AS pv, count(distinct visitor_hash) AS uv, count(distinct session_id) AS sessions FROM page_views WHERE project_id=?", f.projectID).Scan(&counts).Error)
	if counts.PV != 11 || counts.UV != 3 || counts.Sessions != 4 {
		t.Fatalf("访客轨迹与实际操作不符：%+v", counts)
	}
}

// 压测时传入已付款单号，浏览器只读取同一工程后台，不额外产生订单和浏览量。
func (f *storefront) browser(t *testing.T, paid []string) []string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", append([]string{"-B", f.script, f.url, f.projectID, f.first.blue}, paid...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("浏览器失败：%v\n%s", err, stderr.String())
	}
	var result struct {
		Orders  []string `json:"orders"`
		Samples []struct {
			Page  string                `json:"page"`
			Width int64                 `json:"width"`
			Audit browser.QualityReport `json:"audit"`
		} `json:"samples"`
	}
	shopCheck(t, json.Unmarshal(out, &result))
	if len(paid) == 0 && len(result.Samples) != 9 {
		t.Fatalf("商品中心、详情与回执三视口采样不完整：%d", len(result.Samples))
	}
	for _, sample := range result.Samples {
		if sample.Audit.Coverage["content"] == 0 || sample.Audit.Coverage["space"] == 0 {
			t.Errorf("%s %dpx 视觉采样为空", sample.Page, sample.Width)
		}
		sample.Audit.LogQuality(t, sample.Page, sample.Width, "site", fmt.Sprintf("storefront/%s-%d.png", sample.Page, sample.Width))
	}
	return result.Orders
}
