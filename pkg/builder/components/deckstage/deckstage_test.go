package deckstage

import (
	"context"
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestDeckStageValidateAndBuildView(t *testing.T) {
	p := &Props{
		Items: []Item{
			{Title: "卡片一", Subtitle: "plugins/video", Category: "Video", Desc: "描述一", Cover: "/static/img/arc-sample-1.svg", Badge: "STUDIO", Link: "/a"},
			{Title: "卡片二", Subtitle: "plugins/3d", Category: "3D", Desc: "描述二", Cover: "/static/img/arc-sample-2.svg", Badge: "WEBGL", Link: "/b"},
		},
		ShowFilter:  true,
		ShowCounter: true,
		ShowArrows:  true,
		DetailStyle: StyleCard,
		CardRatio:   Ratio34,
	}
	v, err := BuildView(&core.Node{ID: "ds1", Type: Type}, p, &core.RenderContext{})
	if err != nil {
		t.Fatalf("BuildView: %v", err)
	}
	if len(v.Items) != 2 || len(v.Categories) != 2 {
		t.Fatalf("unexpected items/cats: %+v", v)
	}
	if !v.ShowFilter || v.TotalText != "02" || v.Items[0].Side != "active" || v.Items[1].Side != "next" {
		t.Fatalf("unexpected view state: %+v", v)
	}

	var b core.CSSBuckets
	CompileCSS("ds1", p, &b)
	css := b.String()
	if !strings.Contains(css, `data-ds-side="prev"`) || !strings.Contains(css, `data-ds-side="next"`) {
		t.Fatalf("CSS missing asymmetric stack rules:\n%s", css)
	}
}

func TestDeckStageCollectionBinding(t *testing.T) {
	ctx := &core.RenderContext{
		Context:    context.Background(),
		Collection: stubCollection{},
	}
	p := &Props{
		CollectionSource: "content:article",
		CollectionLimit:  2,
		ShowFilter:       true,
		ShowCounter:      true,
	}
	v, err := BuildView(&core.Node{ID: "ds2", Type: Type}, p, ctx)
	if err != nil {
		t.Fatalf("BuildView collection: %v", err)
	}
	if len(v.Items) != 2 || v.Items[0].Title != "文章甲" || v.Items[1].Category != "3D" {
		t.Fatalf("unexpected collection items: %+v", v.Items)
	}
}

type stubCollection struct{}

func (stubCollection) ResolveCollection(_ context.Context, _ string, _ map[string]string) ([]map[string]any, error) {
	return []map[string]any{
		{"title": "文章甲", "category_name": "Video", "summary": "摘要一", "cover_image": "/static/img/arc-sample-1.svg", "url": "/a"},
		{"title": "文章乙", "category_name": "3D", "summary": "摘要二", "cover_image": "/static/img/arc-sample-2.svg", "url": "/b"},
		{"title": "文章丙", "category_name": "Motion", "summary": "摘要三", "cover_image": "/static/img/arc-sample-3.svg", "url": "/c"},
	}, nil
}
