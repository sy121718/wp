package pipeline

import (
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andybalholm/brotli"
	json "go_wp/pkg/jsonx"

	"go_wp/internal/templates"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/publish"
)

func compileRuntimeTestPage(t *testing.T, text string) *builder.CompiledPage {
	t.Helper()
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatalf("NewEmbeddedComponentSet: %v", err)
	}
	page := &builder.Page{
		Settings: builder.PageSettings{Layout: builder.PageLayout{Mode: builder.LayoutFull}},
		Root: []*core.Node{
			{ID: "cart-1", Type: "core.cartIcon", Props: json.RawMessage(`{"style":"link"}`)},
			{ID: "h-1", Type: "core.heading", Props: json.RawMessage(`{"text":"` + text + `","tag":"h1"}`)},
		},
	}
	opts := append(ClientAssetOptions(),
		builder.WithCompileMode(builder.CompileModePublish),
		builder.WithComponentSet(set),
		builder.WithProjectID("11111111-1111-1111-1111-111111111111"),
		builder.WithLanguage("zh-CN"),
	)
	compiled, err := builder.Compile(page, opts...)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	return compiled
}

func TestRenderCompiledDocumentExternalizesRuntimeScript(t *testing.T) {
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())

	first := compileRuntimeTestPage(t, "首页甲")
	second := compileRuntimeTestPage(t, "首页乙")
	inline, err := builder.RenderDocument(first)
	if err != nil {
		t.Fatalf("RenderDocument: %v", err)
	}
	doc1, err := RenderCompiledDocument(first, builder.CompileModePublish)
	if err != nil {
		t.Fatalf("RenderCompiledDocument(first): %v", err)
	}
	doc2, err := RenderCompiledDocument(second, builder.CompileModePublish)
	if err != nil {
		t.Fatalf("RenderCompiledDocument(second): %v", err)
	}
	if strings.Contains(doc1, `<script defer src="/_assets/js/runtime-`) == false {
		t.Fatalf("发布产物应外链运行时脚本，实际未找到 defer 脚本")
	}
	const marker = `<script defer src="/_assets/js/runtime-`
	i1 := strings.Index(doc1, marker)
	i2 := strings.Index(doc2, marker)
	if i1 < 0 || i2 < 0 {
		t.Fatal("两页都应输出外链运行时脚本")
	}
	url1 := doc1[i1+len(`<script defer src="`):]
	url1 = url1[:strings.Index(url1, `"`)]
	url2 := doc2[i2+len(`<script defer src="`):]
	url2 = url2[:strings.Index(url2, `"`)]
	if url1 != url2 {
		t.Fatalf("运行时脚本内容相同时两页应指向同一哈希文件: %q vs %q", url1, url2)
	}
	if len(doc1) >= len(inline) {
		t.Fatalf("外链后 HTML 体积应小于内联版本: external=%d inline=%d", len(doc1), len(inline))
	}
	if !strings.Contains(doc1, "<style>") || !strings.Contains(doc1, ".sky-c-cart-1") {
		t.Fatal("head 内联完整 CSS 必须保留")
	}
	name := strings.TrimPrefix(url1, publish.RuntimeAssetURLDir+"/")
	dir := filepath.Join(publish.SharedAssetRoot(), "_assets", "js")
	base := filepath.Join(dir, name)
	data, err := os.ReadFile(base)
	if err != nil {
		t.Fatalf("运行时脚本未落盘: %v", err)
	}
	script := string(data)
	if !strings.HasPrefix(script, first.TrackConfig+first.TrackSource) || !strings.Contains(script, first.UISources["site-commerce.js"]) ||
		!strings.Contains(script, "function initCartIconPanels(") || strings.Contains(script, "function skyCarouselAutoplay(") {
		t.Fatal("发布必须保留采集、商城和购物车初始化，裁掉未引用的轮播助手")
	}
	if !strings.Contains(inline, first.EnhanceSource) || strings.Contains(doc1, "initCartIconPanels") || strings.Contains(doc1, first.UISources["site-commerce.js"]) {
		t.Fatal("内联渲染保留增强源码，正式文档不重复内联运行时")
	}
	if publish.RuntimeScriptURL(script) != url1 {
		t.Fatal("脚本 URL 与内容摘要不一致")
	}
	gz, err := os.ReadFile(base + ".gz")
	if err != nil {
		t.Fatalf("缺少确定性 .gz: %v", err)
	}
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		t.Fatal(err)
	}
	plain, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	_ = zr.Close()
	if string(plain) != script {
		t.Fatal(".gz 解压内容与脚本不一致")
	}
	br, err := os.ReadFile(base + ".br")
	if err != nil {
		t.Fatalf("缺少确定性 .br: %v", err)
	}
	brPlain, err := io.ReadAll(brotli.NewReader(bytes.NewReader(br)))
	if err != nil {
		t.Fatal(err)
	}
	if string(brPlain) != script {
		t.Fatal(".br 解压内容与脚本不一致")
	}

	// PreviewReadOnly 必须保持内联脚本不变。
	preview := *first
	preview.PreviewReadOnly = true
	previewDoc, err := builder.RenderDocumentWithRuntime(&preview, func(string) (string, error) { t.Fatal("预览不得发布资产"); return "", nil })
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(previewDoc, `defer src="/_assets/js/runtime-`) {
		t.Fatal("PreviewReadOnly 不应外链运行时脚本")
	}
	previewInline, err := builder.RenderDocument(&preview)
	if err != nil {
		t.Fatal(err)
	}
	if previewDoc != previewInline || !strings.Contains(previewDoc, "<script>") || !strings.Contains(previewDoc, first.UISources["site-commerce.js"]) {
		t.Fatal("PreviewReadOnly 应保持内联运行时脚本")
	}
}

func TestEnsureRuntimeAssetIsIdempotent(t *testing.T) {
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	url1, err := publish.EnsureRuntimeAsset("console.log('runtime');")
	if err != nil {
		t.Fatal(err)
	}
	url2, err := publish.EnsureRuntimeAsset("console.log('runtime');")
	if err != nil {
		t.Fatal(err)
	}
	if url1 != url2 {
		t.Fatalf("同内容应得到同一 URL: %q vs %q", url1, url2)
	}
	if !strings.HasPrefix(url1, "/_assets/js/runtime-") || !strings.HasSuffix(url1, ".js") {
		t.Fatalf("运行时资产 URL 形态不符: %q", url1)
	}
	if len(filepath.Base(url1)) != len("runtime-")+16+len(".js") {
		t.Fatalf("文件名应含 16 位摘要: %q", url1)
	}
}
