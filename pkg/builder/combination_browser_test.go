//go:build uitest

package builder

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go_wp/internal/templates"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/test/browser"
)

// combinationDoc 把会互相影响的组件放进同一张发布页：目录分页、锚点、页签、表单和浮层。
func combinationDoc() string {
	paragraph := `<p>正文段落用于检查长文与侧栏的比例、行宽和换行。同一个页面里还有两张动态商品列表，它们各自维护分页，不能互相覆盖。</p>`
	list := func(id, pageSize string) string {
		return fmt.Sprintf(`{"id":%q,"type":"core.productList","props":{"dataMode":"collection","collectionSource":"content:product","filterStatus":"published","layout":"grid","columns":"%s","columnsTablet":"2","columnsMobile":"1","pageSize":%s,"titleField":"item.name","imageField":"item.images","priceField":"item.priceRange","linkField":"item.url"}}`,
			id, map[bool]string{true: "2", false: "3"}[id == "list-narrow"], pageSize)
	}
	return `{"settings":{"layout":{"mode":"full"},"seo":{"title":"组合页面验收"}},"root":[
	{"id":"site-header","type":"core.container","props":{"tag":"header","advanced":{"position":{"desktop":"sticky"},"offsetYDir":{"desktop":"top"},"offsetY":{"desktop":"0px"},"backgroundColor":{"desktop":"#ffffff"},"zIndex":20,"padding":{"desktop":{"top":"12px","right":"24px","bottom":"12px","left":"24px"}}},"layout":{"engine":"flex","flex":{"direction":"row","justify":"between","align":"center","wrap":true,"gap":"12px"}}},"children":[
		{"id":"brand","type":"core.heading","props":{"text":"组合页面验收","tag":"h2"}},
		{"id":"site-nav","type":"core.nav","props":{"items":[{"label":"商品","url":"#catalog-wide"},{"label":"文章","url":"#article-start"}],"mobileCollapse":true}}
	]},
	{"id":"page-body","type":"core.container","props":{"tag":"main","layout":{"engine":"flex","flex":{"direction":"column","gap":"32px"}},"advanced":{"padding":{"desktop":{"top":"24px","right":"24px","bottom":"24px","left":"24px"},"mobile":{"top":"16px","right":"12px","bottom":"16px","left":"12px"}}}},"children":[
		{"id":"hero","type":"core.heading","props":{"text":"真实组件组合","tag":"h1","subtitle":"多实例目录、页签、浮层与表单在同一页"}},
		{"id":"split","type":"core.container","props":{"tag":"div","layout":{"engine":"grid","grid":{"preset":{"desktop":"1.5-1"},"columnGap":{"desktop":"24px"},"rowGap":{"desktop":"24px"}}}},"children":[
			{"id":"article","type":"core.container","props":{"tag":"article","anchorId":"article-start","layout":{"engine":"flex","flex":{"direction":"column","gap":"16px"}}},"children":[
				{"id":"article-title","type":"core.heading","props":{"text":"长文与侧栏","tag":"h2"}},
				{"id":"article-body","type":"core.text","props":{"mode":"richtext","text":"` + strings.Repeat(paragraph, 8) + `"}},
				{"id":"article-tabs","type":"core.tabs","props":{"tabs":[{"label":"参数"},{"label":"评价"}]},"children":[
					{"id":"tab-a","type":"core.text","props":{"text":"参数内容"}},
					{"id":"tab-b","type":"core.text","props":{"text":"评价内容"}}
				]}
			]},
			{"id":"aside","type":"core.container","props":{"tag":"aside","layout":{"engine":"flex","flex":{"direction":"column","gap":"16px"}}},"children":[
				{"id":"aside-title","type":"core.heading","props":{"text":"侧栏推荐","tag":"h2"}},
				` + list("list-narrow", "4") + `
			]}
		]},
		{"id":"catalog-section","type":"core.container","props":{"tag":"section","anchorId":"catalog-wide","layout":{"engine":"flex","flex":{"direction":"column","gap":"16px"}}},"children":[
			{"id":"catalog-title","type":"core.heading","props":{"text":"全部商品","tag":"h2"}},
			` + list("list-wide", "12") + `
		]},
		{"id":"layers","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"row","wrap":true,"gap":"12px"}}},"children":[
			{"id":"dlg-a","type":"core.dialog","props":{"trigger":"打开提示","title":"提示","content":"第一层内容","closeText":"关闭"}},
			{"id":"dlg-b","type":"core.dialog","props":{"trigger":"打开确认","title":"确认","content":"第二层内容","closeText":"关闭"}},
			{"id":"sheet","type":"core.bottomsheet","props":{"trigger":"打开筛选","title":"筛选","content":"选择条件","closeText":"关闭"}},
			{"id":"drawer-open","type":"core.button","props":{"text":"打开抽屉","action":"anchor","value":"drawer-trigger"}},
			{"id":"drawer","type":"core.container","props":{"tag":"div","drawer":{"enabled":true,"side":"right","triggerId":"drawer-trigger","overlay":true}},"children":[{"id":"drawer-text","type":"core.text","props":{"text":"抽屉内容"}}]}
		]},
		{"id":"forms","type":"core.container","props":{"tag":"section","layout":{"engine":"grid","grid":{"preset":{"desktop":"1-1.5"},"columnGap":{"desktop":"24px"},"rowGap":{"desktop":"24px"}}}},"children":[
			{"id":"form-a","type":"core.form","props":{"submitLabel":"提交 A","fields":[
				{"type":"select","label":"方式","name":"channel","options":[{"value":"mail","label":"邮件"},{"value":"phone","label":"电话"}]},
				{"type":"tel","label":"电话","name":"phone","showIfField":"channel","showIfValue":"phone"},
				{"type":"text","label":"姓名","name":"name"}
			]}},
			{"id":"form-b","type":"core.form","props":{"submitLabel":"提交 B","fields":[
				{"type":"select","label":"方式","name":"channel","options":[{"value":"mail","label":"邮件"},{"value":"phone","label":"电话"}]},
				{"type":"tel","label":"电话","name":"phone","showIfField":"channel","showIfValue":"phone"},
				{"type":"text","label":"姓名","name":"name"}
			]}}
		]},
		{"id":"floaters","type":"core.container","props":{"tag":"div"},"children":[
			{"id":"cookie","type":"core.cookiebanner","props":{"text":"本站使用 Cookie","acceptText":"同意","rejectText":"拒绝","position":"bottom","storageKey":"combo-ck"}},
			{"id":"fab","type":"core.fabmenu","props":{"mainLabel":"快捷操作","actions":[{"label":"回到商品","url":"#catalog-wide"},{"label":"外链","url":"https://example.com/x"}]}}
		]}
	]}
]}`
}

// singleCatalogDoc 是单目录对照页：唯一的目录仍应把分页写进地址栏。
func singleCatalogDoc() string {
	return `{"settings":{"layout":{"mode":"full"},"seo":{"title":"单目录对照"}},"root":[
	{"id":"single-title","type":"core.heading","props":{"text":"单目录","tag":"h1"}},
	{"id":"list-single","type":"core.productList","props":{"dataMode":"collection","collectionSource":"content:product","filterStatus":"published","layout":"grid","columns":"3","pageSize":12,"titleField":"item.name","imageField":"item.images","priceField":"item.priceRange","linkField":"item.url"}}
]}`
}

// TestBuilderCombinationBrowser 在同一发布页验证多实例隔离、分页互不影响、浮层顺序和布局断点。
func TestBuilderCombinationBrowser(t *testing.T) {
	dir := t.TempDir()
	if keep := os.Getenv("GOWP_COMBO_DIR"); keep != "" {
		dir = keep
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	doc := ParseDocumentForTest(t, combinationDoc())
	common := []CompileOption{WithComponentSet(frontendComponentSet(t)), WithUISources(realUISources(t)),
		WithUIStyle(templates.UICSS()), WithEnhanceSource(crosscheckEnhanceSource(t))}
	compileTo := func(doc *Page, name string, mode CompileMode) {
		ctx := fieldContractContext()
		opts := append(common, WithCompileMode(mode), WithContext(t.Context()), WithProjectID(ctx.ProjectID),
			WithLanguage(ctx.Lang), WithLocaleLinks(ctx.Locales), WithCurrentPath("/combo"),
			WithContentResolver(ctx.Content), WithCollectionResolver(ctx.Collection), WithProductDataSource(ctx.Product),
			WithBlockResolver(ctx.Block), WithNavigationResolver(ctx.Navigation),
			WithCheckoutCountries(ctx.Checkout.Countries), WithArchiveEntity("product", "product-1"))
		cp, err := Compile(doc, opts...)
		if err != nil {
			t.Fatalf("%s %s 编译失败: %v", name, mode, err)
		}
		if err := os.WriteFile(filepath.Join(dir, name+"-"+string(mode)+".html"), []byte(renderOrFatal(t, cp)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, mode := range []CompileMode{CompileModePreview, CompileModePublish} {
		compileTo(doc, "page", mode)
	}
	compileTo(ParseDocumentForTest(t, singleCatalogDoc()), "single", CompileModePublish)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "testdata/combination_browser.py", dir)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("组合页浏览器验收失败：%v\n%s", err, stderr.String())
	}
	var result struct {
		Samples []struct {
			Width int64
			Audit browser.QualityReport
		}
		Metrics map[string]any
	}
	if err := json.Unmarshal(out, &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Samples) != 3 {
		t.Fatalf("组合页三视口采样不完整：%d", len(result.Samples))
	}
	seen := map[int64]bool{}
	for _, s := range result.Samples {
		if seen[s.Width] || s.Audit.Coverage["space"] < 2 || s.Audit.Coverage["content"] == 0 {
			t.Fatalf("%dpx 组合页视觉采样为空或重复", s.Width)
		}
		seen[s.Width] = true
		s.Audit.LogQuality(t, "/combined", s.Width, "site", fmt.Sprintf("combination/combined-%d.png", s.Width))
	}
	stats, err := json.Marshal(result.Metrics)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("COMBO-SWEEP %s", stats)
}

// ParseDocumentForTest 只在组合页测试中使用解析入口，避免测试直接拼半成品 Page。
func ParseDocumentForTest(t *testing.T, doc string) *Page {
	t.Helper()
	page, err := ParsePage([]byte(doc))
	if err != nil {
		t.Fatalf("组合页文档解析失败: %v", err)
	}
	return page
}
