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
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/test/browser"
)

// 复用真实 Jet 字段契约的样本。需要上下文的组件选可发布的有内容分支，而不是编辑占位。
func browserFixture(t *testing.T, typ string) templateFieldFixture {
	t.Helper()
	preferred := map[string]string{
		"core.text": "text-rich", "core.entityExtraSlot": "entityextraslot-expanded", "core.table": "table-full", "core.form": "form-fields",
		"core.cartIcon": "carticon-inline", "core.orderList": "orderlist-title", "core.productList": "productlist-cards",
		"core.languages": "languages-code", "core.image": "image-lightbox", "core.slider": "slider-autoplay",
		"core.button": "button-external-blank", "core.productSelector": "productselector", "core.searchResults": "searchresults-placeholder",
	}
	for _, f := range templateFieldFixtures {
		if f.typ != typ || (preferred[typ] != "" && preferred[typ] != f.name) {
			continue
		}
		// 只检查本地封面与播放入口，不请求第三方流媒体。
		if typ == "core.video" {
			f.props = `{"url":"https://example.test/v.mp4","poster":"https://example.test/p.jpg","lightbox":true}`
		}
		// 字段测试直接调用 BuildView，页面编译还要经过媒体地址校验。
		f.props = strings.ReplaceAll(f.props, `"/a.jpg"`, `"https://example.test/a.jpg"`)
		f.props = strings.ReplaceAll(f.props, `"/b.jpg"`, `"https://example.test/b.jpg"`)
		return f
	}
	t.Fatalf("%s 缺少可发布的浏览器样本", typ)
	return templateFieldFixture{}
}

// TestBuilderComponentBrowser 以生产注册表为清单，验证预览、发布和各视口的独立组件输出。
func TestBuilderComponentBrowser(t *testing.T) {
	dir := t.TempDir()
	types := core.Types()
	if len(types) == 0 {
		t.Fatal("组件注册表为空")
	}
	common := []CompileOption{WithComponentSet(frontendComponentSet(t)), WithUISources(realUISources(t)),
		WithUIStyle(templates.UICSS()), WithEnhanceSource(crosscheckEnhanceSource(t))}
	for _, typ := range types {
		t.Run(typ, func(t *testing.T) {
			f := browserFixture(t, typ)
			for _, mode := range []CompileMode{CompileModePreview, CompileModePublish} {
				ctx := fieldContractContext()
				if f.mutate != nil {
					f.mutate(ctx)
				}
				page := frontendPage(t, "["+fixtureDoc(f)+"]")
				collector := &DegradeCollector{}
				opts := append(common, WithCompileMode(mode), WithDegradeCollector(collector), WithContext(t.Context()),
					WithProjectID(ctx.ProjectID), WithLanguage(ctx.Lang), WithLocaleLinks(ctx.Locales), WithCurrentPath(ctx.CurrentPath),
					WithContentResolver(ctx.Content), WithCollectionResolver(ctx.Collection), WithProductDataSource(ctx.Product),
					WithBlockResolver(ctx.Block), WithNavigationResolver(ctx.Navigation), WithCheckoutCountries(ctx.Checkout.Countries), WithArchiveEntity("product", "product-1"))
				cp, err := Compile(page, opts...)
				if err != nil {
					t.Fatalf("%s %s: %v", mode, f.name, err)
				}
				if strings.TrimSpace(cp.HTML) == "" || len(collector.Items()) != 0 {
					t.Fatalf("%s %s 输出为空或降级：%v", mode, f.name, collector.Items())
				}
				if err := os.WriteFile(filepath.Join(dir, typ+"-"+string(mode)+".html"), []byte(renderOrFatal(t, cp)), 0600); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
	if t.Failed() {
		return
	}
	// 组合场景：同一页叠开两个视频灯箱，验证增强脚本重入与 Esc 只关最上层。
	compose := `[{"id":"clip-a","type":"core.video","props":{"url":"https://example.test/v1.mp4","poster":"https://example.test/p.jpg","lightbox":true}},
		{"id":"clip-b","type":"core.video","props":{"url":"https://example.test/v2.mp4","poster":"https://example.test/p2.jpg","lightbox":true}}]`
	composed, err := Compile(frontendPage(t, compose),
		append(append([]CompileOption{}, common...), WithCompileMode(CompileModePublish), WithContext(t.Context()))...)
	if err != nil {
		t.Fatalf("组合页编译失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "_composition.html"), []byte(renderOrFatal(t, composed)), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "testdata/component_browser.py", dir)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("组件浏览器验收失败：%v\n%s", err, stderr.String())
	}
	var samples []struct {
		Type, Mode string
		Width      int64
		Interacted bool
		Audit      browser.QualityReport
		Contrast   struct{ Measured, Unchecked, Probed int }
	}
	if err := json.Unmarshal(out, &samples); err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{}
	for _, typ := range types {
		for _, mode := range []string{"preview", "publish"} {
			for _, width := range []int{375, 768, 1440} {
				want[fmt.Sprintf("%s-%s-%d", typ, mode, width)] = true
			}
		}
	}
	interactions := map[string]int{}
	contrastMeasured, contrastUnchecked, contrastProbed := 0, 0, 0
	for _, s := range samples {
		name := fmt.Sprintf("%s-%s-%d", s.Type, s.Mode, s.Width)
		if !want[name] || s.Audit.Coverage["space"] == 0 {
			t.Fatalf("未登记、重复或空样本：%s", name)
		}
		delete(want, name)
		if s.Mode == "publish" && s.Interacted {
			interactions[s.Type]++
		}
		if s.Mode == "publish" {
			contrastMeasured += s.Contrast.Measured
			contrastUnchecked += s.Contrast.Unchecked
			contrastProbed += s.Contrast.Probed
		}
		s.Audit.LogQuality(t, s.Type, s.Width, s.Mode, "builder/"+name+".png")
	}
	if len(want) != 0 {
		t.Fatalf("缺少 %d 个组件视口样本", len(want))
	}
	for _, name := range strings.Fields(`accordion faq hamburger fabmenu sidebarcollapse treemenu dialog bottomsheet
		tabs compareimage filterchips pricingtoggle multicard productGallery productSelector productHotspot cookiebanner form slider imagecarousel`) {
		if interactions["core."+name] != 3 {
			t.Errorf("%s 未完成三个视口的发布交互", name)
		}
	}
	// 对比度只对带文字的交互控件测量；图标按钮的可访问名由 a11y 审计负责。
	if contrastMeasured < 80 || contrastProbed < 40 {
		t.Fatalf("交互文字对比度覆盖面不足：测量 %d、控件 %d、需复核 %d", contrastMeasured, contrastProbed, contrastUnchecked)
	}
	stats, err := json.Marshal(map[string]any{"types": len(types), "samples": len(samples), "interactions": interactions,
		"contrast": map[string]int{"measured": contrastMeasured, "probed": contrastProbed, "unchecked": contrastUnchecked}})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("BUILDER-SWEEP %s", stats)
}
