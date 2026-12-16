package productbrands

import (
	"context"
	"testing"

	"go_wp/pkg/builder/core"
)

type fakeBrandProvider struct{}

func (f fakeBrandProvider) ResolveCollection(context.Context, string, map[string]string) ([]map[string]any, error) {
	return nil, nil
}

func (f fakeBrandProvider) CollectionFilterOptions(context.Context, string, string) (core.CollectionFilterOptions, error) {
	return core.CollectionFilterOptions{
		Brands: []core.CollectionFilterChoice{
			{ID: "b1", Name: "SONIC", Slug: "sonic", Image: "/sonic.png"},
		},
	}, nil
}

func TestBuildViewCollectionBrands(t *testing.T) {
	v, err := BuildView(&Props{DataMode: ModeCollection}, &core.RenderContext{
		ProjectID:  "p1",
		Collection: fakeBrandProvider{},
	})
	if err != nil {
		t.Fatalf("BuildView: %v", err)
	}
	if len(v.Items) != 1 || v.Items[0].Logo != "/sonic.png" || v.Items[0].Href != "/product_brand/sonic" {
		t.Fatalf("品牌元数据映射异常: %+v", v.Items)
	}
}
