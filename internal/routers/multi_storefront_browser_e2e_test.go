package routers_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"go_wp/internal/middleware/builtin"
	artifactservice "go_wp/internal/module/artifact/service"
	blockservice "go_wp/internal/module/block/service"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	l10nservice "go_wp/internal/module/l10n/service"
	masterdataservice "go_wp/internal/module/masterdata/service"
	pagedto "go_wp/internal/module/page/dto"
	pageenums "go_wp/internal/module/page/enums"
	pageservice "go_wp/internal/module/page/service"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationservice "go_wp/internal/module/presentation/service"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	producthttp "go_wp/internal/module/product/http"
	productservice "go_wp/internal/module/product/service"
	projectdto "go_wp/internal/module/project/dto"
	projectmodel "go_wp/internal/module/project/model"
	projectservice "go_wp/internal/module/project/service"
	publicationservice "go_wp/internal/module/publication/service"
	"go_wp/internal/routers"
	"go_wp/internal/templates"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/l10n"
	"go_wp/pkg/publish"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/public/schema"
	"go_wp/public/test/support"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type browserCatalogFetchResult struct {
	Status int    `json:"status"`
	Body   string `json:"body"`
}

type browserCatalogEnvelope struct {
	Code    int                          `json:"code"`
	Message string                       `json:"message"`
	Data    productdto.PublicCatalogResp `json:"data"`
}

type browserAssetRecord struct {
	Type     string
	URL      string
	Status   int64
	MimeType string
}

type browserLoadFailure struct {
	Type    string
	URL     string
	ErrText string
	Blocked string
}

type browserRuntimeCheck struct {
	ReadyState       string   `json:"readyState"`
	ScriptSrcs       []string `json:"scriptSrcs"`
	StyleHrefs       []string `json:"styleHrefs"`
	LoadedResources  []string `json:"loadedResources"`
	EnhanceSwapBound bool     `json:"enhanceSwapBound"`
	CookieNames      []string `json:"cookieNames"`
	RuntimeScriptOK  bool     `json:"runtimeScriptOk"`
}

type browserTelemetry struct {
	mu           sync.Mutex
	reqURLs      map[network.RequestID]string
	reqTypes     map[network.RequestID]network.ResourceType
	assets       []browserAssetRecord
	failures     []browserLoadFailure
	jsExceptions []string
	consoleErrs  []string
}

func newBrowserTelemetry() *browserTelemetry {
	return &browserTelemetry{
		reqURLs:  make(map[network.RequestID]string),
		reqTypes: make(map[network.RequestID]network.ResourceType),
	}
}

func (bt *browserTelemetry) reset() {
	bt.mu.Lock()
	defer bt.mu.Unlock()
	bt.reqURLs = make(map[network.RequestID]string)
	bt.reqTypes = make(map[network.RequestID]network.ResourceType)
	bt.assets = nil
	bt.failures = nil
	bt.jsExceptions = nil
	bt.consoleErrs = nil
}

func isTrackedAssetType(rt network.ResourceType) bool {
	return rt == network.ResourceTypeScript || rt == network.ResourceTypeStylesheet
}

func isFaviconURL(rawURL string) bool {
	if rawURL == "" {
		return false
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return strings.HasSuffix(strings.ToLower(rawURL), "/favicon.ico")
	}
	return strings.EqualFold(u.Path, "/favicon.ico")
}

func formatConsoleArg(arg *runtime.RemoteObject) string {
	if arg == nil {
		return ""
	}
	if arg.Description != "" {
		return arg.Description
	}
	if len(arg.Value) > 0 {
		return string(arg.Value)
	}
	return arg.Type.String()
}

func (bt *browserTelemetry) snapshot() (assets []browserAssetRecord, failures []browserLoadFailure, jsExceptions []string, consoleErrs []string) {
	bt.mu.Lock()
	defer bt.mu.Unlock()
	assets = append([]browserAssetRecord(nil), bt.assets...)
	failures = append([]browserLoadFailure(nil), bt.failures...)
	jsExceptions = append([]string(nil), bt.jsExceptions...)
	consoleErrs = append([]string(nil), bt.consoleErrs...)
	return assets, failures, jsExceptions, consoleErrs
}

func browserHasProduct(items []productdto.PublicCatalogItemResp, productID string) bool {
	for _, item := range items {
		if item.ID == productID {
			return true
		}
	}
	return false
}

func TestMultiStorefrontBrowserE2E(t *testing.T) {
	const chromePath = "/usr/bin/google-chrome"
	if _, err := os.Stat(chromePath); err != nil {
		t.Fatalf("未找到 Chrome 二进制 %s: %v", chromePath, err)
	}

	artifactRoot := t.TempDir()
	t.Setenv("GO_WP_ARTIFACT_ROOT", artifactRoot)

	ctx := context.Background()
	db := support.NewMigratedPGTestDB(t)

	// 1. 装配真实服务（project / site / hostRegistry / artifact / publication / page / product / presentation）
	projSvc := projectservice.NewService(db)
	registry := projectservice.NewHostRegistry()
	siteSvc := projectservice.NewSiteService(db, registry)
	artifactSvc := artifactservice.NewService(db)
	pubSvc := publicationservice.NewService(db)

	pageSvc := pageservice.NewService(db, artifactSvc, pubSvc, projSvc, nil, nil, nil, nil, pageservice.WithPerformanceAudit(support.MobileAudit))
	pageSvc.Link(pageservice.PageLinkDeps{
		Sites: siteSvc,
	})

	entityReg := core.NewEntitySourceRegistry()
	collectionReg := core.NewCollectionRegistry()
	mdSvc := masterdataservice.NewService(db, projSvc)
	l10nSvc := l10nservice.New(l10nservice.Deps{DB: db, Registry: l10n.NewRegistry()})
	prodSvc := productservice.NewService(db, projSvc, mdSvc, l10nSvc)
	producthttp.RegisterProductSources(entityReg, collectionReg, prodSvc)
	tplSvc := contenttemplateservice.NewService(db, projSvc, entityReg)
	blockSvc := blockservice.NewService(db, projSvc, nil)
	presSvc := presentationservice.NewService(db, tplSvc, entityReg, projSvc, blockSvc, pubSvc, presentationservice.WithPerformanceAudit(support.MobileAudit))
	presSvc.Link(presentationservice.PresentationLinkDeps{
		Collections: collectionReg,
		Sites:       siteSvc,
	})
	prodSvc.Link(productservice.ProductLinkDeps{
		Templates:     tplSvc,
		Presentations: presSvc,
	})
	targetSvc := presentationservice.NewPublishTargetService(db)

	// 2. 创建真实工程、共享皮肤与双站（官网 A showcase / 商城 B commerce，不同皮肤主色）
	proj, err := projSvc.Create(ctx, &projectdto.CreateReq{
		Name:        "双站浏览器E2E工程-" + uuid.NewString()[:6],
		DefaultLang: "zh-CN",
	})
	if err != nil {
		t.Fatalf("create project failed: %v", err)
	}
	// schema.Apply 会通过 defaults.sql 为已建工程补齐默认内容模板（如 product detail）
	if err := schema.Apply(db); err != nil {
		t.Fatalf("schema.Apply failed: %v", err)
	}

	skin, err := projSvc.CreateTheme(ctx, &projectdto.ThemeCreateReq{
		ProjectID: proj.ID,
		Name:      "双站共享皮肤-" + uuid.NewString()[:6],
		Settings:  json.RawMessage(`{"colors":{"primary":"#ffffff"}}`),
	})
	if err != nil {
		t.Fatalf("create skin failed: %v", err)
	}

	suffix := uuid.NewString()[:6]
	domainA := "site-a-" + suffix + ".example"
	domainB := "site-b-" + suffix + ".example"
	colorA := "#1122aa"
	colorB := "#cc3311"

	siteA, err := siteSvc.CreateSite(ctx, &projectdto.SiteCreateReq{
		ProjectID:     proj.ID,
		Code:          "official-a",
		Name:          "官网A",
		PrimaryDomain: domainA,
		ThemeID:       skin.ID,
		DefaultLang:   "zh-CN",
		EnabledLangs:  []string{"zh-CN"},
		Settings:      json.RawMessage(`{"salesMode":"showcase"}`),
	})
	if err != nil {
		t.Fatalf("create site A failed: %v", err)
	}
	siteB, err := siteSvc.CreateSite(ctx, &projectdto.SiteCreateReq{
		ProjectID:     proj.ID,
		Code:          "shop-b",
		Name:          "商城B",
		PrimaryDomain: domainB,
		ThemeID:       skin.ID,
		DefaultLang:   "zh-CN",
		EnabledLangs:  []string{"zh-CN"},
		Settings:      json.RawMessage(`{"salesMode":"commerce"}`),
	})
	if err != nil {
		t.Fatalf("create site B failed: %v", err)
	}

	siteA, err = siteSvc.ApplyAppearance(ctx, &projectdto.SiteAppearanceApplyReq{
		ProjectID:       proj.ID,
		SiteID:          siteA.ID,
		Appearance:      json.RawMessage(fmt.Sprintf(`{"colors":{"primary":%q}}`, colorA)),
		ExpectedVersion: siteA.ConfigVersion,
	})
	if err != nil {
		t.Fatalf("apply appearance on site A failed: %v", err)
	}
	siteB, err = siteSvc.ApplyAppearance(ctx, &projectdto.SiteAppearanceApplyReq{
		ProjectID:       proj.ID,
		SiteID:          siteB.ID,
		Appearance:      json.RawMessage(fmt.Sprintf(`{"colors":{"primary":%q}}`, colorB)),
		ExpectedVersion: siteB.ConfigVersion,
	})
	if err != nil {
		t.Fatalf("apply appearance on site B failed: %v", err)
	}

	if err := siteSvc.ActivateSite(ctx, proj.ID, siteA.ID); err != nil {
		t.Fatalf("activate site A failed: %v", err)
	}
	if err := siteSvc.ActivateSite(ctx, proj.ID, siteB.ID); err != nil {
		t.Fatalf("activate site B failed: %v", err)
	}
	siteModel := projectmodel.NewSiteModel(db)
	now := time.Now().UTC()
	if err := db.Transaction(func(tx *gorm.DB) error {
		if _, err := siteModel.MarkDomainVerifiedTx(ctx, tx, proj.ID, domainA, 1, now); err != nil {
			return err
		}
		_, err := siteModel.MarkDomainVerifiedTx(ctx, tx, proj.ID, domainB, 1, now)
		return err
	}); err != nil {
		t.Fatalf("mark domains verified failed: %v", err)
	}
	bindings, err := projectservice.LoadHostBindings(ctx, db, true)
	if err != nil {
		t.Fatalf("LoadHostBindings failed: %v", err)
	}
	registry.Replace(0, bindings)

	// 3. 双方各自创建 "/" 首页，并走真实 Build + Publish 管线编译激活
	pageA, err := pageSvc.Create(ctx, &pagedto.CreateReq{
		ProjectID:         proj.ID,
		SiteID:            siteA.ID,
		Kind:              pageenums.PageKindHome,
		ContentTargetType: "none",
		DraftPath:         "/",
		DraftDocument:     buildHomeDocJSON("SITE-A-HOME"),
	})
	if err != nil {
		t.Fatalf("create page A failed: %v", err)
	}
	pageB, err := pageSvc.Create(ctx, &pagedto.CreateReq{
		ProjectID:         proj.ID,
		SiteID:            siteB.ID,
		Kind:              pageenums.PageKindHome,
		ContentTargetType: "none",
		DraftPath:         "/",
		DraftDocument:     buildHomeDocJSON("SITE-B-HOME"),
	})
	if err != nil {
		t.Fatalf("create page B failed: %v", err)
	}
	if _, err := pageSvc.Build(ctx, &pagedto.BuildReq{ID: pageA.ID, Lang: "zh-CN"}); err != nil {
		t.Fatalf("build page A failed: %v", err)
	}
	pubA, err := pageSvc.Publish(ctx, &pagedto.PublishReq{ID: pageA.ID, Lang: "zh-CN"})
	if err != nil {
		t.Fatalf("publish page A failed: %v", err)
	}
	if _, err := pageSvc.Build(ctx, &pagedto.BuildReq{ID: pageB.ID, Lang: "zh-CN"}); err != nil {
		t.Fatalf("build page B failed: %v", err)
	}
	pubB, err := pageSvc.Publish(ctx, &pagedto.PublishReq{ID: pageB.ID, Lang: "zh-CN"})
	if err != nil {
		t.Fatalf("publish page B failed: %v", err)
	}
	t.Logf("published homepages: domainA=%s hashA=%s | domainB=%s hashB=%s", domainA, pubA.ActiveHash, domainB, pubB.ActiveHash)

	// 4. 创建共享商品 P，仅投放到商城 B（并发布 B 站详情实例）
	price := 199.0
	slug := "browser-shared-" + suffix
	prod, err := prodSvc.Create(ctx, &productdto.CreateReq{
		ProjectID:    proj.ID,
		Name:         "双站浏览器测试商品",
		Slug:         slug,
		DefaultPrice: &price,
	})
	if err != nil {
		t.Fatalf("create product failed: %v", err)
	}
	if _, err := prodSvc.CreateVariant(ctx, &productdto.CreateVariantReq{
		ProjectID: proj.ID,
		ProductID: prod.ID,
		SKUCode:   slug + "-STD",
		Price:     &price,
	}); err != nil {
		t.Fatalf("create variant failed: %v", err)
	}
	published := productenums.StatusPublished
	if _, err := prodSvc.Update(ctx, &productdto.UpdateReq{
		ID:        prod.ID,
		ProjectID: proj.ID,
		Status:    &published,
	}); err != nil {
		t.Fatalf("publish product status failed: %v", err)
	}
	if _, err := targetSvc.SetTarget(ctx, proj.ID, siteB.ID, "product", prod.ID, true, nil); err != nil {
		t.Fatalf("SetTarget(siteB) failed: %v", err)
	}
	if _, err := presSvc.CreateInstance(ctx, &presentationdto.CreateInstanceReq{
		ProjectID:    proj.ID,
		SiteID:       siteB.ID,
		EntityType:   "product",
		EntityID:     prod.ID,
		URLPath:      "/products/" + slug,
		InstanceRole: "detail",
	}); err != nil {
		t.Fatalf("CreateInstance(siteB) failed: %v", err)
	}

	// 5. 起真实 httptest.NewServer，挂 HostContextMiddleware + SiteResponseFile（首页与 /_assets/{path...}）、
	//    嵌入式 /static/{path...}（不直接暴露整个发布根目录）以及 HostScopeMiddleware + /api/site/product/catalog。
	r := web.New(nil)
	view.InstallOnRouter(r)
	serveSiteFile := func(c *web.Ctx, emptyLogLabel string) {
		file, index := builtin.SiteResponseFile(c, "")
		if file == "" {
			t.Logf("[http] %s %s host=%q file empty (index=%v)", c.Request().Method, emptyLogLabel, c.Request().Host, index)
			c.AbortWithStatus(http.StatusNotFound)
			return
		}
		f, oerr := os.Open(file)
		if oerr != nil {
			t.Logf("[http] %s %s host=%q open %q failed: %v", c.Request().Method, emptyLogLabel, c.Request().Host, file, oerr)
			c.AbortWithStatus(http.StatusInternalServerError)
			return
		}
		defer func() { _ = f.Close() }()
		st, serr := f.Stat()
		if serr != nil || st.IsDir() {
			t.Logf("[http] %s %s host=%q stat %q failed or dir: %v", c.Request().Method, emptyLogLabel, c.Request().Host, file, serr)
			c.AbortWithStatus(http.StatusNotFound)
			return
		}
		c.SetHeader("Content-Type", publish.AssetContentType(filepath.Base(file)))
		http.ServeContent(c.Writer(), c.Request(), filepath.Base(file), st.ModTime(), f)
	}
	r.GET("/", routers.HostContextMiddleware(registry), func(c *web.Ctx) {
		serveSiteFile(c, "/")
	})
	assetChain := []web.Middleware{
		routers.HostContextMiddleware(registry),
		builtin.SiteCacheMiddleware(),
		builtin.PrecompressedAssetMiddleware(""),
	}
	r.Stream().GET("/_assets/{path...}", web.Chain(assetChain, func(c *web.Ctx) {
		serveSiteFile(c, c.Request().URL.Path)
	})...)
	staticFS, err := templates.EmbeddedStaticFS()
	if err != nil {
		t.Fatalf("templates.EmbeddedStaticFS failed: %v", err)
	}
	r.Group("/static").StaticFS("/", staticFS)
	productPublic := producthttp.NewProductPublicHandle(prodSvc)
	r.Group("", routers.HostScopeMiddleware(registry)).JSON().GET("/api/site/product/catalog", productPublic.List)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		t.Logf("[http] %s %s host=%q -> %d (len=%d)", req.Method, req.URL.RequestURI(), req.Host, rec.Code, rec.Body.Len())
		for k, vals := range rec.Header() {
			for _, v := range vals {
				w.Header().Add(k, v)
			}
		}
		w.WriteHeader(rec.Code)
		_, _ = w.Write(rec.Body.Bytes())
	}))
	defer srv.Close()

	srvURL, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("parse httptest server url %q failed: %v", srv.URL, err)
	}
	port := srvURL.Port()
	siteAURL := fmt.Sprintf("http://%s:%s/", domainA, port)
	siteBURL := fmt.Sprintf("http://%s:%s/", domainB, port)
	t.Logf("httptest server=%s siteAURL=%s siteBURL=%s projectID=%s siteA=%s siteB=%s productID=%s",
		srv.URL, siteAURL, siteBURL, proj.ID, siteA.ID, siteB.ID, prod.ID)

	// 6. 启动真实 Chrome（chromedp），通过 --host-resolver-rules 将双域名映射到 127.0.0.1，
	// 并加 --no-proxy-server 防止系统代理拦截自定义域名导致请求未落到 httptest.NewServer。
	resolverRules := fmt.Sprintf("MAP %s 127.0.0.1,MAP %s 127.0.0.1", domainA, domainB)
	allocOpts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.ExecPath(chromePath),
		chromedp.Flag("window-size", "1440,900"),
		chromedp.Flag("host-resolver-rules", resolverRules),
		chromedp.Flag("no-proxy-server", true),
	)
	allocCtx, cancelAlloc := chromedp.NewExecAllocator(context.Background(), allocOpts...)
	defer cancelAlloc()

	browserCtx, cancelBrowser := chromedp.NewContext(allocCtx, chromedp.WithLogf(t.Logf))
	defer cancelBrowser()

	runCtx, cancelRun := context.WithTimeout(browserCtx, 60*time.Second)
	defer cancelRun()

	telemetry := newBrowserTelemetry()
	if err := chromedp.Listen(runCtx, func(ev any) {
		switch e := ev.(type) {
		case *network.EventRequestWillBeSent:
			if e.Request == nil {
				return
			}
			telemetry.mu.Lock()
			telemetry.reqURLs[e.RequestID] = e.Request.URL
			telemetry.reqTypes[e.RequestID] = e.Type
			telemetry.mu.Unlock()
		case *network.EventResponseReceived:
			if e.Response == nil {
				return
			}
			t.Logf("[cdp-resp] type=%s url=%s status=%d mime=%q remoteIP=%s:%d headers=%v",
				e.Type, e.Response.URL, e.Response.Status, e.Response.MimeType, e.Response.RemoteIPAddress, e.Response.RemotePort, e.Response.Headers)
			if isTrackedAssetType(e.Type) && !isFaviconURL(e.Response.URL) {
				telemetry.mu.Lock()
				telemetry.assets = append(telemetry.assets, browserAssetRecord{
					Type:     string(e.Type),
					URL:      e.Response.URL,
					Status:   e.Response.Status,
					MimeType: e.Response.MimeType,
				})
				telemetry.mu.Unlock()
			}
		case *network.EventLoadingFailed:
			telemetry.mu.Lock()
			reqURL := telemetry.reqURLs[e.RequestID]
			reqType := e.Type
			if reqType == "" {
				reqType = telemetry.reqTypes[e.RequestID]
			}
			telemetry.mu.Unlock()
			t.Logf("[cdp-fail] type=%s url=%s err=%s canceled=%v blocked=%s",
				reqType, reqURL, e.ErrorText, e.Canceled, e.BlockedReason)
			if isTrackedAssetType(reqType) && !isFaviconURL(reqURL) {
				telemetry.mu.Lock()
				telemetry.failures = append(telemetry.failures, browserLoadFailure{
					Type:    string(reqType),
					URL:     reqURL,
					ErrText: e.ErrorText,
					Blocked: string(e.BlockedReason),
				})
				telemetry.mu.Unlock()
			}
		case *runtime.EventExceptionThrown:
			if e.ExceptionDetails == nil {
				return
			}
			detail := e.ExceptionDetails.Text
			if e.ExceptionDetails.Exception != nil && e.ExceptionDetails.Exception.Description != "" {
				detail = e.ExceptionDetails.Exception.Description
			}
			msg := fmt.Sprintf("%s (url=%s line=%d col=%d)", detail, e.ExceptionDetails.URL, e.ExceptionDetails.LineNumber, e.ExceptionDetails.ColumnNumber)
			t.Logf("[cdp-exception] %s", msg)
			telemetry.mu.Lock()
			telemetry.jsExceptions = append(telemetry.jsExceptions, msg)
			telemetry.mu.Unlock()
		case *runtime.EventConsoleAPICalled:
			if e.Type != runtime.ConsoleAPICalledTypeError {
				return
			}
			parts := make([]string, 0, len(e.Args))
			for _, arg := range e.Args {
				parts = append(parts, formatConsoleArg(arg))
			}
			msg := strings.Join(parts, " ")
			t.Logf("[cdp-console-error] %s", msg)
			telemetry.mu.Lock()
			telemetry.consoleErrs = append(telemetry.consoleErrs, msg)
			telemetry.mu.Unlock()
		}
	}); err != nil {
		t.Fatalf("chromedp.Listen failed: %v", err)
	}
	if _, err := chromedp.Call(runCtx, network.Enable, network.EnableParams{}); err != nil {
		t.Fatalf("network.Enable failed: %v", err)
	}
	if _, err := chromedp.Call(runCtx, runtime.Enable, cdp.Empty{}); err != nil {
		t.Fatalf("runtime.Enable failed: %v", err)
	}

	fetchCatalogInBrowser := func(targetURL string) browserCatalogEnvelope {
		t.Helper()
		expr := fmt.Sprintf(`fetch(%q, { credentials: "same-origin" }).then(async r => ({ status: r.status, body: await r.text() }))`, targetURL)
		res, ferr := chromedp.Run(runCtx, chromedp.Evaluate[browserCatalogFetchResult](expr, chromedp.EvalAwaitPromise))
		if ferr != nil {
			t.Fatalf("browser fetch %s failed: %v", targetURL, ferr)
		}
		if res.Status != http.StatusOK {
			t.Fatalf("browser fetch %s expected HTTP 200, got %d body=%s", targetURL, res.Status, res.Body)
		}
		var env browserCatalogEnvelope
		if uerr := json.Unmarshal([]byte(res.Body), &env); uerr != nil {
			t.Fatalf("unmarshal catalog response from %s failed: %v body=%s", targetURL, uerr, res.Body)
		}
		if env.Code != http.StatusOK {
			t.Fatalf("catalog response from %s expected code=200, got code=%d message=%q body=%s", targetURL, env.Code, env.Message, res.Body)
		}
		return env
	}

	assertSiteInBrowser := func(label, pageURL, expectedHost, wantMarker, forbidMarker, wantColor, forbidColor string, expectProduct bool) {
		t.Helper()
		telemetry.reset()
		if err := chromedp.Do(runCtx, chromedp.Navigate(pageURL), chromedp.WaitReady(chromedp.CSS("body"))); err != nil {
			t.Fatalf("[%s] navigate %s failed: %v", label, pageURL, err)
		}
		// 等待 load 完成，确保 defer 脚本与样式表全部加载并执行完毕。
		deadline := time.Now().Add(10 * time.Second)
		for {
			ready, rerr := chromedp.Run(runCtx, chromedp.Evaluate[bool](`document.readyState === "complete"`))
			if rerr != nil {
				t.Fatalf("[%s] wait document.readyState complete failed: %v", label, rerr)
			}
			if ready {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("[%s] timed out waiting for document.readyState === complete", label)
			}
			if serr := chromedp.Do(runCtx, chromedp.Sleep(25*time.Millisecond)); serr != nil {
				t.Fatalf("[%s] sleep while waiting load failed: %v", label, serr)
			}
		}

		// 检查运行时 JS/CSS DOM 状态与脚本执行证据。
		rtCheck, err := chromedp.Run(runCtx, chromedp.Evaluate[browserRuntimeCheck](`(() => {
			const scriptSrcs = Array.from(document.scripts).map(s => s.getAttribute('src') || '').filter(Boolean);
			const styleHrefs = Array.from(document.querySelectorAll('link[rel="stylesheet"]')).map(l => l.getAttribute('href') || '').filter(Boolean);
			const loadedResources = performance.getEntriesByType('resource').map(e => e.name);
			const runtimeScriptOk = loadedResources.some(name => name.includes('/_assets/js/runtime-'));
			const cookieNames = document.cookie
				? document.cookie.split(';').map(part => part.trim().split('=')[0]).filter(Boolean)
				: [];
			return {
				readyState: document.readyState,
				scriptSrcs,
				styleHrefs,
				loadedResources,
				enhanceSwapBound: document.documentElement.dataset.skyEnhanceSwapBound === '1',
				cookieNames,
				runtimeScriptOk,
			};
		})()`))
		if err != nil {
			t.Fatalf("[%s] inspect runtime state failed: %v", label, err)
		}
		t.Logf("[%s] runtime readyState=%s scriptSrcs=%v styleHrefs=%v runtimeScriptOk=%v enhanceSwapBound=%v cookies=%v",
			label, rtCheck.ReadyState, rtCheck.ScriptSrcs, rtCheck.StyleHrefs, rtCheck.RuntimeScriptOK, rtCheck.EnhanceSwapBound, rtCheck.CookieNames)
		hasRuntimeTag := false
		for _, src := range rtCheck.ScriptSrcs {
			if strings.Contains(src, "/_assets/js/runtime-") {
				hasRuntimeTag = true
				break
			}
		}
		if !hasRuntimeTag {
			t.Fatalf("[%s] expected document.scripts to include /_assets/js/runtime-*, got %v", label, rtCheck.ScriptSrcs)
		}
		if !rtCheck.RuntimeScriptOK {
			t.Fatalf("[%s] expected performance resource entries to confirm /_assets/js/runtime-* loaded, got %v", label, rtCheck.LoadedResources)
		}
		cookieSet := make(map[string]bool, len(rtCheck.CookieNames))
		for _, name := range rtCheck.CookieNames {
			cookieSet[name] = true
		}
		for _, wantCookie := range []string{"gw_sess", "gw_vis", "gw_first", "gw_trail"} {
			if !cookieSet[wantCookie] {
				t.Fatalf("[%s] expected runtime-*.js (track.js) execution to set cookie %q, got %v", label, wantCookie, rtCheck.CookieNames)
			}
		}

		// 校验所有 Script / Stylesheet 网络响应（排除 favicon.ico）：严格 HTTP 200、正确 MIME、零加载失败、零 JS 异常、零 console.error。
		assets, failures, jsExceptions, consoleErrs := telemetry.snapshot()
		t.Logf("[%s] asset summary: count=%d failures=%d jsExceptions=%d consoleErrors=%d",
			label, len(assets), len(failures), len(jsExceptions), len(consoleErrs))
		sawRuntimeAssetResp := false
		for _, a := range assets {
			t.Logf("[%s] asset type=%s status=%d mime=%q url=%s", label, a.Type, a.Status, a.MimeType, a.URL)
			if a.Status != http.StatusOK {
				t.Fatalf("[%s] asset %s (%s) expected HTTP 200, got %d (mime=%q)", label, a.URL, a.Type, a.Status, a.MimeType)
			}
			lowerMime := strings.ToLower(a.MimeType)
			if a.Type == string(network.ResourceTypeScript) {
				if !strings.Contains(lowerMime, "javascript") {
					t.Fatalf("[%s] script asset %s expected JavaScript MIME type, got %q", label, a.URL, a.MimeType)
				}
				if strings.Contains(a.URL, "/_assets/js/runtime-") {
					sawRuntimeAssetResp = true
				}
			}
			if a.Type == string(network.ResourceTypeStylesheet) && !strings.Contains(lowerMime, "css") {
				t.Fatalf("[%s] stylesheet asset %s expected CSS MIME type, got %q", label, a.URL, a.MimeType)
			}
		}
		if !sawRuntimeAssetResp {
			t.Fatalf("[%s] expected CDP network response for /_assets/js/runtime-*.js, got %+v", label, assets)
		}
		if len(failures) > 0 {
			t.Fatalf("[%s] unexpected Script/Stylesheet loading failures: %+v", label, failures)
		}
		if len(jsExceptions) > 0 {
			t.Fatalf("[%s] unexpected uncaught JS exceptions: %v", label, jsExceptions)
		}
		if len(consoleErrs) > 0 {
			t.Fatalf("[%s] unexpected console.error calls: %v", label, consoleErrs)
		}

		gotHost, err := chromedp.Run(runCtx, chromedp.Evaluate[string](`window.location.hostname`))
		if err != nil {
			t.Fatalf("[%s] read location.hostname failed: %v", label, err)
		}
		if gotHost != expectedHost {
			t.Fatalf("[%s] location.hostname expected %q, got %q", label, expectedHost, gotHost)
		}
		bodyText, err := chromedp.Run(runCtx, chromedp.Evaluate[string](`document.body.innerText`))
		if err != nil {
			t.Fatalf("[%s] read document.body.innerText failed: %v", label, err)
		}
		if !strings.Contains(bodyText, wantMarker) || strings.Contains(bodyText, forbidMarker) {
			t.Fatalf("[%s] body text mismatch: want=%q forbid=%q got=%q", label, wantMarker, forbidMarker, bodyText)
		}
		outerHTML, err := chromedp.Run(runCtx, chromedp.Evaluate[string](`document.documentElement.outerHTML`))
		if err != nil {
			t.Fatalf("[%s] read outerHTML failed: %v", label, err)
		}
		lowerHTML := strings.ToLower(outerHTML)
		if !strings.Contains(lowerHTML, wantColor) || strings.Contains(lowerHTML, forbidColor) {
			t.Fatalf("[%s] primary color mismatch in HTML: want=%s forbid=%s htmlLen=%d", label, wantColor, forbidColor, len(outerHTML))
		}
		computedPrimary, err := chromedp.Run(runCtx, chromedp.Evaluate[string](`getComputedStyle(document.documentElement).getPropertyValue('--sky-c-primary').trim()`))
		if err != nil {
			t.Fatalf("[%s] read computed --sky-c-primary failed: %v", label, err)
		}
		if strings.ToLower(computedPrimary) != wantColor {
			t.Fatalf("[%s] computed --sky-c-primary expected %q, got %q", label, wantColor, computedPrimary)
		}
		t.Logf("[%s] host=%s text=%q computed(--sky-c-primary)=%q", label, gotHost, strings.TrimSpace(bodyText), computedPrimary)

		catalogPath := fmt.Sprintf("/api/site/product/catalog?projectId=%s&lang=zh-CN&page=1&pageSize=20", url.QueryEscape(proj.ID))
		env := fetchCatalogInBrowser(catalogPath)
		found := browserHasProduct(env.Data.Items, prod.ID)
		t.Logf("[%s] browser fetch %s -> total=%d containsProduct=%v", label, catalogPath, env.Data.Total, found)
		if found != expectProduct {
			t.Fatalf("[%s] catalog visibility mismatch for product %s: want=%v got=%v items=%+v", label, prod.ID, expectProduct, found, env.Data.Items)
		}

		// 在官网 A 上额外尝试伪造 siteId=siteB，验证 HostScopeMiddleware 以可信 Host 归属覆盖查询参数
		if !expectProduct {
			spoofPath := fmt.Sprintf("/api/site/product/catalog?projectId=%s&siteId=%s&lang=zh-CN&page=1&pageSize=20", url.QueryEscape(proj.ID), url.QueryEscape(siteB.ID))
			spoofEnv := fetchCatalogInBrowser(spoofPath)
			spoofFound := browserHasProduct(spoofEnv.Data.Items, prod.ID)
			t.Logf("[%s] browser spoof fetch %s -> total=%d containsProduct=%v", label, spoofPath, spoofEnv.Data.Total, spoofFound)
			if spoofFound {
				t.Fatalf("[%s] spoofed siteId=%s MUST NOT leak product %s via HostScopeMiddleware", label, siteB.ID, prod.ID)
			}
		}

		// 再次确认 fetch 期间没有产生 JS 异常或 console.error。
		_, postFailures, postExceptions, postConsoleErrs := telemetry.snapshot()
		if len(postFailures) > 0 || len(postExceptions) > 0 || len(postConsoleErrs) > 0 {
			t.Fatalf("[%s] post-fetch browser errors: failures=%+v jsExceptions=%v consoleErrors=%v",
				label, postFailures, postExceptions, postConsoleErrs)
		}
	}

	assertSiteInBrowser("SiteA-showcase", siteAURL, domainA, "SITE-A-HOME", "SITE-B-HOME", colorA, colorB, false)
	assertSiteInBrowser("SiteB-commerce", siteBURL, domainB, "SITE-B-HOME", "SITE-A-HOME", colorB, colorA, true)

	// 校验 /_assets/{path...} 经 builtin.SiteResponseFile 只公开内容寻址原文件，不暴露预压缩伴生文件或发布根目录。
	for _, probePath := range []string{
		"/_assets/js/nonexistent.js.gz",
		"/_assets/../active/index/manifest.json",
		"/_assets/../../artifacts/manifest.json",
	} {
		req, rerr := http.NewRequest(http.MethodGet, srv.URL+probePath, nil)
		if rerr != nil {
			t.Fatalf("build probe request %s failed: %v", probePath, rerr)
		}
		req.Host = domainA + ":" + port
		resp, derr := http.DefaultClient.Do(req)
		if derr != nil {
			t.Fatalf("probe request %s failed: %v", probePath, derr)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("probe %s expected HTTP 404, got %d", probePath, resp.StatusCode)
		}
	}
}
