package deckstage

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
	jet "go_wp/pkg/view/engine"
	jetpkg "go_wp/pkg/view/jet"
)

func renderDeck(t *testing.T, ctx *core.RenderContext, props string) string {
	t.Helper()
	ctx.CSS = core.NewCSSBuckets()
	ctx.Features = core.NewFeatureSet()
	n, err := nodeViewOf(&core.Node{ID: "deck", Type: Type, Props: []byte(props)}, true, ctx)
	if err != nil {
		t.Fatal(err)
	}
	loader := jet.NewInMemLoader()
	loader.Set("deckstage.html", componentTemplate)
	tpl, err := jetpkg.NewJetSetFromLoader(loader).GetTemplate("deckstage.html")
	if err != nil {
		t.Fatal(err)
	}
	vars := jet.VarMap{}
	vars.Set("t", func(_, fallback string) string { return fallback })
	var html strings.Builder
	if err := tpl.Execute(&html, vars, n); err != nil {
		t.Fatal(err)
	}
	return html.String()
}

func TestDeckStageResponsiveImages(t *testing.T) {
	const doc = `{"items":[{"title":"前调","cover":"https://cdn.test/one.jpg"},{"title":"中调"},{"title":"后调","cover":"https://cdn.test/two.png"},{"title":"原图","cover":"https://cdn.test/three.jpg"}]}`
	ctx := &core.RenderContext{HeroImageClaimed: new(bool)}
	ctx.AssetProbe = func(string) []core.AssetVariant {
		t.Fatal("不应逐卡回读媒体")
		return nil
	}
	calls := 0
	ctx.AssetBatchProbe = func(urls []string) (map[string]core.ImageCandidates, error) {
		calls++
		if !slices.Equal(urls, []string{"https://cdn.test/one.jpg", "https://cdn.test/two.png", "https://cdn.test/three.jpg"}) {
			t.Fatalf("封面探测列表错误 %v", urls)
		}
		return map[string]core.ImageCandidates{
			urls[0]: {Width: 1024, Height: 1024, Srcset: "https://cdn.test/one-320.jpg 320w, https://cdn.test/one-640.jpg 640w"},
			urls[1]: {Width: 512, Height: 768, SourceWebP: "https://cdn.test/two.webp"},
		}, nil
	}
	got := renderDeck(t, ctx, doc)
	if calls != 1 || *ctx.HeroImageClaimed || strings.Count(got, `loading="lazy" fetchpriority="low"`) != 3 {
		t.Fatalf("后续正文中的展台应批量探测并低优先级加载，探测 %d 次，%s", calls, got)
	}
	for _, want := range []string{
		`src="https://cdn.test/one.jpg" alt="前调" width="1024" height="1024"`,
		`srcset="https://cdn.test/one-320.jpg 320w, https://cdn.test/one-640.jpg 640w"`,
		`sizes="auto, (max-width: 819px) min(72vw, 260px), 290px"`,
		`<picture><source type="image/webp" srcset="https://cdn.test/two.webp">`,
		`src="https://cdn.test/two.png" alt="后调" width="512" height="768"`,
		`src="https://cdn.test/three.jpg" alt="原图"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("缺少 %q，%s", want, got)
		}
	}
	if strings.Count(got, `sizes="`) != 1 || strings.Count(got, `width="`) != 2 {
		t.Fatal("无媒体信息时不应生成尺寸和候选属性")
	}
	if again := renderDeck(t, ctx, doc); again != got {
		t.Fatal("同一输入重复渲染不一致")
	}
	ctx.FirstContentRoot = true
	first := renderDeck(t, ctx, doc)
	if !*ctx.HeroImageClaimed || strings.Count(first, `loading="eager" fetchpriority="high"`) != 1 ||
		strings.Count(first, `loading="lazy" fetchpriority="low"`) != 2 || strings.Contains(first, `sizes="auto,`) {
		t.Fatal(first)
	}
	if second := renderDeck(t, ctx, doc); second != got {
		t.Fatal("已有主图时不应再次提名")
	}
}

func TestDeckStageCollectionProbeFailure(t *testing.T) {
	want := errors.New("媒体批量读取失败")
	ctx := &core.RenderContext{Collection: stubCollection{}, FirstContentRoot: true, HeroImageClaimed: new(bool)}
	ctx.AssetBatchProbe = func(urls []string) (map[string]core.ImageCandidates, error) {
		if !slices.Equal(urls, []string{"/static/img/arc-sample-1.svg"}) {
			t.Fatalf("查询范围超出集合上限 %v", urls)
		}
		return nil, want
	}
	n := &core.Node{ID: "deck", Type: Type}
	if _, err := BuildView(n, &Props{CollectionSource: "content:article", CollectionLimit: 1}, ctx); !errors.Is(err, want) || *ctx.HeroImageClaimed {
		t.Fatalf("媒体查询失败未上抛或错误占用了主图名额 %v", err)
	}
	v, err := BuildView(n, &Props{Items: []Item{{Title: "无图"}, {Title: "无效地址", Cover: "javascript:void(0)"}}}, ctx)
	if err != nil || len(v.Items) != 2 || v.Items[1].HasCover || *ctx.HeroImageClaimed {
		t.Fatalf("无图卡片不应触发媒体读取或优先提名 %v %+v", err, v)
	}
}
