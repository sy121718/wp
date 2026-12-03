package feature

import (
	"bytes"
	"context"
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/spf13/viper"

	"go_wp/internal/appcore"

	carthttp "go_wp/internal/module/cart/inbound/http"
	inventorydto "go_wp/internal/module/inventory/dto"
	orderdto "go_wp/internal/module/order/dto"
	paymentcontract "go_wp/internal/module/payment/contract"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	producthttp "go_wp/internal/module/product/inbound/http"
	userhttp "go_wp/internal/module/user/inbound/http"
	"go_wp/internal/pipeline"
	"go_wp/internal/templates"
	"go_wp/pkg/auth"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/builder/source"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/platform"
	"go_wp/pkg/publish"
	"go_wp/pkg/response"
	"go_wp/pkg/view"
)

// TestPublishedCartBrowser 使用克隆库、站内会话、可激活的本地产物和不出网的支付/邮件夹具。
func TestPublishedCartBrowser(t *testing.T) {
	if os.Getenv("GOWP_CART_BROWSER") != "1" {
		t.Skip("设置 GOWP_CART_BROWSER=1 运行本机 Chromium 购物车验收")
	}
	cfg := viper.New()
	cfg.Set("auth.session_secret", rand.Text()+rand.Text())
	if err := auth.Init(cfg); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = auth.Close() })
	for _, tc := range []struct {
		name string
		pay  paymentcontract.CheckoutPort
		paid bool
	}{
		{"bank-transfer", offlineGateway{}, false}, {"pending", failingGateway{}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newCartFixtureWithGateway(t, tc.pay)
			current, other := cartBrowserProducts(t, f)
			engine := gin.New()
			engine.HTMLRender = templates.NewJetHTMLRender("", false)
			engine.Use(view.FailureMiddleware(view.RenderFailure), templates.FailedRenderMiddleware(func(c *gin.Context, err error) { view.FailScene(c, "template", err) }), func(c *gin.Context) { view.AttachScope(c); c.Next() })
			app := &platform.Platform{Router: engine}
			core := &appcore.Core{Platform: app}
			// 访客先由生产会话路由签发 cookie 与令牌，后续读写沿用同一个用户服务。
			users := &userhttp.UserModule{Service: f.users, Deps: userhttp.UserDeps{Core: core}}
			if err := users.Setup(); err != nil {
				t.Fatal(err)
			}
			mod := &carthttp.CartModule{
				Service: f.cart,
				Deps: carthttp.CartDeps{
					Core: core,
					PublicMiddleware: []gin.HandlerFunc{
						userhttp.VisitorIdentityMiddleware(users.Service),
						userhttp.VisitorCSRFMiddleware(),
					},
				},
			}
			mod.Setup()
			engine.GET("/api/site/checkout/payment-methods", func(c *gin.Context) {
				response.Success(c, []paymentcontract.AvailableChannel{{Code: "bacs", Title: "银行转账"}})
			})
			engine.GET("/api/site/product/variants", producthttp.NewProductPublicHandle(f.products).Variants)
			publishCartBrowserPage(t, f, current.id, other.id, engine)
			server := httptest.NewServer(engine)
			t.Cleanup(server.Close)
			ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
			defer cancel()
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
			if err != nil || orders.Total != 1 || len(orders.List) != 1 {
				t.Fatalf("实际应只建一单: %+v %v", orders, err)
			}
			order := orders.List[0]
			detail, err := f.orders.GetOrder(ctx, &orderdto.GetOrderReq{ProjectID: f.projectID, OrderID: order.ID})
			if err != nil || len(detail.Items) != 1 || detail.Items[0].VariantID != current.blue || detail.Items[0].Quantity != 2 {
				t.Fatalf("下单 SKU 不等于所选蓝色 L：%v", err)
			}
			if seen.OrderNo != order.OrderNo || order.Total != 2468 || !strings.HasSuffix(seen.Amount, "24.68") || seen.Paid != (order.PaidAt != nil) || seen.Paid != tc.paid || seen.CheckoutWrites != 1 || seen.PreviewRequests != 0 {
				t.Fatalf("浏览器订单回执与已记账事实不一致：%+v；实际 %s/%d/%s", seen, order.OrderNo, order.Total, order.Status)
			}
			t.Logf("真实 Chromium：%s，订单金额 %s，订单回执与 PG 一致；结算成功请求 %d，预览业务请求 %d", tc.name, seen.Amount, seen.CheckoutWrites, seen.PreviewRequests)
		})
	}
}

type browserProduct struct{ id, blue, red string }

// 两款商品共用维度键与文案，但真实 SKU ID 不同；蓝 M/红 L 都不存在。
func cartBrowserProducts(t *testing.T, f *cartFixture) (browserProduct, browserProduct) {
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
		if _, err := f.inventory.CreateSKU(ctx, &inventorydto.CreateSKUReq{ProjectID: f.projectID, SKUCode: "SKU-" + name, Name: name}); err != nil {
			t.Fatal(err)
		}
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
	return makeProduct("浏览器购物车商品"), makeProduct("对照商品")
}

func publishCartBrowserPage(t *testing.T, f *cartFixture, product, other string, engine *gin.Engine) {
	t.Helper()
	const path = "/shop"
	doc := []byte(`{"settings":{"layout":{"mode":"full"}},"root":[
		{"id":"header-cart","type":"core.cartIcon","props":{"mode":"dropdown","showCount":true},"actions":{"checkout":{"kind":"instance","nodeId":"pay","partKey":"checkout"}}},
		{"id":"option-column","type":"core.container","props":{},"children":[{"id":"spec","type":"core.productSelector","props":{}}]},
		{"id":"detail","type":"core.product","props":{"titleField":"product.name","optionsField":"product.options","variantsField":"product.variants"}},
		{"id":"other-spec","type":"core.productSelector","props":{"productSource":"specific","productId":"` + other + `"}},
		{"id":"replica","type":"core.container","props":{},"children":[{"id":"copy-spec","type":"core.productSelector","props":{}},{"id":"copy-buy","type":"core.addToCart","props":{}}]},
		{"id":"buy","type":"core.addToCart","props":{"showQuantity":true}},
		{"id":"pay","type":"core.checkoutForm","props":{},"actions":{"success":{"kind":"local","partKey":"result"}}},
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
		opts := append(pipeline.ClientAssetOptions(), builder.WithContext(ctx), builder.WithComponentSet(set), builder.WithCompileMode(mode), builder.WithProjectID(f.projectID), builder.WithCurrentPath(path), builder.WithLanguage("zh-CN"), builder.WithContentResolver(resolver), builder.WithProductDataSource(f.products), builder.WithArchiveEntity("product", product), builder.WithCheckoutCountries([]core.CheckoutCountry{{Code: "CN", Label: "中国"}}))
		compiled, err := builder.Compile(page, opts...)
		if err != nil {
			return nil, err
		}
		html, err := builder.RenderDocument(compiled)
		return []byte(html), err
	}
	store := &publish.LocalStore{Root: t.TempDir()}
	active := &publish.LocalPublicationStore{ActiveRoot: filepath.Join(store.Root, "public", "active")}
	publisher := pipeline.NewPublisher(store, active, publish.WithCompile(func(ctx context.Context, in publish.BuildInput) ([]byte, error) {
		return compile(ctx, in.DocJSON, builder.CompileModePublish)
	}))
	const pageID = "2274deca-fcf7-49d3-b380-623fbdf624f0"
	v, err := publisher.SaveDraftInput(pageID, 0, publish.Draft{Path: path, Lang: "zh-CN", DocJSON: doc})
	if err != nil {
		t.Fatal(err)
	}
	staged, err := publisher.Build(t.Context(), pageID, v)
	if err != nil {
		t.Fatal(err)
	}
	live, err := publisher.Publish(pageID)
	if err != nil || staged != live || live == "" {
		t.Fatalf("构建与激活产物不符：%v", err)
	}
	artifact, _, err := active.ActiveArtifact(store, path)
	if err != nil || artifact == nil || artifact.Hash != live {
		t.Fatalf("无法读回激活产物：%v", err)
	}
	engine.GET(path, func(c *gin.Context) { c.File(filepath.Join(active.ActiveRoot, "shop", "index.html")) })
	preview, err := compile(t.Context(), doc, builder.CompileModePreview)
	if err != nil {
		t.Fatal(err)
	}
	engine.GET("/preview", func(c *gin.Context) { c.Data(http.StatusOK, "text/html; charset=utf-8", preview) })
	out, err := compile(source.WithPreviewState(t.Context(), source.PreviewOutOfStock), doc, builder.CompileModePreview)
	if err != nil {
		t.Fatal(err)
	}
	engine.GET("/preview-empty-stock", func(c *gin.Context) { c.Data(http.StatusOK, "text/html; charset=utf-8", out) })
}
