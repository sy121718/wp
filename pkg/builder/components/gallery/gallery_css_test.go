package gallery

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestGalleryCSSGridColumns(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{Mode: LayoutGrid}, &b)
	out := b.String()
	if !strings.Contains(out, ".sky-c-t {\n  display: grid;\n  grid-template-columns: repeat(4, minmax(0, 1fr));") {
		t.Errorf("桌面端应兜底 4 列:\n%s", out)
	}
	for _, bp := range []string{"@media (max-width: 1024px)", "@media (max-width: 767px)"} {
		if strings.Contains(out, bp) {
			t.Errorf("两端未设列数时不该产出 %s:\n%s", bp, out)
		}
	}

	var full core.CSSBuckets
	compileCSS("t", &Props{Mode: LayoutGrid, Grid: Grid{Columns: Columns{Desktop: 3, Tablet: 2, Mobile: 1}}}, &full)
	fullOut := full.String()
	for _, want := range []string{
		"grid-template-columns: repeat(3, minmax(0, 1fr));",
		"@media (max-width: 1024px) {",
		"grid-template-columns: repeat(2, minmax(0, 1fr));",
		"@media (max-width: 767px) {",
		"grid-template-columns: repeat(1, minmax(0, 1fr));",
	} {
		if !strings.Contains(fullOut, want) {
			t.Errorf("产物缺少 %q\n%s", want, fullOut)
		}
	}
}

func TestGalleryCSSMediaShrinksInsideGrid(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{Mode: LayoutGrid}, &b)
	for _, want := range []string{"min-width: 0;", "max-width: 100%;", "height: auto;"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("图库收缩契约缺少 %q", want)
		}
	}
}

func TestGalleryCSSCarouselSlides(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{Mode: LayoutCarousel, Carousel: Carousel{SlidesPerView: SlidesPerView{Desktop: 3, Tablet: 2, Mobile: 1}}}, &b)
	out := b.String()
	for _, want := range []string{
		"flex: 0 0 33.333%;",
		"flex: 0 0 50.000%;",
		"flex: 0 0 100.000%;",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("产物缺少 %q\n%s", want, out)
		}
	}

	var solo core.CSSBuckets
	compileCSS("t", &Props{Mode: LayoutCarousel}, &solo)
	soloOut := solo.String()
	if !strings.Contains(soloOut, "flex: 0 0 100.000%;") {
		t.Errorf("未设 slidesPerView 时桌面应兜底单屏一张:\n%s", soloOut)
	}
	if strings.Contains(soloOut, "@media (max-width: 767px)") {
		t.Errorf("未设手机端张数时不该产出手机档:\n%s", soloOut)
	}
}

func TestGalleryCSSHoverBranches(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{Hover: Hover{Overlay: "dark"}}, &b)
	out := b.String()
	if !strings.Contains(out, "transition: transform var(--sky-tr-duration, 200ms) var(--sky-easing, ease-out), box-shadow var(--sky-tr-duration, 200ms) var(--sky-easing, ease-out), filter var(--sky-tr-duration, 200ms) var(--sky-easing, ease-out);") {
		t.Errorf("开遮罩后应有过渡声明（时长取默认 300ms）:\n%s", out)
	}
	if !strings.Contains(out, ".sky-c-t .gi::after {") || !strings.Contains(out, "background: rgba(0,0,0,0.35);") {
		t.Errorf("深色遮罩的 ::after 覆盖层缺失:\n%s", out)
	}
	if strings.Contains(out, ".sky-c-t .gi:hover {\n") {
		t.Errorf("未开缩放与阴影加深时不该产出 .gi:hover 规则:\n%s", out)
	}

	var scaleOnly core.CSSBuckets
	compileCSS("t", &Props{Hover: Hover{Scale: "1.05", Duration: "200ms"}}, &scaleOnly)
	scaleOut := scaleOnly.String()
	if !strings.Contains(scaleOut, ".sky-c-t .gi:hover {\n  transform: scale(1.05);") {
		t.Errorf("缩放规则缺失:\n%s", scaleOut)
	}
	if strings.Contains(scaleOut, "::after") {
		t.Errorf("未开遮罩时不该产出覆盖层:\n%s", scaleOut)
	}
}

func TestGalleryCSSContainerQuery(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{Mode: LayoutGrid}, &b)
	if strings.Contains(b.String(), "@container") {
		t.Errorf("容器查询不该混进基础样式:\n%s", b.String())
	}
	want := "@supports (container-type: inline-size) {\n@layer sky-auto {\n@container (width < 400px) {\n  .sky-c-t {"
	if !strings.Contains(b.ContainerQueryCSS(), want) {
		t.Errorf("容器查询应落在 sky-auto 层，缺少 %q\n%s", want, b.ContainerQueryCSS())
	}
}

func TestGalleryInspectorControlsAndCustomOverlay(t *testing.T) {
	controls, err := core.ParseControls(&Props{})
	if err != nil {
		t.Fatalf("ParseControls 失败: %v", err)
	}
	byKey := map[string]core.Control{}
	for _, c := range controls {
		byKey[c.Key] = c
	}

	gridKeys := []string{
		"grid.columns.desktop", "grid.columns.tablet", "grid.columns.mobile",
		"grid.columnGap", "grid.rowGap",
	}
	for _, k := range gridKeys {
		ctl, ok := byKey[k]
		if !ok {
			t.Fatalf("缺少网格控件 %q", k)
		}
		if ctl.Section != "layout" || ctl.Label == "" || core.ShowIfExpr(ctl.ShowIf) != "mode:grid" {
			t.Errorf("网格控件 %s 声明不符: %+v", k, ctl)
		}
		if strings.HasPrefix(k, "grid.columns.") && !ctl.Numeric {
			t.Errorf("%s 应标记为 Numeric 整型枚举", k)
		}
	}

	carouselKeys := []string{
		"carousel.autoplay", "carousel.interval", "carousel.infinite", "carousel.pauseOnHover",
		"carousel.slidesPerView.desktop", "carousel.slidesPerView.tablet", "carousel.slidesPerView.mobile",
		"carousel.arrows", "carousel.dots", "carousel.firstEagerOff",
	}
	for _, k := range carouselKeys {
		ctl, ok := byKey[k]
		if !ok {
			t.Fatalf("缺少轮播控件 %q", k)
		}
		if ctl.Label == "" || core.ShowIfExpr(ctl.ShowIf) != "mode:carousel" {
			t.Errorf("轮播控件 %s 声明不符: %+v", k, ctl)
		}
	}

	for _, k := range []string{
		"hover.scale", "hover.overlay", "hover.deepen", "hover.duration",
		"binding.field", "binding.fallback", "binding.placeholder",
		"radius", "borderWidth", "borderColor", "defaultLink",
	} {
		ctl, ok := byKey[k]
		if !ok || ctl.Label == "" {
			t.Errorf("控件 %s 缺失或无中文标签: %+v", k, ctl)
		}
	}

	// 验证自定义遮罩颜色在校验与 CSS 编译中均合法生效。
	p := &Props{
		Items: []Item{{URL: "https://example.com/1.jpg"}},
		Hover: Hover{Overlay: "rgba(17,24,39,0.5)", Scale: "1.05", Deepen: true, Duration: "250ms"},
	}
	if err := core.ValidateSpec(p, "g1"); err != nil {
		t.Fatalf("ValidateSpec 失败: %v", err)
	}
	if err := validateExtra(p, "g1"); err != nil {
		t.Fatalf("validateExtra 失败: %v", err)
	}
	var b core.CSSBuckets
	compileCSS("g1", p, &b)
	if !strings.Contains(b.String(), "background: rgba(17,24,39,0.5);") {
		t.Errorf("自定义遮罩颜色未写入 CSS:\n%s", b.String())
	}
}
