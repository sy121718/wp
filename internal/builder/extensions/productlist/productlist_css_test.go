package productlist

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func listCSSFor(p *Props) string {
	var b core.CSSBuckets
	compileCSS("t", p, &b)
	return b.String()
}

func listRuleText(t *testing.T, css, header string) string {
	t.Helper()
	i := strings.Index(css, header)
	if i < 0 {
		t.Fatalf("产物里找不到 %q:\n%s", header, css)
	}
	depth := 0
	for j := i; j < len(css); j++ {
		switch css[j] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return css[i : j+1]
			}
		}
	}
	t.Fatalf("%q 的花括号没有闭合:\n%s", header, css)
	return ""
}

func TestProductListCSSColumnsPerMode(t *testing.T) {
	const auto = "repeat(auto-fill, minmax(min(100%, 15rem), 1fr))"
	cases := []struct {
		layout  string
		columns string
		want    string
	}{
		{"", "", auto},
		{LayoutGrid, ColumnsAuto, auto},
		{LayoutGrid, "2", "repeat(2, minmax(0, 1fr))"},
		{LayoutGrid, "3", "repeat(3, minmax(0, 1fr))"},
		{LayoutGrid, "4", "repeat(4, minmax(0, 1fr))"},
		{LayoutGrid, "7", "repeat(7, minmax(0, 1fr))"},
		{LayoutGrid, "13", auto},
		{LayoutList, "", "1fr"},
		{LayoutList, "4", "1fr"},
	}
	for _, c := range cases {
		out := listCSSFor(&Props{Layout: c.layout, Columns: c.columns})
		items := listRuleText(t, out, ".sky-c-t .sky-product-list-items {")
		if !strings.Contains(items, "grid-template-columns: var(--catalog-columns, "+c.want+");") {
			t.Errorf("layout=%q columns=%q: 期望 grid-template-columns: %s;, 实际块:\n%s", c.layout, c.columns, c.want, items)
		}
	}
}

func TestProductListCSSEmptyDeclarationsAreNotEmitted(t *testing.T) {
	for _, c := range []struct{ layout, columns string }{
		{"", ""}, {LayoutGrid, ""}, {LayoutList, ""}, {LayoutGrid, "bogus"}, {LayoutGrid, "0"},
	} {
		out := listCSSFor(&Props{Layout: c.layout, Columns: c.columns})
		if strings.Contains(out, "grid-template-columns: ;") || strings.Contains(out, "grid-template-columns:  ;") {
			t.Errorf("layout=%q columns=%q: 留下了无效声明:\n%s", c.layout, c.columns, out)
		}
		if !strings.Contains(out, "grid-template-columns: ") {
			t.Errorf("layout=%q columns=%q: 列声明整条消失 (网格会退化成单列):\n%s", c.layout, c.columns, out)
		}
	}
}

func TestProductListCSSListOnlyRules(t *testing.T) {
	grid := listCSSFor(&Props{Layout: LayoutGrid, Columns: ColumnsAuto})
	list := listCSSFor(&Props{Layout: LayoutList})

	if strings.Contains(grid, "flex-direction: row") || strings.Contains(grid, "min(40%, 12rem)") {
		t.Errorf("网格模式不该产出列表布局的规则:\n%s", grid)
	}
	if strings.Count(list, "flex-direction: row") != 1 {
		t.Errorf("列表模式应有且仅有一条横排声明:\n%s", list)
	}
	if strings.Count(list, "width: min(40%, 12rem)") != 1 {
		t.Errorf("列表模式的图片占宽上限缺失或重复:\n%s", list)
	}

	base := listRuleText(t, grid, ".sky-c-t .sky-product-list-item {")

	if !strings.Contains(base, "flex-direction: column") || !strings.Contains(base, "background: var(--sky-c-surface, #fff)") {
		t.Errorf("基础卡片规则缺失:\n%s", base)
	}

	badge := listRuleText(t, grid, ".sky-c-t .sky-product-list-discount {")
	for _, want := range []string{"position: absolute", "border-radius: 5px", "background: var(--sky-c-primary-deep, #1d4ed8)", "color: var(--sky-c-surface, #fff)", "font-weight: 600"} {
		if !strings.Contains(badge, want) {
			t.Errorf("折扣角标规则缺少 %q:\n%s", want, badge)
		}
	}

	if listCount, gridCount := strings.Count(list, " .sky-product-list-item {"), strings.Count(grid, " .sky-product-list-item {"); listCount != gridCount+1 {
		t.Errorf("列表模式应比网格模式多一条 item 规则 (list=%d grid=%d)", listCount, gridCount)
	}

	if !strings.Contains(list, `.sky-product-list-items:not([data-catalog-view="grid"]) > .sky-product-list-item`) {
		t.Fatal("访客切换网格时不应继续使用作者的横向列表样式")
	}

	mediaBase := listRuleText(t, grid, ".sky-c-t .sky-product-list-media {")
	if !strings.Contains(mediaBase, "display: block") || !strings.Contains(mediaBase, "position: relative") {
		t.Errorf("图片区基础规则缺失:\n%s", mediaBase)
	}
	if strings.Count(mediaBase, "background: var(--sky-c-surface, #fff);") != 1 ||
		strings.Count(listRuleText(t, list, ".sky-c-t .sky-product-list-media {"), "background: var(--sky-c-surface, #fff);") != 1 {
		t.Errorf("两种布局都必须保留图片区基础规则")
	}
	if listCount, gridCount := strings.Count(list, " .sky-product-list-media {"), strings.Count(grid, " .sky-product-list-media {"); listCount != gridCount+1 {
		t.Errorf("列表模式应比网格模式多一条图片区规则 (list=%d grid=%d)", listCount, gridCount)
	}
}

func TestProductListCSSMobileSingleColumn(t *testing.T) {
	grid := listCSSFor(&Props{Layout: LayoutGrid, Columns: "4"})
	mobile := listRuleText(t, grid, "@media (max-width: 767px) {")
	if !strings.Contains(mobile, ".sky-c-t .sky-product-list-items {") || !strings.Contains(mobile, "grid-template-columns: 1fr;") {
		t.Errorf("窄视口单列规则不在 mobile 桶:\n%s", mobile)
	}
	if !strings.Contains(mobile, ".sky-c-t .sky-product-list-layout {") || !strings.Contains(mobile, "flex-direction: column;") {
		t.Errorf("窄视口下筛选栏没有折到上方:\n%s", mobile)
	}

	if strings.Count(grid, "grid-template-columns: 1fr;") != 1 {
		t.Errorf("1fr 应只出现一次 (mobile 覆盖), 实际:\n%s", grid)
	}

	if list := listCSSFor(&Props{Layout: LayoutList}); strings.Count(list, "grid-template-columns: 1fr;") != 1 || !strings.Contains(list, "grid-template-columns: var(--catalog-columns, 1fr);") {
		t.Errorf("列表模式期望 desktop + mobile 各一条 1fr:\n%s", list)
	}
}

func TestProductListCSSTouchGovernance(t *testing.T) {
	out := listCSSFor(&Props{})
	if !strings.Contains(out, "@media (hover: hover) {\n  .sky-c-t .sky-product-list-item:hover {") || !strings.Contains(out, "--product-link-decoration: underline;") {
		t.Errorf("卡片悬停链接反馈未进 (hover: hover) 桶:\n%s", out)
	}
	lastHover := strings.LastIndex(out, "@media (hover: hover) {")
	if lastHover < 0 {
		t.Fatalf("缺少 (hover: hover) 媒体查询:\n%s", out)
	}
	depth := 0
	end := -1
	for i := lastHover; i < len(out); i++ {
		if out[i] == '{' {
			depth++
		} else if out[i] == '}' {
			depth--
			if depth == 0 {
				end = i + 1
				break
			}
		}
	}
	if end < 0 {
		t.Fatalf("未找到闭合括号:\n%s", out[lastHover:])
	}
	rest := out[end:]
	if !strings.Contains(rest, "opacity: .88;") {
		t.Errorf("按压反馈缺失:\n%s", rest)
	}
	if strings.Contains(rest, "@media") {
		t.Errorf("按压反馈被包进了媒体查询 (触屏上会失效):\n%s", rest)
	}
	if strings.Contains(out, "(hover: none)") {
		t.Errorf("触屏等价形态由 @active 承担, 不该另出 (hover: none) 块:\n%s", out)
	}
}

func TestProductListCSSScopeIsScoped(t *testing.T) {
	for _, p := range []*Props{{}, {Layout: LayoutList, Columns: "3"}} {
		out := listCSSFor(p)
		if strings.Contains(out, "&") {
			t.Errorf("产物里残留未替换的 &: %s", out)
		}
		if strings.Contains(out, ".sky-c-t .sky-c-t") {
			t.Errorf("作用域前缀被拼了两次: %s", out)
		}
		for _, line := range strings.Split(out, "\n") {
			if line == "" || strings.HasPrefix(line, " ") || strings.HasPrefix(line, "@") || !strings.HasSuffix(line, "{") {
				continue
			}
			if !strings.HasPrefix(line, ".sky-c-t") {
				t.Errorf("规则 %q 未带实例作用域前缀 (样式会泄漏到全站)", line)
			}
		}
	}
}

func TestProductListCSSTmplVariableContract(t *testing.T) {
	fullVars := map[string]string{
		"isList": "", "isCarousel": "", "hasPager": "", "cols": "1fr", "carouselCols": "4", "carouselTablet": "", "carouselMobile": "", "carouselGapTablet": "", "carouselGapMobile": "",
		"colsTablet": "", "colsMobile": "1fr", "countMobile": "1", "countTablet": "", "countDesktop": "auto", "staggerDesktop": "1", "staggerTablet": "1", "staggerMobile": "1", "gap": "", "imgRatio": "", "objectFit": "contain", "cropImage": "", "whiteImage": "1",
		"titleLines": "", "cardBg": "", "cardRadius": "", "priceColor": "",
		"skinBordered": "", "skinMinimal": "", "skinCompact": "", "skinSplit": "", "skinOverlay": "", "skinInset": "", "skinBar": "", "skinJournal": "", "skinRail": "", "skinReveal": "", "showOptions": "", "skinCentered": "", "hoverSecond": "", "plainCard": "",
	}
	bad := []struct {
		name string
		vars map[string]string
	}{
		{"缺 cols", map[string]string{"isList": "1"}},
		{"缺 isList", map[string]string{"cols": "1fr"}},
		{"两个都缺", map[string]string{}},
		{"多提供变量", map[string]string{
			"isList": "", "isCarousel": "", "hasPager": "", "cols": "1fr", "carouselCols": "4", "carouselTablet": "", "carouselMobile": "", "carouselGapTablet": "", "carouselGapMobile": "",
			"colsTablet": "", "colsMobile": "1fr", "countMobile": "1", "countTablet": "", "countDesktop": "auto", "staggerDesktop": "1", "staggerTablet": "1", "staggerMobile": "1", "gap": "", "imgRatio": "", "objectFit": "contain", "cropImage": "", "whiteImage": "1",
			"titleLines": "", "cardBg": "", "cardRadius": "", "priceColor": "",
			"skinBordered": "", "skinMinimal": "", "skinCompact": "", "skinSplit": "", "skinOverlay": "", "skinInset": "", "skinBar": "", "skinJournal": "", "skinRail": "", "skinReveal": "", "showOptions": "", "skinCentered": "", "hoverSecond": "", "plainCard": "",
			"extra": "1",
		}},
	}
	for _, c := range bad {
		t.Run(c.name, func(t *testing.T) {
			var b core.CSSBuckets
			if err := core.ApplyComponentCSSTmpl(&b, ".x", productListCSS, c.vars); err == nil {
				t.Errorf("应当报错但通过了: vars=%v", c.vars)
			}
		})
	}
	var b core.CSSBuckets
	if err := core.ApplyComponentCSSTmpl(&b, ".x", productListCSS, fullVars); err != nil {
		t.Errorf("变量齐备时不该报错: %v", err)
	}
}

func BenchmarkProductDefaultCSS(b *testing.B) {
	p := &Props{}
	b.ReportAllocs()
	defer b.ReportMetric(float64(len(listCSSFor(p))), "css-bytes")
	for b.Loop() {
		_ = listCSSFor(p)
	}
}

func TestProductListOnlyEmitsEnabledControls(t *testing.T) {
	for _, p := range []*Props{{}, {DataMode: DataModeCollection}, {DataMode: DataModeStatic, Filters: "categories"}} {
		css := listCSSFor(p)
		for _, unwanted := range []string{".sky-product-list-tree", ".sky-product-list-quick", "sky-fade-in-up", "animation-delay", ".sky-product-list-thumb"} {
			if strings.Contains(css, unwanted) {
				t.Errorf("基础卡片不应带 %s", unwanted)
			}
		}
		for _, want := range []string{"overflow-wrap: anywhere", ".sky-product-list-body:first-child", "font-variant-numeric: tabular-nums", "aspect-ratio: 4 / 3"} {
			if !strings.Contains(css, want) {
				t.Errorf("基础卡片缺少 %s", want)
			}
		}
	}
	for _, p := range []*Props{{Filters: "categories"}, {Toolbar: "columns"}, {PriceBounds: "0,100"}} {
		p.DataMode = DataModeCollection
		css := listCSSFor(p)
		if !strings.Contains(css, ".sky-c-t .sky-product-list-tree") || strings.Contains(css, ".sky-product-list-quick") {
			t.Errorf("启用目录控件时只应带目录样式，配置为 %+v", p)
		}
	}
	quick := listCSSFor(&Props{QuickView: true})
	if !strings.Contains(quick, ".sky-c-t .sky-product-list-quick-dialog") || strings.Contains(quick, ".sky-product-list-tree") {
		t.Error("快速预览应独立加载弹窗样式")
	}
	if html := renderProductList(t, View{Cards: []CardView{{Title: "长商品名", HasTitle: true, TitleTag: "h3"}}}); !strings.Contains(html, "长商品名") || strings.Contains(html, "data-catalog-card") || strings.Contains(html, "<img") {
		t.Errorf("静态无图商品应保留标题并省略动态模板和空图: %s", html)
	}
}

func TestProductListAuthorStylesTakePriority(t *testing.T) {
	css := listCSSFor(&Props{Layout: LayoutCarousel, Columns: "3", Gap: "11px", CardSkin: "bordered", CardRadius: "3px"})
	if strings.LastIndex(css, "border-radius: 3px;") <= strings.LastIndex(css, "border-radius: var(--sky-radius-xl, 12px);") {
		t.Error("自定义圆角应覆盖皮肤的圆角")
	}
	for _, want := range []string{"--sky-product-gap: 11px", "(3 - 1) * var(--sky-product-gap)", "100% - var(--sky-product-gap)"} {
		if !strings.Contains(css, want) {
			t.Errorf("轮播间距与卡片宽度应使用同一设置，缺少 %s", want)
		}
	}
}

func TestProductImageFit(t *testing.T) {
	for _, layout := range []string{LayoutGrid, LayoutList, LayoutPagedGrid, LayoutCarousel} {
		t.Run(layout, func(t *testing.T) {
			css := listCSSFor(&Props{Layout: layout, HoverSecondImage: true})
			for _, want := range []string{"object-fit: contain;", "aspect-ratio: 4 / 3;", "img-main:not(:last-child)", "img-alt"} {
				if !strings.Contains(css, want) {
					t.Errorf("商品完整显示缺少 %s", want)
				}
			}
			if !strings.Contains(listRuleText(t, css, ".sky-c-t .sky-product-list-media {"), "background: var(--sky-c-surface, #fff);") {
				t.Error("默认图片区应跟随主题，保留无主题时的白色兜底")
			}
			if strings.Contains(css, "scale(1.06)") || strings.Contains(css, "object-fit: cover;") {
				t.Error("完整显示时悬停不应裁切商品")
			}
			css = listCSSFor(&Props{Layout: layout, ObjectFit: "cover", ImageRatio: "3/4", CardBg: "#abcdef", QuickView: true})
			if !strings.Contains(css, "object-fit: cover;") || !strings.Contains(css, "aspect-ratio: 3 / 4;") || !strings.Contains(css, "scale(1.06)") || strings.Contains(listRuleText(t, css, ".sky-c-t .sky-product-list-media {"), "background:") {
				t.Error("铺满模式应保留比例、背景与悬停效果")
			}
			if quick := listRuleText(t, css, ".sky-c-t .sky-product-list-quick-image {"); !strings.Contains(quick, "object-fit: contain;") {
				t.Error("快速预览应继续显示完整图片")
			}
		})
	}
	if err := validateExtra(&Props{TitleField: "item.name", ObjectFit: "fill"}, ""); err == nil {
		t.Error("不支持的填充方式应拒绝")
	}
}

func TestProductImageFitControl(t *testing.T) {
	controls, err := core.ParseControls(&Props{})
	if err != nil {
		t.Fatal(err)
	}
	for i, ctl := range controls {
		if ctl.Key != "objectFit" {
			continue
		}
		if i == 0 || controls[i-1].Key != "imageRatio" || ctl.Section != "style" || ctl.Default != "contain" {
			t.Fatalf("图片填充方式应紧随比例，默认完整显示: %+v", ctl)
		}
		if len(ctl.Options) != 2 || ctl.Options[0].Value != "contain" || ctl.Options[0].Label != "完整" || ctl.Options[1].Value != "cover" || ctl.Options[1].Label != "铺满" {
			t.Fatalf("填充方式应提供完整和铺满: %+v", ctl.Options)
		}
		return
	}
	t.Fatal("缺少图片填充方式")
}

func TestProductGallerySkins(t *testing.T) {
	for _, skin := range []string{"minimal", "split", "centered"} {
		css := listCSSFor(&Props{CardSkin: skin, Layout: LayoutGrid, QuickView: true})
		for mode, rule := range map[string]string{"split": "flex: 1 1 10em;", "centered": "padding: 16px 10px;"} {
			if strings.Contains(css, rule) != (mode == skin) {
				t.Errorf("%s 皮肤的 %s 规则不匹配", skin, mode)
			}
		}
	}
}

func TestProductCardVariants(t *testing.T) {
	item := map[string]any{"subtitle": "棉麻混纺", "options": `[{"key":"size","name":"尺寸","values":[{"key":"m","label":"中号"},{"key":"l","label":"大号"}]}]`, "variants": `[{"id":"a","price":"10","options":{"size":"m"},"enabled":true},{"id":"b","price":"20","options":{"size":"l"},"enabled":false}]`}
	for _, skin := range []string{"inset", "overlay", "bar", "journal", "rail", "reveal"} {
		props := &Props{CardSkin: skin, ShowOptions: true}
		card := cardViewOf(props, item, nil)
		if len(card.OptionLabels) != 1 || card.OptionLabels[0] != "中号" {
			t.Fatalf("%s 标签不符 %+v", skin, card)
		}
		if (skin == "journal" || skin == "reveal") != (card.Subtitle != "") {
			t.Fatal(skin)
		}
		css := listCSSFor(props)
		if css == "" || strings.Contains(css, ".sky-product-list-quick-dialog") != (skin == "bar") {
			t.Fatalf("%s 的快览样式错误", skin)
		}
	}
	if err := validateExtra(&Props{CardSkin: "unknown"}, ""); err == nil {
		t.Fatal("未拒绝未知皮肤")
	}
}
