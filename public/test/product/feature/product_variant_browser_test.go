package feature

import (
	"bytes"
	"context"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	// 组件扩展的 init 注册了商品字段到联动字段的映射，产物才会带 data-sky-variant-*。
	_ "go_wp/internal/builder/extensions"
	pipeline "go_wp/internal/builder/publish"
	productdto "go_wp/internal/module/product/dto"
	producthttp "go_wp/internal/module/product/inbound/http"
	"go_wp/internal/templates"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/publish"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

// 通用组件（标题、图片）绑定商品价格/划线价/SKU/主图后，买家切换规格时原地更新；
// 静态产物 + 真实 Chromium，不模拟事件也不注入业务响应。
const variantBrowserDoc = `{"settings":{"layout":{"mode":"full"}},"root":[
	{"id":"vspec","type":"core.productSelector","props":{}},
	{"id":"vprice","type":"core.heading","props":{"text":"价格","tag":"h3"},
	 "bindings":{"text":{"field":"product.priceRange","before":"¥"}}},
	{"id":"vcompare","type":"core.heading","props":{"text":"原价","tag":"h4"},
	 "bindings":{"text":{"field":"product.comparePrice","before":"¥","hideWhenEmpty":true}}},
	{"id":"vsku","type":"core.heading","props":{"text":"SKU","tag":"span"},
	 "bindings":{"text":{"field":"product.sku"}}},
	{"id":"vcover","type":"core.image","props":{"src":{"desktop":""},"alt":"主图"},
	 "bindings":{"src":{"field":"product.defaultImage"}}}
]}`

// variantBrowserProduct 建一个带两组属性与两个规格的商品：蓝/L 12.34，红/M 5.67（划线 9.99），
// 两个规格各带一张主图，用来验证切换时价格、划线价、SKU 与主图同时跟着变。
func variantBrowserProduct(t *testing.T, f *detailFixture) (productID, blueVariant, redVariant string) {
	t.Helper()
	ctx := context.Background()
	var attrs []string
	for _, def := range []productdto.CreateAttributeReq{
		{ProjectID: f.projectID, Key: "color", Name: "颜色", Values: []productdto.AttributeValueReq{{Key: "blue", Label: "蓝"}, {Key: "red", Label: "红"}}},
		{ProjectID: f.projectID, Key: "size", Name: "尺寸", Values: []productdto.AttributeValueReq{{Key: "m", Label: "M"}, {Key: "l", Label: "L"}}},
	} {
		group, err := f.products.CreateAttribute(ctx, &def)
		if err != nil {
			t.Fatalf("创建属性组失败：%v", err)
		}
		attrs = append(attrs, group.ID)
	}
	payload, err := json.Marshal(map[string]string{"html": "<p>规格商品描述</p>"})
	if err != nil {
		t.Fatalf("描述编码失败：%v", err)
	}
	created, err := f.products.Create(ctx, &productdto.CreateReq{
		ProjectID: f.projectID, Name: "规格联动商品", Slug: "variant-browser",
		Description: payload, Images: []string{"/storage/blue-cover.jpg"}, DefaultImage: "/storage/blue-cover.jpg",
	})
	if err != nil {
		t.Fatalf("创建商品失败：%v", err)
	}
	bluePrice := 12.34
	blue, err := f.products.CreateVariant(ctx, &productdto.CreateVariantReq{
		ProductID: created.ID, Price: &bluePrice, SKUCode: "BROWSER-BLUE", Image: "/storage/blue-cover.jpg",
		OptionValues: json.RawMessage(`{"color":"blue","size":"l"}`),
	})
	if err != nil {
		t.Fatalf("创建蓝色变体失败：%v", err)
	}
	redPrice, redCompare := 5.67, 9.99
	red, err := f.products.CreateVariant(ctx, &productdto.CreateVariantReq{
		ProductID: created.ID, Price: &redPrice, ComparePrice: &redCompare,
		SKUCode: "BROWSER-RED", Image: "/storage/red-cover.jpg",
		OptionValues: json.RawMessage(`{"color":"red","size":"m"}`),
	})
	if err != nil {
		t.Fatalf("创建红色变体失败：%v", err)
	}
	if _, err := f.products.Update(ctx, &productdto.UpdateReq{ID: created.ID, AttributeIDs: attrs}); err != nil {
		t.Fatalf("关联属性组失败：%v", err)
	}
	return created.ID, blue.ID, red.ID
}

// publishVariantBrowserPage 走真实编译与激活管线，页面由激活产物提供，规格事实走访客接口。
func publishVariantBrowserPage(t *testing.T, f *detailFixture, productID string, engine *web.Router) {
	t.Helper()
	const path = "/detail"
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatalf("装配组件集失败：%v", err)
	}
	resolver, err := f.products.ResolverFor(core.WithBuildProjectID(t.Context(), f.projectID), "product", productID)
	if err != nil {
		t.Fatalf("取商品字段解析器失败：%v", err)
	}
	compile := func(ctx context.Context, raw []byte, mode builder.CompileMode) ([]byte, error) {
		page, perr := builder.ParsePage(raw)
		if perr != nil {
			return nil, perr
		}
		opts := append(pipeline.ClientAssetOptions(), builder.WithContext(ctx), builder.WithComponentSet(set),
			builder.WithCompileMode(mode), builder.WithProjectID(f.projectID), builder.WithCurrentPath(path),
			builder.WithLanguage("zh-CN"), builder.WithContentResolver(resolver), builder.WithProductDataSource(f.products))
		compiled, cerr := builder.Compile(page, opts...)
		if cerr != nil {
			return nil, cerr
		}
		html, rerr := builder.RenderDocument(compiled)
		return []byte(html), rerr
	}
	store := &publish.LocalStore{Root: t.TempDir()}
	active := &publish.LocalPublicationStore{ActiveRoot: filepath.Join(store.Root, "public", "active")}
	publisher := pipeline.NewPublisher(store, active, publish.WithCompile(func(ctx context.Context, in publish.BuildInput) ([]byte, error) {
		return compile(ctx, in.DocJSON, builder.CompileModePublish)
	}))
	const pageID = "5b0d0c60-9c0a-4f1e-9a5e-41d0a7f0b001"
	v, err := publisher.SaveDraftInput(pageID, 0, publish.Draft{Path: path, Lang: "zh-CN", DocJSON: []byte(variantBrowserDoc)})
	if err != nil {
		t.Fatalf("保存草稿失败：%v", err)
	}
	staged, err := publisher.Build(t.Context(), pageID, v)
	if err != nil {
		t.Fatalf("构建产物失败：%v", err)
	}
	live, err := publisher.Publish(pageID)
	if err != nil || staged != live || live == "" {
		t.Fatalf("激活产物失败：%v", err)
	}
	engine.GET(path, func(c *web.Ctx) { c.File(filepath.Join(active.ActiveRoot, "detail", "index.html")) })
}

// TestProductVariantBrowserSyncsGenericComponents 用真实 Chromium 验收规格联动：
// 选中红/M 时价格、划线价、SKU 与主图一起换成该规格的事实，切回蓝/L 再全部复原。
func TestProductVariantBrowserSyncsGenericComponents(t *testing.T) {
	if os.Getenv("GOWP_PRODUCT_BROWSER") != "1" {
		t.Skip("设置 GOWP_PRODUCT_BROWSER=1 运行本机 Chromium 规格联动验收")
	}
	f := newDetailFixture(t)
	if f == nil {
		return
	}
	productID, _, _ := variantBrowserProduct(t, f)
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender("", false))
	view.InstallOnRouter(engine)
	engine.Use(func(c *web.Ctx) { view.AttachScope(c); c.Next() })
	engine.Group("").Scene("product").JSON().GET("/api/site/product/variants", producthttp.NewProductPublicHandle(f.products, f.products, f.products).Variants)
	publishVariantBrowserPage(t, f, productID, engine)
	server := httptest.NewServer(engine)
	t.Cleanup(server.Close)

	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "testdata/variant_browser.py", server.URL)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("Chromium 规格联动验收失败：%v\n%s", err, stderr.String())
	}
	if !strings.Contains(strings.TrimSpace(string(out)), "\"ok\": true") {
		t.Fatalf("浏览器结果不是成功回执：%s", out)
	}
	t.Logf("真实 Chromium：切换规格后价格/划线价/SKU/主图同步更新，切回复原且无脚本错误")
}
