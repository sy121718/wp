package compareimage

import (
	"errors"
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
	jet "go_wp/pkg/view/engine"
	jetpkg "go_wp/pkg/view/jet"
)

func renderCompare(t *testing.T, ctx *core.RenderContext, props string) string {
	t.Helper()
	node, err := nodeViewOf(&core.Node{ID: "pair", Type: Type, Props: []byte(props)}, true, ctx)
	if err != nil {
		t.Fatal(err)
	}
	loader := jet.NewInMemLoader()
	loader.Set("compareimage.html", compareimageTemplate)
	tpl, err := jetpkg.NewJetSetFromLoader(loader).GetTemplate("compareimage.html")
	if err != nil {
		t.Fatal(err)
	}
	vars := jet.VarMap{}
	vars.Set("t", func(_, fallback string) string { return fallback })
	var html strings.Builder
	if err := tpl.Execute(&html, vars, node); err != nil {
		t.Fatal(err)
	}
	return html.String()
}

const pairProps = `{"beforeSrc":"https://cdn.test/before.jpg","afterSrc":"https://cdn.test/after.jpg","initialPos":40}`

func TestCompareResponsiveMedia(t *testing.T) {
	ctx := &core.RenderContext{CSS: core.NewCSSBuckets(), Features: core.NewFeatureSet(), FirstContentRoot: true, HeroImageClaimed: new(bool)}
	calls := 0
	ctx.AssetBatchProbe = func(urls []string) (map[string]core.ImageCandidates, error) {
		calls++
		if len(urls) != 2 || urls[0] != "https://cdn.test/before.jpg" || urls[1] != "https://cdn.test/after.jpg" {
			t.Fatalf("批量图片地址错误 %v", urls)
		}
		return map[string]core.ImageCandidates{
			urls[0]: {Width: 1600, Height: 900, Srcset: "https://cdn.test/b-320.jpg 320w, https://cdn.test/b-768.jpg 768w"},
			urls[1]: {Width: 1200, Height: 800, Srcset: "https://cdn.test/a-640.jpg 640w"},
		}, nil
	}
	ctx.AssetProbe = func(string) []core.AssetVariant { t.Fatal("已提供批量探测，不应逐图查询"); return nil }
	html := renderCompare(t, ctx, pairProps)
	if calls != 1 {
		t.Fatalf("批量读取次数 %d", calls)
	}
	before, after, ok := strings.Cut(html, `class="sky-ci-after"`)
	if !ok {
		t.Fatal(html)
	}
	for _, want := range []string{`src="https://cdn.test/before.jpg"`, `width="1600" height="900"`, `srcset="https://cdn.test/b-320.jpg 320w, https://cdn.test/b-768.jpg 768w"`, `sizes="auto, min(100vw, 720px)"`, `loading="lazy"`} {
		if !strings.Contains(before, want) {
			t.Errorf("左图缺少 %q，%s", want, before)
		}
	}
	for _, want := range []string{`src="https://cdn.test/after.jpg"`, `width="1200" height="800"`, `srcset="https://cdn.test/a-640.jpg 640w"`, `sizes="min(100vw, 720px)"`, `loading="eager"`, `fetchpriority="high"`} {
		if !strings.Contains(after, want) {
			t.Errorf("右图缺少 %q，%s", want, after)
		}
	}
	if strings.Count(html, `fetchpriority="high"`) != 1 {
		t.Fatal(html)
	}
	ctx.CSS = core.NewCSSBuckets()
	html = renderCompare(t, ctx, pairProps)
	if strings.Contains(html, "fetchpriority") || strings.Count(html, `loading="lazy"`) != 2 {
		t.Fatal(html)
	}
}

func TestCompareOrdinaryURLsAndProbeFailure(t *testing.T) {
	ctx := &core.RenderContext{CSS: core.NewCSSBuckets(), Features: core.NewFeatureSet(), HeroImageClaimed: new(bool)}
	ctx.AssetProbe = func(u string) []core.AssetVariant {
		if strings.HasSuffix(u, "before.jpg") {
			return []core.AssetVariant{{URL: "https://cdn.test/b-320.jpg", Width: 320, Height: 200}}
		}
		return nil
	}
	html := renderCompare(t, ctx, strings.Replace(pairProps, `"initialPos"`, `"maxWidth":"100%","initialPos"`, 1))
	if strings.Count(html, `loading="lazy"`) != 2 || strings.Count(html, `srcset=`) != 1 || !strings.Contains(html, `sizes="auto, 100vw"`) || !strings.Contains(html, `src="https://cdn.test/after.jpg"`) || *ctx.HeroImageClaimed {
		t.Fatal(html)
	}
	injected := errors.New("媒体查询失败")
	ctx.AssetBatchProbe = func([]string) (map[string]core.ImageCandidates, error) { return nil, injected }
	if _, err := nodeViewOf(&core.Node{ID: "pair2", Type: Type, Props: []byte(pairProps)}, true, ctx); !errors.Is(err, injected) {
		t.Fatalf("查询失败不应静默回退，%v", err)
	}
}
