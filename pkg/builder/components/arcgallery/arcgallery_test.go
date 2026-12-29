package arcgallery_test

import (
	"errors"
	"strings"
	"testing"

	"go_wp/internal/templates"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/components/arcgallery"
	core "go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

// 组件包内测试走真实编译链：只有经过 pkg/builder.Compile，才能证明
// 模板、CSS 桶与增强脚本三件事在同一份产物里对得上。
const componentRoot = "../../../../internal/templates/components"

func compileDoc(t *testing.T, props string) *builder.CompiledPage {
	t.Helper()
	page, err := compileRoots(t, `{"id":"ag","type":"core.arcgallery","props":`+props+`}`)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	return page
}

func compileRoots(t *testing.T, roots string, opts ...builder.CompileOption) (*builder.CompiledPage, error) {
	t.Helper()
	set, err := templates.NewComponentSet(componentRoot)
	if err != nil {
		t.Fatalf("NewComponentSet: %v", err)
	}
	doc := `{"settings":{"layout":{"mode":"full"}},"root":[` + roots + `]}`
	page, err := builder.ParsePage([]byte(doc))
	if err != nil {
		t.Fatalf("ParsePage: %v", err)
	}
	// 增强脚本注入依赖基础源（站点公共 enhance.js）；不提供时构建期直接跳过，
	// 弧面画廊在产物里就是死结构 —— 这里必须给，才能验证脚本真的接上了。
	js, err := templates.StaticJS("enhance.js")
	if err != nil {
		t.Fatalf("读取 enhance.js: %v", err)
	}
	opts = append(opts, builder.WithComponentSet(set), builder.WithEnhanceSource(js))
	return builder.Compile(page, opts...)
}

const fiveItems = `{"items":[
	{"url":"https://example.test/1.png","alt":"一"},
	{"url":"https://example.test/2.png","alt":"二","caption":"第二件作品"},
	{"url":"https://example.test/3.png","alt":"三"},
	{"url":"https://example.test/4.png","alt":"四","link":"/work/four"},
	{"url":"https://example.test/5.png","alt":"五"}
],"radius":"900px","arcSpan":"120deg","cardWidth":"240px","gap":"16px","aspectRatio":"4:3"}`

func TestRendersArcGalleryContract(t *testing.T) {
	out := compileDoc(t, fiveItems).HTML

	for _, want := range []string{
		`data-arcgallery="ag"`,
		`data-ag-count="5"`,
		`sky-ag"`,
		`class="sky-ag-stage"`,
		`class="sky-ag-track"`,
		`tabindex="0"`,
		`role="group"`,
		`aria-label="图集"`,
		`data-ag-pos="0"`,
		`data-ag-pos="4"`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("产物缺少 %q：\n%s", want, out)
		}
	}
	if got := strings.Count(out, `class="sky-ag-item"`); got != 5 {
		t.Fatalf("应有 5 张卡片，实际 %d", got)
	}
	// 每张卡都有可读名称：alt 来自作者内容，缺省时用图注兜底。
	if got := strings.Count(out, `alt="`); got < 5 {
		t.Fatalf("每张卡片都应带 alt，实际 %d 处", got)
	}
}

func TestItemCaptionLinkAndFallbacks(t *testing.T) {
	out := compileDoc(t, fiveItems).HTML

	// 图注压图上；链接卡片渲染成 <a>，其余是 <div>。
	if !strings.Contains(out, `<p class="sky-ag-cap">第二件作品</p>`) {
		t.Fatalf("图注缺失：\n%s", out)
	}
	if !strings.Contains(out, `<a class="sky-ag-card" href="/work/four">`) {
		t.Fatalf("带链接的卡片应渲染成 a：\n%s", out)
	}
	if strings.Contains(out, `<a class="sky-ag-card" href="">`) {
		t.Fatalf("没填链接的卡片不该输出空 href：\n%s", out)
	}

	// 作者没填 alt 时用图注兜底。
	fallback := compileDoc(t, `{"items":[{"url":"https://example.test/a.png","caption":"只有图注"}],"radius":"900px"}`).HTML
	if !strings.Contains(fallback, `alt="只有图注"`) {
		t.Fatalf("缺 alt 时应回退图注：\n%s", fallback)
	}
}

func TestFirstItemIsLCP(t *testing.T) {
	out := compileDoc(t, fiveItems).HTML

	splitAt := strings.Index(out, `data-ag-pos="1"`)
	if splitAt < 0 {
		t.Fatalf("产物里找不到第二张卡：\n%s", out)
	}
	first, rest := out[:splitAt], out[splitAt:]
	if !strings.Contains(first, `loading="eager"`) {
		t.Errorf("第一张应为 eager：\n%s", first)
	}
	if !strings.Contains(first, `fetchpriority="high"`) {
		t.Errorf("第一张应带 fetchpriority=high（LCP 候选）：\n%s", first)
	}
	if strings.Contains(rest, `loading="eager"`) || strings.Contains(rest, `fetchpriority="high"`) {
		t.Errorf("第二张之后不应抢占加载优先级：\n%s", rest)
	}
}

func TestAutoplayAttribute(t *testing.T) {
	off := compileDoc(t, fiveItems).HTML
	if strings.Contains(off, "data-ag-autoplay") {
		t.Fatalf("autoplay=0 时不该输出 data-ag-autoplay：\n%s", off)
	}
	on := compileDoc(t, `{"items":[{"url":"https://example.test/a.png"}],"radius":"900px","autoplay":2.5}`).HTML
	if !strings.Contains(on, `data-ag-autoplay="2.5"`) {
		t.Fatalf("autoplay 应原样输出（秒）：\n%s", on)
	}
}

func TestAuthorLabelOverridesFallback(t *testing.T) {
	out := compileDoc(t, `{"items":[{"url":"https://example.test/a.png","alt":"图"}],"radius":"900px","label":"精选作品"}`).HTML
	if !strings.Contains(out, `aria-label="精选作品"`) {
		t.Fatalf("作者填的无障碍名称应优先：\n%s", out)
	}
	if strings.Contains(out, `aria-label="图集"`) {
		t.Fatalf("作者填了名称时不该再输出兜底名：\n%s", out)
	}
}

// TestEmptyItemsRenderIncomplete 守无内容分支：作者没配 items 时按「节点配置不完整」出占位，
// 发布编译被挡住；预览里是占位区块，而不是空壳或假卡片。
func TestEmptyItemsRenderIncomplete(t *testing.T) {
	doc := []byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"ag","type":"core.arcgallery","props":{}}]}`)
	page, err := builder.ParsePage(doc)
	if err != nil {
		t.Fatalf("ParsePage: %v", err)
	}
	set, err := templates.NewComponentSet(componentRoot)
	if err != nil {
		t.Fatalf("NewComponentSet: %v", err)
	}

	preview, err := builder.Compile(page, builder.WithComponentSet(set), builder.WithCompileMode(builder.CompileModePreview))
	if err != nil {
		t.Fatalf("预览编译: %v", err)
	}
	if !strings.Contains(preview.HTML, `data-sky-incomplete="true"`) {
		t.Fatalf("无图片的节点在预览里应出「待完善」占位：\n%s", preview.HTML)
	}
	if strings.Contains(preview.HTML, "sky-ag-item") {
		t.Fatalf("预览占位不该输出卡片结构：\n%s", preview.HTML)
	}

	if _, err := builder.Compile(page, builder.WithComponentSet(set), builder.WithCompileMode(builder.CompileModePublish)); err == nil || !strings.Contains(err.Error(), "至少需要一张图片") {
		t.Fatalf("发布编译应被「至少需要一张图片」挡住，实际 %v", err)
	}
}

// TestInvalidURLRuntimeFiltered 守运行期过滤：坏地址不出卡片，整组都不可用时整块不渲染。
//
// 媒体字段（ct:"media"）在解码期就拒绝非 HTTP(S) 地址，因此这条路径要直接调 BuildView
// 才能覆盖：构建器之外（如绑定解析结果）也可能把不可用地址送进来。
func TestInvalidURLRuntimeFiltered(t *testing.T) {
	p := &arcgallery.Props{Items: []arcgallery.Item{
		{URL: "https://example.test/ok.png", Alt: "好"},
		{URL: "javascript:alert(1)", Alt: "坏"},
	}}
	view := arcgallery.BuildView("ag", p, nil)
	if !view.Visible || view.Total != 1 {
		t.Fatalf("坏地址应被过滤，剩 1 张：Visible=%v Total=%d", view.Visible, view.Total)
	}
	if view.Items[0].URL != "https://example.test/ok.png" {
		t.Fatalf("留下的应是合法地址：%+v", view.Items[0])
	}

	// 整组都不可用：整块不渲染，且不声明脚本特征。
	allBad := &arcgallery.Props{Items: []arcgallery.Item{{URL: "javascript:alert(1)"}}}
	if v := arcgallery.BuildView("ag", allBad, nil); v.Visible || v.Total != 0 {
		t.Fatalf("全部不可用时应整块省略：%+v", v)
	}
	if attrs, _ := (arcgallery.View{}).DeclareFeatures(); len(attrs) != 0 {
		t.Fatalf("不可见视图不该声明特征：%v", attrs)
	}
}

// TestEnhanceScriptInjected 守增强脚本接线：data-arcgallery 命中本包登记的 block，
// 构建期注入 initArcGalleries，且恰好一份。
func TestEnhanceScriptInjected(t *testing.T) {
	cp := compileDoc(t, fiveItems)
	out, err := builder.RenderDocument(cp)
	if err != nil {
		t.Fatalf("RenderDocument: %v", err)
	}
	if !strings.Contains(out, `runSiteEnhancements([[initArcGalleries,"[data-arcgallery]"]])`) {
		t.Fatalf("增强脚本没有初始化 initArcGalleries —— 弧面画廊在产物里是死结构")
	}
	if got := strings.Count(out, "function initArcGalleries"); got != 1 {
		t.Fatalf("画廊脚本被注入 %d 份，应恰好 1 份", got)
	}
	// 不与轮播/滑块脚本互相命中。
	for _, deny := range []string{"initImageCarousels", "initSliders"} {
		if strings.Contains(out, deny) {
			t.Fatalf("不该同时注入 %s", deny)
		}
	}
}

// TestEnhanceBlockRegistered 守登记表：feature 与函数名与脚本源一致，折叠进版本控制的产物后
// 仍能对账（产物与注册源逐字节相等，见 pkg/builder/components_manifest_test.go）。
func TestEnhanceBlockRegistered(t *testing.T) {
	var found bool
	for _, block := range core.OwnedEnhanceBlocks() {
		if len(block.Fns) == 1 && block.Fns[0] == "initArcGalleries" {
			found = true
			if len(block.Feats) != 1 || block.Feats[0] != "data-arcgallery" {
				t.Fatalf("触发特征应为 data-arcgallery，实际 %v", block.Feats)
			}
			if !strings.Contains(block.Source, "function initArcGalleries()") {
				t.Fatalf("注册的脚本源里没有 initArcGalleries 定义")
			}
		}
	}
	if !found {
		t.Fatal("initArcGalleries 没有登记增强块")
	}
}

// TestItemsParsing 守 items 的 JSON 形状：作者/编辑器写入的字段都能进视图。
func TestItemsParsing(t *testing.T) {
	var p arcgalleryProps
	if err := json.Unmarshal([]byte(fiveItems), &p); err != nil {
		t.Fatalf("解析 items 失败: %v", err)
	}
	if len(p.Items) != 5 {
		t.Fatalf("items 数 = %d, want 5", len(p.Items))
	}
	if p.Items[1].Caption != "第二件作品" || p.Items[3].Link != "/work/four" {
		t.Fatalf("字段未落到结构体：%+v", p.Items)
	}
}

// arcgalleryProps 是测试侧的最小镜像：只读取用到的字段，避免为测试导出内部别名。
type arcgalleryProps struct {
	Items []struct {
		URL     string `json:"url"`
		Alt     string `json:"alt"`
		Caption string `json:"caption"`
		Link    string `json:"link"`
	} `json:"items"`
}

const responsiveGallery = `{"id":"ag","type":"core.arcgallery","props":{"cardWidth":"185px","items":[
{"url":"https://cdn.test/storage/coffee.jpg","alt":"咖啡","link":"/coffee"},
{"url":"https://cdn.test/storage/coffee.jpg","alt":"重复展示"},
{"url":"https://cdn.test/storage/cup.png","alt":"咖啡杯"},
{"url":"https://example.test/outside.jpg","alt":"外部图片"}
]}}`

func TestGalleryRespectsExplicitHeroAndBatchesCandidates(t *testing.T) {
	const hero = `{"id":"hero","type":"core.image","props":{"src":"https://cdn.test/storage/hero.jpg","alt":"主图","loading":"off","fetchPriority":"high"}}`
	const heading = `{"id":"intro","type":"core.heading","props":{"text":"咖啡精选"}}`
	for _, tc := range []struct {
		roots       string
		galleryHigh bool
	}{
		{hero + "," + responsiveGallery, false},
		{heading + "," + responsiveGallery, true},
		{responsiveGallery, true},
	} {
		calls := 0
		page, err := compileRoots(t, tc.roots, builder.WithCompileMode(builder.CompileModePublish), builder.WithAssetBatchProbe(func(urls []string) (map[string][]core.AssetVariant, error) {
			calls++
			if strings.Join(urls, ",") != "https://cdn.test/storage/coffee.jpg,https://cdn.test/storage/cup.png,https://example.test/outside.jpg" {
				t.Fatalf("批量候选顺序或去重错误：%v", urls)
			}
			return map[string][]core.AssetVariant{
				urls[0]: {{URL: "https://cdn.test/storage/coffee-320.jpg", Width: 320, Height: 240, OriginalWidth: 1200, OriginalHeight: 900}, {URL: "https://cdn.test/storage/coffee-640.jpg", Width: 640, Height: 480}},
				urls[1]: {{WebPURL: "https://cdn.test/storage/cup.webp", Width: 700, Height: 700}},
			}, nil
		}), builder.WithAssetProbe(func(url string) []core.AssetVariant {
			if url != "https://cdn.test/storage/hero.jpg" {
				t.Fatalf("不应逐图查询：%s", url)
			}
			return nil
		}))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(page.HTML, `fetchpriority="high"`) != 1 || strings.Count(page.HTML, `loading="eager"`) != 1 {
			t.Fatalf("首屏只应有一张高优先级图片，画廊是否优先 %v：%s", tc.galleryHigh, page.HTML)
		}
		if calls != 1 {
			t.Fatalf("图片批次 %d，期望 1", calls)
		}
		_, gallery, ok := strings.Cut(page.HTML, `data-arcgallery="ag"`)
		if !ok || strings.Contains(gallery, `fetchpriority="high"`) != tc.galleryHigh {
			t.Fatalf("首屏归属错误：%s", page.HTML)
		}
		const sizes = `(max-width: 767px) min(64vw, 185px), 185px`
		lazyCount := 2
		if tc.galleryHigh {
			lazyCount = 1
		}
		if strings.Count(gallery, `srcset="https://cdn.test/storage/coffee-320.jpg 320w, https://cdn.test/storage/coffee-640.jpg 640w"`) != 2 ||
			strings.Count(gallery, `width="1200" height="900"`) != 2 ||
			strings.Count(gallery, `sizes="auto, `+sizes+`"`) != lazyCount ||
			strings.Count(gallery, `sizes="`+sizes+`"`) != 2-lazyCount ||
			!strings.Contains(gallery, `<source type="image/webp" srcset="https://cdn.test/storage/cup.webp">`) ||
			!strings.Contains(gallery, `src="https://cdn.test/storage/cup.png"`) ||
			!strings.Contains(gallery, `src="https://example.test/outside.jpg"`) ||
			strings.Count(gallery, `sizes="`) != 2 {
			t.Fatalf("响应式卡片与原图回退错误：%s", gallery)
		}
	}
}

func TestGalleryBatchFailureStopsCompilation(t *testing.T) {
	failure := errors.New("读取图片变体失败")
	_, err := compileRoots(t, responsiveGallery, builder.WithCompileMode(builder.CompileModePublish), builder.WithAssetBatchProbe(func([]string) (map[string][]core.AssetVariant, error) { return nil, failure }))
	if !errors.Is(err, failure) {
		t.Fatalf("批量探测错误丢失：%v", err)
	}
}
