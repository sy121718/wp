package feature

import (
	"bytes"
	"context"
	"fmt"
	"go_wp/internal/builder/extensions/presets"
	artifactservice "go_wp/internal/module/artifact/service"
	blockservice "go_wp/internal/module/block/service"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	orderdto "go_wp/internal/module/order/dto"
	orderhttp "go_wp/internal/module/order/http"
	pagedto "go_wp/internal/module/page/dto"
	pageservice "go_wp/internal/module/page/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	pubservice "go_wp/internal/module/publication/service"
	userhttp "go_wp/internal/module/user/http"
	"go_wp/internal/routers"
	"go_wp/internal/templates"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/jsonx"
	"go_wp/pkg/platform"
	"go_wp/pkg/publish"
	"go_wp/pkg/view"
	"go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// TestPublishedOrderReturnBrowser 从真实激活页提交，回读同一访客的 PG 退货记录；不连接支付和邮件服务。
func TestPublishedOrderReturnBrowser(t *testing.T) {
	if os.Getenv("GOWP_ORDER_BROWSER") != "1" {
		t.Skip("设置 GOWP_ORDER_BROWSER=1，使用本机 Chromium 与测试 Redis 运行")
	}
	t.Setenv("GOWP_REQUIRE_PG", "1")
	t.Setenv("WP_TEST_TPL_CLEANUP", "0")
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	f := newOrderFixture(t)
	if err := support.SetupRedisForTest(t); err != nil {
		t.Fatal(err)
	}
	_, variant := f.addProduct(t, "订单浏览器商品", 23.45, 10)
	const email = "order-browser@example.invalid"
	_, spare := f.addProduct(t, "保留商品", 10, 3)
	// 只移动临时克隆库的序列，模拟不能由 JS Number 精确表达的标识符。
	const unsafeID = 9007199254740993
	if err := f.db.Exec(`SELECT setval('public.orders_id_seq', ?, false), setval('public.order_items_id_seq', ?, false)`, unsafeID, unsafeID).Error; err != nil {
		t.Fatal(err)
	}
	orderID, userID, itemIDs := f.paidOrderWithLines(t, email, []orderLine{{variant, 3}, {spare, 1}})
	itemID := itemIDs[variant]
	const otherEmail = "neighbor@example.invalid"
	otherID, _, _ := f.paidOrder(t, otherEmail, variant, 1)
	if orderID != unsafeID || itemID <= 1<<53 {
		t.Fatalf("未建出大整数 ID 夹具：订单 %d，明细 %d", orderID, itemID)
	}
	in := map[string]string{"order": fmt.Sprint(orderID), "item": fmt.Sprint(itemID), "otherOrder": fmt.Sprint(otherID)}
	for _, mail := range f.mail.calls {
		if mail.TemplateKey != "guest_account" {
			continue
		}
		switch mail.To {
		case email:
			in["account"], in["password"] = fmt.Sprint(mail.Vars["username"]), fmt.Sprint(mail.Vars["password"])
		case otherEmail:
			in["otherAccount"], in["otherPassword"] = fmt.Sprint(mail.Vars["username"]), fmt.Sprint(mail.Vars["password"])
		}
	}

	const host = "orders.example.test"
	siteID := support.ActivateBrowserSite(t, f.db, f.projectID, host)
	for _, id := range []uint64{orderID, otherID} {
		if err := f.patchOrder(t.Context(), id, map[string]any{"source_site_id": siteID}); err != nil {
			t.Fatal(err)
		}
	}
	// 同一访客另一站订单和无来源历史不进入已发布本站列表。
	otherSite, err := projectservice.NewSiteService(f.db, nil).CreateSite(t.Context(), &projectdto.SiteCreateReq{ProjectID: f.projectID, Code: "other", Name: "其他站", PrimaryDomain: "orders-other.example.test", DefaultLang: "zh-CN", EnabledLangs: []string{"zh-CN"}})
	if err != nil {
		t.Fatal(err)
	}
	foreignSiteOrder, _, _ := f.paidOrder(t, email, variant, 1)
	if err := f.patchOrder(t.Context(), foreignSiteOrder, map[string]any{"source_site_id": otherSite.ID}); err != nil {
		t.Fatal(err)
	}
	history, _, _ := f.paidOrder(t, email, variant, 1)
	if err := f.patchOrder(t.Context(), history, map[string]any{"source_site_id": nil}); err != nil {
		t.Fatal(err)
	}
	sites := projectservice.NewSiteService(f.db, nil)
	registry := projectservice.NewHostRegistry()
	bindings, err := projectservice.LoadHostBindings(t.Context(), f.db, false)
	if err != nil || !registry.Replace(1, bindings) {
		t.Fatalf("加载站点域名失败：%v", err)
	}
	root, err := publish.SpaceRoot(publish.ActiveRoot(), siteID)
	if err != nil {
		t.Fatal(err)
	}
	r := web.New(nil)
	view.InstallOnRouter(r)
	r.Static(publish.RuntimeAssetURLDir, filepath.Join(publish.SharedAssetRoot(), publish.RuntimeAssetURLDir))
	r.Use(routers.HostContextMiddleware(registry))
	jet.InstallRenderScope()
	r.SetRenderer(templates.NewJetHTMLRender("", false))
	r.Use(view.FailureMiddleware(view.RenderFailure), func(c *web.Ctx) { jet.AttachScope(c); c.Next() })
	p := &platform.Platform{Router: r, API: r.Group("/api")}
	users := &userhttp.UserModule{Service: f.users, Deps: userhttp.UserDeps{Platform: p}}
	if err := users.Setup(); err != nil {
		t.Fatal(err)
	}
	(&orderhttp.OrderModule{Service: f.orders, Deps: orderhttp.OrderDeps{Platform: p, PublicMiddleware: []web.Middleware{userhttp.VisitorIdentityMiddleware(f.users), userhttp.VisitorCSRFMiddleware()}}}).Setup()

	pages := pageservice.NewService(f.db, artifactservice.NewService(f.db), pubservice.NewService(f.db), f.projects, blockservice.NewService(f.db, f.projects, nil), nil, nil, nil, pageservice.WithPerformanceAudit(support.MobileAudit))
	pages.Link(pageservice.PageLinkDeps{Sites: sites})
	pages.SetTemplateExistencePort(contenttemplateservice.NewService(f.db, f.projects, core.NewEntitySourceRegistry()))
	orderDoc, err := (presets.BusinessPresetRegistry{}).ResolvePreset(t.Context(), "commerce.orders", 1)
	if err != nil {
		t.Fatal(err)
	}
	const plainDoc = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"title","type":"core.heading","props":{"text":"普通页面"}}]}`
	for path, doc := range map[string]string{"/orders": string(orderDoc), "/plain": plainDoc} {
		kind := "home"
		if path == "/plain" {
			kind = "archive"
		}
		page, err := pages.Create(t.Context(), &pagedto.CreateReq{ProjectID: f.projectID, SiteID: siteID, Kind: kind, ContentTargetType: "none", DraftPath: path, DraftDocument: []byte(doc)})
		if err != nil {
			t.Fatal(err)
		}
		built, err := pages.Build(t.Context(), &pagedto.BuildReq{ID: page.ID, Lang: "zh-CN"})
		if err != nil {
			t.Fatal(err)
		}
		active, err := pages.Publish(t.Context(), &pagedto.PublishReq{ID: page.ID, Lang: "zh-CN"})
		if err != nil || active.ActiveHash != built.StagedHash {
			t.Fatalf("%s 未激活刚构建的产物：%v", path, err)
		}
		store := &publish.LocalStore{Root: publish.DefaultArtifactRoot()}
		artifact, err := store.GetArtifact(publish.ArtifactLocator(active.ActiveHash))
		if err != nil {
			t.Fatal(err)
		}
		entry, ok := publish.ResolveActiveEntry(root, artifact.CanonicalPath)
		if !ok {
			t.Fatalf("%s 未解析到访问面的激活文件", artifact.CanonicalPath)
		}
		in[path] = artifact.CanonicalPath
		r.StaticFile(artifact.CanonicalPath, filepath.Join(root, entry, "index.html"))
	}
	preview, err := pages.CompilePreview(t.Context(), []byte(orderDoc), f.projectID, in["/orders"], "zh-CN", false)
	if err != nil {
		t.Fatal(err)
	}
	r.GET("/preview", func(c *web.Ctx) { c.Bytes(http.StatusOK, "text/html; charset=utf-8", preview) })
	server := support.NewBrowserSiteServer(t, r, host)
	in["origin"] = server.URL
	input, err := jsonx.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 75*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "testdata/published_order.py")
	cmd.Stdin = bytes.NewReader(input)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("浏览器验收失败：%v\n%s", err, out)
	} else {
		t.Logf("%s", out)
	}
	got, err := f.orders.ListVisitorReturns(t.Context(), &orderdto.VisitorReturnListReq{ProjectID: f.projectID, SiteID: siteID, UserID: userID, OrderID: orderID})
	if err != nil || got.Total != 1 || len(got.List) != 1 || len(got.List[0].Items) != 1 || got.List[0].Items[0].OrderItemID != itemID || got.List[0].Items[0].Quantity != 2 || got.List[0].RefundAmount != 4690 {
		t.Fatalf("本人的两件退货与服务退款金额必须只落一次：%+v，%v", got, err)
	}
}
