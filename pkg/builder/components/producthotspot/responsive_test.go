package producthotspot

import (
	"errors"
	"go_wp/pkg/builder/core"
	jet "go_wp/pkg/view/engine"
	jetpkg "go_wp/pkg/view/jet"
	"strings"
	"testing"
	"testing/fstest"
)

func TestResponsiveSceneAndHero(t *testing.T) {
	calls := 0
	hero := false
	ctx := &core.RenderContext{CSS: core.NewCSSBuckets(), HeroImageClaimed: &hero, AssetBatchProbe: func(urls []string) (map[string]core.ImageCandidates, error) {
		calls++
		if len(urls) != 2 || urls[0] != "https://example.test/scene.jpg" || urls[1] != "https://example.test/item.jpg" {
			t.Fatal(urls)
		}
		return map[string]core.ImageCandidates{"https://example.test/scene.jpg": {Width: 1600, Height: 900, Srcset: "/scene480.jpg 480w, /scene768.jpg 768w, /scene1600.jpg 1600w"}, "https://example.test/item.jpg": {Width: 600, Height: 600, SourceWebP: "/item.webp"}}, nil
	}}
	node := &core.Node{ID: "hero", Type: Type, Props: []byte(`{"sceneImage":"https://example.test/scene.jpg","sceneAlt":"椅子","spots":[{"title":"边几","image":"https://example.test/item.jpg"}]}`)}
	view, err := nodeViewOf(node, true, ctx)
	if err != nil {
		t.Fatal(err)
	}
	v := view.V.(View)
	if !v.Eager || !hero || v.SceneCandidates.Width != 1600 || v.Spots[0].Candidates.SourceWebP != "/item.webp" {
		t.Fatalf("%+v", v)
	}
	second, err := nodeViewOf(node, false, ctx)
	if err != nil || second.V.(View).Eager || calls != 2 {
		t.Fatalf("later hero %+v %v calls%d", second, err, calls)
	}
	loader, err := jetpkg.NewComponentLoader(fstest.MapFS{"product_hotspot.html": {Data: []byte(hotspotTemplate)}})
	if err != nil {
		t.Fatal(err)
	}
	tpl, err := jetpkg.NewJetSetFromLoader(loader).GetTemplate("product_hotspot.html")
	if err != nil {
		t.Fatal(err)
	}
	vars := jet.VarMap{}
	vars.Set("t", func(_, fallback string) string { return fallback })
	var output strings.Builder
	if err := tpl.Execute(&output, vars, view); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`loading="eager"`, `fetchpriority="high"`, `width="1600" height="900"`, `/scene480.jpg 480w, /scene768.jpg 768w, /scene1600.jpg 1600w`, `type="image/webp" srcset="/item.webp"`} {
		if !strings.Contains(output.String(), want) {
			t.Errorf("缺少%s", want)
		}
	}
	ctx.AssetBatchProbe = func([]string) (map[string]core.ImageCandidates, error) { return nil, errors.New("候选读取失败") }
	if _, err := nodeViewOf(node, true, ctx); err == nil {
		t.Fatal("未传播探测错误")
	}
}
