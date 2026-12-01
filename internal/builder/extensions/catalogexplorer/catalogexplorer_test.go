package catalogexplorer

import (
	"context"
	"testing"

	"go_wp/pkg/builder/core"
)

type fakeProvider struct{}

func (f fakeProvider) ResolveCollection(_ context.Context, _ string, _ map[string]string) ([]map[string]any, error) {
	return []map[string]any{
		{"id": "1", "name": "监听音箱", "slug": "spk-1", "categoryName": "音箱", "brandName": "SONIC", "minPrice": 999.0, "comparePrice": "1299.00"},
	}, nil
}

func (f fakeProvider) CollectionFilterOptions(context.Context, string, string) (core.CollectionFilterOptions, error) {
	return core.CollectionFilterOptions{
		Categories: []core.CollectionFilterChoice{{ID: "c1", Name: "音箱", Count: 1}},
		Brands:     []core.CollectionFilterChoice{{ID: "b1", Name: "SONIC"}},
	}, nil
}

func TestBuildViewCollectionExplorer(t *testing.T) {
	v, err := BuildView(&Props{DataMode: ModeCollection, FilterPos: PosDrawer, DefaultCols: "4"}, &core.RenderContext{
		ProjectID:  "p1",
		Collection: fakeProvider{},
	})
	if err != nil {
		t.Fatalf("BuildView: %v", err)
	}
	if v.TotalCount != 1 || len(v.Categories) != 1 || v.Categories[0].Count != 1 || !v.Items[0].OnSale {
		t.Fatalf("探索器集合解析异常: %+v", v)
	}
}
