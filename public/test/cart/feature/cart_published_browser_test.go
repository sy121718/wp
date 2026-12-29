package feature

import (
	"bytes"
	"context"
	"crypto/rand"
	commerceport "go_wp/internal/builder/commerceport"
	"go_wp/pkg/web"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fmt"
	"go_wp/internal/builder/publish"
	"go_wp/internal/middleware/builtin"
	blockservice "go_wp/internal/module/block/service"
	carthttp "go_wp/internal/module/cart/http"
	templatedto "go_wp/internal/module/contenttemplate/dto"
	templateservice "go_wp/internal/module/contenttemplate/service"
	funneldto "go_wp/internal/module/funnel/dto"
	funnelservice "go_wp/internal/module/funnel/service"
	inventorydto "go_wp/internal/module/inventory/dto"
	orderdto "go_wp/internal/module/order/dto"
	paymentcontract "go_wp/internal/module/payment/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationservice "go_wp/internal/module/presentation/service"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	producthttp "go_wp/internal/module/product/http"
	productservice "go_wp/internal/module/product/service"
	projectcontract "go_wp/internal/module/project/contract"
	projectservice "go_wp/internal/module/project/service"
	pubservice "go_wp/internal/module/publication/service"
	subscriptiondto "go_wp/internal/module/subscription/dto"
	subscriptionservice "go_wp/internal/module/subscription/service"
	userdto "go_wp/internal/module/user/dto"
	userhttp "go_wp/internal/module/user/http"
	"go_wp/internal/routers"
	"go_wp/internal/templates"
	"go_wp/pkg/auth"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/builder/source"
	"go_wp/pkg/cache"
	"go_wp/pkg/database"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/platform"
	"go_wp/pkg/publish"
	"go_wp/pkg/response"
	"go_wp/pkg/view"
	"go_wp/public/test/support"
	"net"
	"strconv"
	"sync/atomic"
)

// TestPublishedCartBrowser 使用克隆库、站内会话、可激活的本地产物和不出网的支付/邮件夹具。
func startCartBrowserRedis(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	redis := exec.Command("redis-server", "--bind", "127.0.0.1", "--port", strconv.Itoa(port), "--save", "", "--appendonly", "no", "--dir", t.TempDir())
	if err = redis.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = redis.Process.Kill(); _ = redis.Wait() })
	address := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	deadline := time.Now().Add(5 * time.Second)
	for {
		conn, e := net.DialTimeout("tcp", address, 100*time.Millisecond)
		if e == nil {
			_ = conn.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatal(e)
		}
		time.Sleep(20 * time.Millisecond)
	}
	return address
}

func TestPublishedCartBrowser(t *testing.T) {
	if os.Getenv("GOWP_CART_BROWSER") != "1" {
		t.Skip("设置 GOWP_CART_BROWSER=1 运行本机 Chromium 购物车验收")
	}
	if err := logger.Init(logger.Config{BaseDir: "/tmp/gowp-cart-browser-logs", Level: "debug"}); err != nil {
		t.Fatal(err)
	}
	if err := cache.Init(cache.Config{Addrs: []string{startCartBrowserRedis(t)}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cache.Close() })
	if err := auth.Init(auth.Config{SessionSecret: rand.Text() + rand.Text()}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = auth.Close() })
	for _, tc := range []struct {
		name string
		pay  paymentcontract.CheckoutPort
		paid bool
	}{
		{"bank-transfer", offlineGateway{}, false}, {"pending", failingGateway{}, false}, {"free", failingGateway{}, true}, {"no-channel", failingGateway{}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			payments := &browserPaymentCounter{port: tc.pay}
			f := newCartFixtureWithGateway(t, payments)
			t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
			const domain = "cart-browser.example.test"
			siteID := support.ActivateBrowserSite(t, f.db, f.projectID, domain)
			f.enableCommerce(t, siteID)
			registry := projectservice.NewHostRegistry()
			if err := registry.Reload(t.Context(), func(ctx context.Context) (map[string]projectcontract.HostBinding, error) {
				return projectservice.LoadHostBindings(ctx, f.db, false)
			}); err != nil {
				t.Fatal(err)
			}
			current, other := cartBrowserProducts(t, f, "浏览器购物车商品", "对照商品")
			bundle := browserBundleProduct(t, f, current)
			expectedTotal := int64(2468)
			if tc.name == "bank-transfer" || tc.name == "free" {
				discount := int64(25)
				if tc.name == "free" {
					discount = 100
				}
				if _, err := f.orders.CreateCoupon(t.Context(), &orderdto.CouponSaveReq{ProjectID: f.projectID, Code: "VISITOR-QUOTE25", Name: "访客核价优惠", DiscountType: "percent", DiscountValue: discount, Status: 1, AutoApply: true, CouponEligibility: orderdto.CouponEligibility{ProductIDs: []string{current.id}, VariantIDs: []string{current.blue}, MinimumQuantity: 2, AllowedEmails: []string{"qa@example.invalid"}}}); err != nil {
					t.Fatal(err)
				}
				expectedTotal = 1851
				if tc.name == "free" {
					expectedTotal = 0
				} else {
					if err := f.orders.SaveDiscountRule(t.Context(), &orderdto.DiscountRuleResp{ProjectID: f.projectID, Name: "银行转账立减", Priority: 1, Status: 1, Enabled: true, Stackable: true, Conditions: []orderdto.DiscountRuleConditionReq{{Kind: "payment_method", Values: []string{"bacs"}}}, Actions: []orderdto.DiscountRuleActionReq{{Kind: "fixed", Value: 100}}}); err != nil {
						t.Fatal(err)
					}
					expectedTotal = 1751
				}
			}

			publishBrowserProducts(t, f, siteID, current.id, other.id, bundle.id)
			engine := web.New(nil)
			view.InstallOnRouter(engine)
			engine.SetRenderer(templates.NewJetHTMLRender("", false))
			engine.Use(routers.HostContextMiddleware(registry), view.FailureMiddleware(view.RenderFailure), templates.FailedRenderMiddleware(func(c *web.Ctx, err error) { t.Logf("模板错误：%v", err); view.FailScene(c, "template", err) }), func(c *web.Ctx) { view.AttachScope(c); c.Next() })
			app := &platform.Platform{Router: engine}
			core := app
			// 访客先由生产会话路由签发 cookie 与令牌，后续读写沿用同一个用户服务。
			users := &userhttp.UserModule{Service: f.users, Deps: userhttp.UserDeps{Platform: core}}
			if err := users.Setup(); err != nil {
				t.Fatal(err)
			}
			mod := &carthttp.CartModule{
				Service: f.cart,
				Deps: carthttp.CartDeps{
					Features: f.projects, SavedLists: f.users, Product: f.products,
					Platform: core,
					PublicMiddleware: []web.Middleware{
						userhttp.VisitorIdentityMiddleware(users.Service),
						userhttp.VisitorCSRFMiddleware(),
					},
				},
			}
			mod.Setup()
			engine.GET("/api/site/checkout/payment-methods", func(c *web.Ctx) {
				if tc.name == "no-channel" {
					response.Success(c, []paymentcontract.AvailableChannel{})
					return
				}
				response.Success(c, []paymentcontract.AvailableChannel{{Code: "bacs", Title: "银行转账"}})
			})
			// 仅本隔离测试可用的配置变更入口：仍调用真实商品服务，用于浏览期间状态漂移。
			engine.POST("/__test/product-state/{state}", func(c *web.Ctx) {
				var err error
				switch c.Param("state") {
				case "minimum":
					err = f.products.SavePurchaseRule(c.Context(), &productdto.PurchaseRuleSaveReq{ProjectID: f.projectID, ProductID: current.id, MinimumQuantity: 3, Kind: "fixed"})
				case "draft":
					err = f.products.UpdateStatus(c.Context(), &productdto.ProductStatusReq{ProjectID: f.projectID, ID: current.id, Status: "draft"})
				case "restore":
					err = f.products.SavePurchaseRule(c.Context(), &productdto.PurchaseRuleSaveReq{ProjectID: f.projectID, ProductID: current.id, MinimumQuantity: 1, Kind: "fixed", Delete: true})
					if err == nil {
						err = f.products.UpdateStatus(c.Context(), &productdto.ProductStatusReq{ProjectID: f.projectID, ID: current.id, Status: "published"})
					}
				default:
					c.AbortWithStatus(400)
					return
				}
				if err != nil {
					t.Errorf("隔离配置变更失败: %v", err)
					c.AbortWithStatus(500)
					return
				}
				c.AbortWithStatus(204)
			})
			engine.GET("/__test/checkout-facts", func(c *web.Ctx) {
				orders, err := f.orders.ListOrders(c.Context(), &orderdto.ListOrderReq{ProjectID: f.projectID, Limit: 10})
				if err != nil {
					t.Error(err)
					c.AbortWithStatus(500)
					return
				}
				stock, err := f.inventory.GetStock(c.Context(), &inventorydto.GetStockReq{ProjectID: f.projectID, VariantID: current.blue, WarehouseID: f.warehouse})
				if err != nil {
					t.Error(err)
					c.AbortWithStatus(500)
					return
				}
				response.Success(c, map[string]any{"orders": orders.Total, "reserved": stock.ReservedQuantity, "payments": payments.calls.Load()})
			})
			product := producthttp.NewProductPublicHandle(f.products, f.products, f.products)
			engine.GET("/api/site/product/variants", product.Variants).JSON()
			engine.GET("/api/site/product/purchase-options", product.PurchaseOptions).Fragment("site/product_purchase_options.html")
			staticFS, err := templates.EmbeddedStaticFS()
			if err != nil {
				t.Fatal(err)
			}
			engine.Group("/static").StaticFS("/", staticFS)
			engine.Stream().GET("/_assets/{path...}", func(c *web.Ctx) {
				file, _ := builtin.SiteResponseFile(c, "")
				if file == "" {
					c.AbortWithStatus(404)
					return
				}
				c.SetHeader("Content-Type", publish.AssetContentType(filepath.Base(file)))
				c.File(file)
			})
			publishCartBrowserPage(t, f, siteID, current.id, other.id, "/shop", engine)
			publishCartBrowserPage(t, f, siteID, bundle.id, other.id, "/bundle", engine)
			if err := engine.Group("/api/site").BindViews(); err != nil {
				t.Fatal(err)
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { r.Host = domain; engine.ServeHTTP(w, r) }))
			t.Cleanup(server.Close)
			ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
			defer cancel()
			if tc.name == "bank-transfer" {
				runRecentBrowser(t, server.URL)
				runSavedBrowser(t, f, server.URL, current)
			}
			cmd := exec.CommandContext(ctx, "python3", "testdata/cart_browser.py", server.URL, tc.name, current.blue, current.red, other.blue)
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("Chromium 验收失败：%v\n%s", err, stderr.String())
			}
			var seen struct {
				OrderNo, Amount                 string
				Paid                            bool
				CheckoutWrites, PreviewRequests int
			}
			if err := json.Unmarshal(out, &seen); err != nil {
				t.Fatalf("读取浏览器结果：%v", err)
			}
			orders, err := f.orders.ListOrders(ctx, &orderdto.ListOrderReq{ProjectID: f.projectID, Limit: 10})
			if tc.name != "no-channel" && (err != nil || orders.Total != 1 || len(orders.List) != 1) {
				t.Fatalf("实际应只建一单: %+v %v", orders, err)
			}
			if tc.name == "no-channel" {
				if err != nil || orders.Total != 0 || payments.calls.Load() != 0 || f.reservedOf(t, current.blue) != 0 {
					t.Fatalf("无渠道仍产生写入: %+v %v", orders, err)
				}
				return
			}
			order := orders.List[0]
			detail, err := f.orders.GetOrder(ctx, &orderdto.GetOrderReq{ProjectID: f.projectID, OrderID: order.ID})
			if err != nil || len(detail.Items) != 1 || detail.Items[0].VariantID != current.blue || detail.Items[0].Quantity != 2 {
				t.Fatalf("下单 SKU 不等于所选蓝色 L：%v", err)
			}
			if seen.OrderNo != order.OrderNo || order.Total != expectedTotal || !strings.HasSuffix(seen.Amount, fmt.Sprintf("%d.%02d", expectedTotal/100, expectedTotal%100)) || seen.Paid != (order.PaidAt != nil) || seen.Paid != tc.paid || seen.CheckoutWrites != 1 || seen.PreviewRequests != 0 {
				t.Fatalf("浏览器订单回执与已记账事实不一致：%+v；实际 %s/%d/%s", seen, order.OrderNo, order.Total, order.Status)
			}
			t.Logf("真实 Chromium：%s，订单金额 %s，订单回执与 PG 一致；结算成功请求 %d，预览业务请求 %d", tc.name, seen.Amount, seen.CheckoutWrites, seen.PreviewRequests)
		})
	}
}

type browserProduct struct{ id, blue, red string }

// 两款商品共用维度键与文案，但真实 SKU ID 不同；蓝 M/红 L 都不存在。
func cartBrowserProducts(t *testing.T, f *cartFixture, first, second string) (browserProduct, browserProduct) {
	t.Helper()
	ctx := t.Context()
	var attrs []string
	for _, def := range []productdto.CreateAttributeReq{
		{ProjectID: f.projectID, Key: "color", Name: "颜色", Values: []productdto.AttributeValueReq{{Key: "blue", Label: "蓝"}, {Key: "red", Label: "红"}}},
		{ProjectID: f.projectID, Key: "size", Name: "尺寸", Values: []productdto.AttributeValueReq{{Key: "m", Label: "M"}, {Key: "l", Label: "L"}}},
	} {
		group, err := f.products.CreateAttribute(ctx, &def)
		if err != nil {
			t.Fatal(err)
		}
		attrs = append(attrs, group.ID)
	}
	makeProduct := func(name string) browserProduct {
		id, blue := f.addProduct(t, name, 12.34, 10)
		published := productenums.StatusPublished
		if _, err := f.products.Update(ctx, &productdto.UpdateReq{ProjectID: f.projectID, ID: id, AttributeIDs: attrs, Status: &published}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.products.UpdateVariant(ctx, &productdto.UpdateVariantReq{ProjectID: f.projectID, ID: blue, OptionValues: json.RawMessage(`{"color":"blue","size":"l"}`)}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.inventory.CreateSKU(ctx, &inventorydto.CreateSKUReq{ProjectID: f.projectID, SKUCode: "RED-" + id, Name: name}); err != nil {
			t.Fatal(err)
		}
		price := 5.67
		red, err := f.products.CreateVariant(ctx, &productdto.CreateVariantReq{
			ProjectID: f.projectID, ProductID: id, SKUCode: "RED-" + id, Price: &price,
			SKULines:     []productdto.SKULineReq{{SKUCode: "RED-" + id, Qty: 1}},
			OptionValues: json.RawMessage(`{"color":"red","size":"m"}`),
		})
		if err != nil {
			t.Fatal(err)
		}
		return browserProduct{id: id, blue: blue, red: red.ID}
	}
	return makeProduct(first), makeProduct(second)
}

func publishCartBrowserPage(t *testing.T, f *cartFixture, siteID, product, other, path string, engine *web.Router) {
	t.Helper()
	doc := []byte(`{"settings":{"layout":{"mode":"full"}},"root":[
		{"id":"header-cart","type":"core.cartIcon","props":{"showRecentlyViewed":true,"showShippingProgress":true,"showWishlist":true,"showCompare":true,"mode":"dropdown","showCount":true},"actions":{"checkout":{"kind":"instance","nodeId":"pay","partKey":"checkout"}}},
		{"id":"option-column","type":"core.container","props":{},"children":[{"id":"spec","type":"core.productSelector","props":{}}]},
		{"id":"detail","type":"core.heading","props":{"text":"商品标题"},"bindings":{"text":{"field":"product.name"}}},
		{"id":"other-spec","type":"core.productSelector","props":{"productSource":"specific","productId":"` + other + `"}},
		{"id":"replica","type":"core.container","props":{},"children":[{"id":"copy-spec","type":"core.productSelector","props":{}},{"id":"copy-buy","type":"core.addToCart","props":{}}]},
		{"id":"buy","type":"core.addToCart","props":{"showRecentlyViewed":true,"showShippingProgress":true,"showWishlist":true,"showCompare":true,"showQuantity":true}},
		{"id":"pay","type":"core.checkoutForm","props":{"showShippingProgress":true},"actions":{"success":{"kind":"local","partKey":"result"}}},
		{"id":"neighbor","type":"core.checkoutForm","props":{}}
	]}`)
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	resolver, err := f.products.ResolverFor(core.WithBuildProjectID(t.Context(), f.projectID), "product", product)
	if err != nil {
		t.Fatal(err)
	}
	compile := func(ctx context.Context, raw []byte, mode builder.CompileMode) ([]byte, error) {
		page, err := builder.ParsePage(raw)
		if err != nil {
			return nil, err
		}
		opts := append(pipeline.ClientAssetOptions(), builder.WithRenderAttachment(commerceport.FeatureOption(projectcontract.FeatureAll)), builder.WithContext(ctx), builder.WithComponentSet(set), builder.WithCompileMode(mode), builder.WithProjectID(f.projectID), builder.WithCurrentPath(path), builder.WithLanguage("zh-CN"), builder.WithContentResolver(resolver), builder.WithRenderAttachment(commerceport.ProductOption(f.products)), builder.WithArchiveEntity("product", product), builder.WithRenderAttachment(commerceport.CheckoutOption([]commerceport.CheckoutCountry{{Code: "CN", Label: "中国"}})))
		compiled, err := builder.Compile(page, opts...)
		if err != nil {
			return nil, err
		}
		html, err := pipeline.RenderCompiledDocument(compiled, mode)
		return []byte(html), err
	}
	store := &publish.LocalStore{Root: publish.DefaultArtifactRoot()}
	active, err := publish.PublicationStoreForSpace(publish.ActiveRoot(), siteID)
	if err != nil {
		t.Fatal(err)
	}
	publisher := pipeline.NewPublisher(store, active, publish.WithCompile(func(ctx context.Context, in publish.BuildInput) ([]byte, error) {
		return compile(ctx, in.DocJSON, builder.CompileModePublish)
	}))
	const pageID = "2274deca-fcf7-49d3-b380-623fbdf624f0"
	built, err := publisher.CompileAndActivate(t.Context(), publish.BuildInput{PageID: pageID, Lang: "zh-CN", Path: path, DocJSON: doc})
	if err != nil || built == nil || built.Hash == "" {
		t.Fatalf("构建与激活产物不符：%v", err)
	}
	live := built.Hash
	artifact, _, err := active.ActiveArtifact(store, path)
	if err != nil || artifact == nil || artifact.Hash != live {
		t.Fatalf("无法读回激活产物：%v", err)
	}
	engine.GET(path, func(c *web.Ctx) {
		c.File(filepath.Join(active.ActiveRoot, strings.TrimPrefix(path, "/"), "index.html"))
	})
	if path != "/shop" {
		return
	}
	preview, err := compile(t.Context(), doc, builder.CompileModePreview)
	if err != nil {
		t.Fatal(err)
	}
	engine.GET("/preview", func(c *web.Ctx) { c.Bytes(http.StatusOK, "text/html; charset=utf-8", preview) })
	out, err := compile(source.WithPreviewState(t.Context(), source.PreviewOutOfStock), doc, builder.CompileModePreview)
	if err != nil {
		t.Fatal(err)
	}
	engine.GET("/preview-empty-stock", func(c *web.Ctx) { c.Bytes(http.StatusOK, "text/html; charset=utf-8", out) })
}

// 商品独立完成站点投放与真实详情发布，公开读口不通过伪造状态绕过资格。
func publishBrowserProducts(t *testing.T, f *cartFixture, siteID string, productIDs ...string) {
	t.Helper()
	ctx := t.Context()
	registry, collections := core.NewEntitySourceRegistry(), core.NewCollectionRegistry()
	producthttp.RegisterProductSources(registry, collections, f.products)
	tpl := templateservice.NewService(f.db, f.projects, registry)
	pres := presentationservice.NewService(f.db, tpl, registry, f.projects, blockservice.NewService(f.db, f.projects, nil), pubservice.NewService(f.db), presentationservice.WithPerformanceAudit(support.MobileAudit))
	pres.Link(presentationservice.PresentationLinkDeps{Sites: projectservice.NewSiteService(f.db, nil), Collections: collections, Products: f.products})
	f.products.Link(productservice.ProductLinkDeps{Templates: tpl, Presentations: pres})
	tmpl, err := tpl.Create(ctx, &templatedto.CreateReq{ProjectID: f.projectID, Name: "浏览器隔离商品详情", EntityType: "product", DraftDocument: json.RawMessage(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"heading","type":"core.heading","props":{"text":"商品"},"bindings":{"text":{"field":"product.name"}}}]}`)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tpl.Activate(ctx, &templatedto.ActivateReq{ID: tmpl.ID}); err != nil {
		t.Fatal(err)
	}
	targets := presentationservice.NewPublishTargetService(f.db)
	for i, id := range productIDs {
		if _, err = targets.SetTarget(ctx, f.projectID, siteID, "product", id, true, nil); err != nil {
			t.Fatal(err)
		}
		if _, err = pres.CreateInstance(ctx, &presentationdto.CreateInstanceReq{ProjectID: f.projectID, SiteID: siteID, TemplateID: tmpl.ID, EntityType: "product", EntityID: id, URLPath: fmt.Sprintf("/products/browser-%d", i)}); err != nil {
			t.Fatal(err)
		}
	}
}

func browserBundleProduct(t *testing.T, f *cartFixture, child browserProduct) browserProduct {
	t.Helper()
	ctx := t.Context()
	price := 30.0
	parent, err := f.products.Create(ctx, &productdto.CreateReq{ProjectID: f.projectID, Name: "浏览器自选套餐", ProductType: "bundle", DefaultPrice: &price})
	if err != nil {
		t.Fatal(err)
	}
	detail, err := f.products.Get(ctx, &productdto.GetReq{ProjectID: f.projectID, ID: parent.ID})
	if err != nil || len(detail.Variants) != 1 {
		t.Fatalf("套餐默认规格: %v", err)
	}
	code := "BROWSER-CHOICE-BUNDLE"
	enabled := true
	variant, err := f.products.UpdateVariant(ctx, &productdto.UpdateVariantReq{ProjectID: f.projectID, ID: detail.Variants[0].ID, SKUCode: &code, Price: &price, Enabled: &enabled, SKULines: []productdto.SKULineReq{{SKUCode: "SKU-浏览器购物车商品", Qty: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	maximum := 5
	if err = f.products.SaveBundleItems(ctx, &productdto.SaveBundleReq{ProjectID: f.projectID, ProductID: parent.ID, Items: []productdto.BundleItemReq{{ItemProductID: child.id, MinQty: 1, MaxQty: &maximum, DefaultQty: 1, AllowedVariantIDs: []string{child.blue, child.red}, DefaultVariantID: child.blue, ExtraPriceCents: 50}}}); err != nil {
		t.Fatal(err)
	}
	if err = f.products.UpdateStatus(ctx, &productdto.ProductStatusReq{ProjectID: f.projectID, ID: parent.ID, Status: "published"}); err != nil {
		t.Fatal(err)
	}
	return browserProduct{id: parent.ID, blue: variant.ID}
}

// 后台场景使用完整装配、真实管理员登录/Casbin/CSRF和一次性 PG/Redis，验证 JSON 对象提交。
func TestPublishedPurchaseAdminBrowser(t *testing.T) {
	if os.Getenv("GOWP_CART_ADMIN_BROWSER") != "1" {
		t.Skip("设置 GOWP_CART_ADMIN_BROWSER=1 运行后台交易浏览器验收")
	}
	t.Setenv("TEST_REDIS_ADDR", startCartBrowserRedis(t))
	t.Setenv("GOWP_ENV", "test")
	t.Setenv("GOWP_SERVER_MODE", "debug")
	t.Setenv("GOWP_APP_SECRET", rand.Text()+rand.Text())
	t.Setenv("GOWP_REQUIRE_PG", "1")
	t.Setenv("GOWP_REQUIRE_REDIS", "1")
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	configPath := support.NewComponentTestConfig(t)
	script, err := filepath.Abs("testdata/order_purchase_browser.py")
	if err != nil {
		t.Fatal(err)
	}
	templateRoot, err := filepath.Abs("../../../../internal/templates")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err = os.Mkdir(filepath.Join(dir, "internal"), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(templateRoot, filepath.Join(dir, "internal/templates")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	var assembly *routers.Assembly
	engine, cleanup, err := support.SetupTestBootstrap(support.BootstrapOptions{ConfigPath: configPath, InitComponents: true, RouteRegistrar: func(router *web.Router) {
		var e error
		assembly, e = routers.BuildAssembly(t.Context(), router, nil)
		if e != nil {
			t.Fatal(e)
		}
		assembly.Stop()
	}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := cleanup(); err != nil {
			t.Error(err)
		}
	})
	db, err := database.GetDB()
	if err != nil {
		t.Fatal(err)
	}
	f := cartFixtureOnDB(t, db, offlineGateway{})
	sites, err := projectservice.NewSiteService(db, nil).ListSites(t.Context(), f.projectID)
	if err != nil || len(sites) == 0 {
		t.Fatalf("测试站点不可用 %v", err)
	}
	f.enableCommerce(t, sites[0].ID)
	if _, err := assembly.ReloadHosts(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	current, _ := cartBrowserProducts(t, f, "浏览器购物车商品", "后台对照商品")
	browserBundleProduct(t, f, current)
	created, err := f.orders.CreateOrder(t.Context(), &orderdto.CreateOrderReq{ProjectID: f.projectID, CustomerEmail: "admin-purchase@example.invalid", CustomerName: "界面验收客户", Currency: "CNY", Items: []orderdto.OrderItemReq{{VariantID: current.blue, Quantity: 1, WarehouseID: f.warehouse}}, Shipping: orderdto.OrderAddress{Name: "界面验收客户", Phone: "13800000000", Country: "CN", Address: "隔离测试地址"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.orders.PayOrder(t.Context(), &orderdto.PayOrderReq{OrderID: created.ID, PaymentMethod: "manual", TransactionID: "isolated-admin-browser"}); err != nil {
		t.Fatal(err)
	}
	if err = support.SeedTestAdmin(t, db, support.TestAdminUsername, support.TestAdminPassword); err != nil {
		t.Fatal(err)
	}
	session, err := support.LoginAdminSession(t, engine, support.TestAdminUsername, support.TestAdminPassword)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(engine)
	t.Cleanup(server.Close)
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", script, server.URL, f.projectID, strconv.FormatUint(created.ID, 10), session.Cookie, current.blue, current.red)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("后台购买选择浏览器失败: %v\n%s", err, out)
	}
	detail, err := f.orders.GetOrder(t.Context(), &orderdto.GetOrderReq{ProjectID: f.projectID, OrderID: created.ID})
	if err != nil || len(detail.Items) != 3 {
		t.Fatalf("标准/手工新增明细未落库: %v %+v", err, detail)
	}
	var standard, manual bool
	for _, item := range detail.Items {
		var snapshot productdto.PurchaseSnapshotResp
		if err = json.Unmarshal(item.PurchaseSnapshot, &snapshot); err != nil {
			t.Fatal(err)
		}
		if snapshot.CompositionSource == "manual_composition" {
			manual = snapshot.CompositionOperatorID != 0 && snapshot.CompositionReason != "" && len(snapshot.ManualSKULines) > 0
		} else if len(snapshot.Selections) > 0 {
			standard = true
		}
	}
	if !standard || !manual {
		t.Fatalf("未冻结标准选择或手工来源/操作者/原因: %s", out)
	}
	coupons, err := f.orders.ListCoupons(t.Context(), &orderdto.CouponListReq{ProjectID: f.projectID, Keyword: "BROWSER25", Limit: 10})
	if err != nil || len(coupons.List) != 1 {
		t.Fatalf("浏览器资格券未落库: %+v %v", coupons, err)
	}
	coupon, err := f.orders.GetCoupon(t.Context(), coupons.List[0].ID)
	if err != nil || !coupon.AutoApply || coupon.MinimumQuantity != 2 || len(coupon.ProductIDs) != 1 || coupon.ProductIDs[0] != current.id || len(coupon.VariantIDs) != 1 || coupon.VariantIDs[0] != current.blue || len(coupon.ExcludedVariantIDs) != 1 || coupon.ExcludedVariantIDs[0] != current.red || len(coupon.AllowedEmails) != 2 || len(coupon.ExcludedEmails) != 1 {
		t.Fatalf("浏览器券资格写入/回读不一致: %+v %v", coupon, err)
	}
	t.Logf("后台真实会话+权限+CSRF：标准/手工 JSON 对象各提交成功，3行已回读，%s", out)
}

type browserPaymentCounter struct {
	port  paymentcontract.CheckoutPort
	calls atomic.Int64
}

func (g *browserPaymentCounter) Initiate(ctx context.Context, req *paymentcontract.InitiateReq) (*paymentcontract.PaymentAction, error) {
	g.calls.Add(1)
	return g.port.Initiate(ctx, req)
}

func TestPublishedSubscriptionFunnelBrowser(t *testing.T) {
	if os.Getenv("GOWP_GROWTH_BROWSER") != "1" {
		t.Skip("设置 GOWP_GROWTH_BROWSER=1 运行后台交易浏览器验收")
	}
	t.Setenv("TEST_REDIS_ADDR", startCartBrowserRedis(t))
	t.Setenv("GOWP_ENV", "test")
	t.Setenv("GOWP_SERVER_MODE", "debug")
	t.Setenv("GOWP_APP_SECRET", rand.Text()+rand.Text())
	t.Setenv("GOWP_REQUIRE_PG", "1")
	t.Setenv("GOWP_REQUIRE_REDIS", "1")
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	configPath := support.NewComponentTestConfig(t)
	script, err := filepath.Abs("testdata/growth_browser.py")
	if err != nil {
		t.Fatal(err)
	}
	templateRoot, err := filepath.Abs("../../../../internal/templates")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err = os.Mkdir(filepath.Join(dir, "internal"), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(templateRoot, filepath.Join(dir, "internal/templates")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	var assembly *routers.Assembly
	engine, cleanup, err := support.SetupTestBootstrap(support.BootstrapOptions{ConfigPath: configPath, InitComponents: true, RouteRegistrar: func(router *web.Router) {
		var e error
		assembly, e = routers.BuildAssembly(t.Context(), router, nil)
		if e != nil {
			t.Fatal(e)
		}
		assembly.Stop()
	}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := cleanup(); err != nil {
			t.Error(err)
		}
	})
	db, err := database.GetDB()
	if err != nil {
		t.Fatal(err)
	}
	f := cartFixtureOnDB(t, db, offlineGateway{})
	const domain = "growth-browser.example.test"
	main, v := f.addProduct(t, "订阅主商品", 11, 50)
	bp, b := f.addProduct(t, "活动搭配商品", 2.2, 50)
	pp, post := f.addProduct(t, "购后独立商品", 4.4, 50)
	site := f.publishCartProducts(t, domain, main, bp, pp)
	_, err = assembly.ReloadHosts(t.Context(), false)
	growthCheck(t, err)
	customer, err := f.users.CreateCustomer(t.Context(), &userdto.CustomerCreateReq{Username: "growthbuyer", Email: "subscriber@example.invalid", DisplayName: "订阅活动测试客户", Password: "IsolatedGrowth123!"})
	growthCheck(t, err)
	growthPaidSource(t, f, t.Context(), site, customer.CustomerID, v)
	// 账号页同样由真实编译、内容寻址资源和激活指针生成，HTTP仅返回已激活字节。
	doc := []byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"account-growth","type":"core.userForms","props":{"showGiftCard":true,"showMemberContent":true,"showSubscription":true,"showLoyalty":true,"showAffiliate":true,"showFunnel":true,"mode":"account","showTitle":true}},{"id":"account-peer","type":"core.userForms","props":{"showGiftCard":true,"showMemberContent":true,"showSubscription":true,"showLoyalty":true,"showAffiliate":true,"showFunnel":true,"mode":"account","showTitle":true}}]}`)
	set, err := templates.NewEmbeddedComponentSet()
	growthCheck(t, err)
	active, err := publish.PublicationStoreForSpace(publish.ActiveRoot(), site)
	growthCheck(t, err)
	publisher := pipeline.NewPublisher(&publish.LocalStore{Root: publish.DefaultArtifactRoot()}, active, publish.WithCompile(func(ctx context.Context, in publish.BuildInput) ([]byte, error) {
		page, err := builder.ParsePage(in.DocJSON)
		if err != nil {
			return nil, err
		}
		options := append(pipeline.ClientAssetOptions(), builder.WithRenderAttachment(commerceport.FeatureOption(projectcontract.FeatureAll)), builder.WithContext(ctx), builder.WithComponentSet(set), builder.WithCompileMode(builder.CompileModePublish), builder.WithProjectID(f.projectID), builder.WithCurrentPath("/growth-account"), builder.WithLanguage("zh-CN"))
		compiled, err := builder.Compile(page, options...)
		if err != nil {
			return nil, err
		}
		html, err := pipeline.RenderCompiledDocument(compiled, builder.CompileModePublish)
		return []byte(html), err
	}))
	_, err = publisher.CompileAndActivate(t.Context(), publish.BuildInput{PageID: "f0f916b5-1947-4f39-9f46-14511c716663", Lang: "zh-CN", Path: "/growth-account", DocJSON: doc})
	growthCheck(t, err)
	engine.GET("/growth-account", func(c *web.Ctx) { c.File(filepath.Join(active.ActiveRoot, "growth-account", "index.html")) })
	sub := subscriptionservice.NewService(db, f.orders, projectservice.NewSiteService(db, nil), f.projects, growthPayments(t, f), f.products)
	fun := funnelservice.NewService(db, f.orders, f.products, projectservice.NewSiteService(db, nil), f.projects, growthPayments(t, f))
	engine.POST("/__test/growth/renew", func(c *web.Ctx) error {
		return sub.Renew(c.Context(), f.projectID, c.Request().URL.Query().Get("id"), time.Now().UTC().AddDate(0, 2, 0))
	})
	engine.POST("/__test/growth/settle", func(c *web.Ctx) error {
		var row struct{ OrderID *uint64 }
		if err := db.Table("funnel_runs").Select("order_id").Where("project_id = ? AND id = ?", f.projectID, c.Request().URL.Query().Get("id")).Take(&row).Error; err != nil {
			return err
		}
		if row.OrderID == nil {
			return fmt.Errorf("本次测试尚未创建主订单")
		}
		_, err := f.orders.PayOrder(c.Context(), &orderdto.PayOrderReq{OrderID: *row.OrderID, PaymentMethod: "bacs", TransactionID: "isolated-growth-payment"})
		if err != nil {
			return err
		}
		return fun.Reconcile(c.Context(), f.projectID)
	})
	growthCheck(t, support.SeedTestAdmin(t, db, support.TestAdminUsername, support.TestAdminPassword))
	session, err := support.LoginAdminSession(t, engine, support.TestAdminUsername, support.TestAdminPassword)
	growthCheck(t, err)
	server := httptest.NewTLSServer(engine)
	t.Cleanup(server.Close)
	addr := strings.TrimPrefix(server.URL, "https://")
	_, portText, err := net.SplitHostPort(addr)
	growthCheck(t, err)
	origin := "https://" + domain + ":" + portText
	ctx, cancel := context.WithTimeout(t.Context(), 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", script, origin, f.projectID, site, session.Cookie, v, b, post)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("订阅与活动真实浏览器失败: %v\n%s", err, output)
	}
	plans, err := sub.Admin(t.Context(), &subscriptiondto.ListReq{ProjectID: f.projectID, SiteID: site})
	growthCheck(t, err)
	if len(plans.Contracts) != 1 || plans.Contracts[0].State != "cancelled" {
		t.Fatalf("浏览器订阅未完整授权/取消 %+v", plans.Contracts)
	}
	activity, err := fun.Admin(t.Context(), &funneldto.ListReq{ProjectID: f.projectID, SiteID: site})
	growthCheck(t, err)
	if len(activity.Runs) != 1 || activity.Runs[0].PostOrderID == nil || activity.Runs[0].OrderID == nil {
		t.Fatalf("浏览器独立购后单未落库 %+v", activity.Runs)
	}
	original, err := f.orders.GetLifecycleOrder(t.Context(), f.projectID, site, *activity.Runs[0].OrderID, customer.CustomerID)
	growthCheck(t, err)
	offer, err := f.orders.GetLifecycleOrder(t.Context(), f.projectID, site, *activity.Runs[0].PostOrderID, customer.CustomerID)
	growthCheck(t, err)
	if original.Total != 1320 || offer.Total != 440 || original.ID == offer.ID {
		t.Fatalf("浏览器原生计价或另单等式失败 %+v %+v", original, offer)
	}
	t.Logf("真实登录/Host/激活账号页：订阅授权暂停恢复续期取消，活动显式加购与本人购后另单通过；%s", output)
}
