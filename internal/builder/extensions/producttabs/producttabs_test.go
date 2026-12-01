package producttabs

import (
	"context"
	"testing"

	"go_wp/pkg/builder/core"
)

type fakeCollection struct{}

func (f fakeCollection) ResolveCollection(_ context.Context, _ string, filter map[string]string) ([]map[string]any, error) {
	return []map[string]any{
		{"id": "1", "name": "蓝牙音箱 " + filter["categoryId"], "slug": "sp-1", "defaultImage": "/sp1.jpg", "priceRange": "299.00", "minPrice": 299.0},
	}, nil
}

func TestBuildViewCollectionAndSort(t *testing.T) {
	v, err := BuildView(&Props{
		DataMode: ModeCollection,
		Tabs: []TabGroup{
			{Title: "声学", CategoryID: "audio", Limit: 2},
		},
	}, &core.RenderContext{Collection: fakeCollection{}, ProjectID: "p1"})
	if err != nil {
		t.Fatalf("BuildView(collection): %v", err)
	}
	if len(v.Tabs) != 1 || len(v.Tabs[0].Items) != 1 || v.Tabs[0].Items[0].Title != "蓝牙音箱 audio" {
		t.Fatalf("多页签商品读取异常: %+v", v.Tabs)
	}
}
