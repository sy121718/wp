package productcategories

import (
	"context"
	"testing"

	"go_wp/pkg/builder/core"
)

type fakeFilterProvider struct{}

func (f fakeFilterProvider) ResolveCollection(context.Context, string, map[string]string) ([]map[string]any, error) {
	return nil, nil
}

func (f fakeFilterProvider) CollectionFilterOptions(context.Context, string, string) (core.CollectionFilterOptions, error) {
	return core.CollectionFilterOptions{
		Categories: []core.CollectionFilterChoice{
			{ID: "c1", Name: "无线耳机", Slug: "wireless", Image: "/w.jpg", Description: "轻便随行"},
		},
	}, nil
}

func TestBuildViewCollectionMetadata(t *testing.T) {
	v, err := BuildView(&Props{DataMode: ModeCollection, ShowDesc: true}, &core.RenderContext{
		ProjectID:  "p1",
		Collection: fakeFilterProvider{},
	})
	if err != nil {
		t.Fatalf("BuildView: %v", err)
	}
	if len(v.Items) != 1 || v.Items[0].Image != "/w.jpg" || v.Items[0].Href != "/product_category/wireless" {
		t.Fatalf("分类橱窗元数据异常: %+v", v.Items)
	}
}
