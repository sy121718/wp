package productlist

import (
	"context"
	"testing"

	"go_wp/pkg/builder/core"
)

type ctxStubContent map[string]string

func (s ctxStubContent) ResolveString(field string) (string, error) {
	return s[field], nil
}

type ctxProductCol struct {
	calls []map[string]string
	fn    func(filter map[string]string) []map[string]any
}

func (c *ctxProductCol) ResolveCollection(_ context.Context, _ string, filter map[string]string) ([]map[string]any, error) {
	cp := map[string]string{}
	for k, v := range filter {
		cp[k] = v
	}
	c.calls = append(c.calls, cp)
	return c.fn(filter), nil
}

func TestBuildViewRelatedToCurrentWithCuratedAndCategoryFallback(t *testing.T) {
	node := &core.Node{ID: "pl1", Type: Type}
	p := &Props{
		DataMode:         DataModeCollection,
		CollectionSource: collectionSourceProduct,
		RelatedTo:        "current",
		TitleField:       "item.name",
	}

	// 1. 优先命中 relatedTo，并剔除当前商品自身
	col1 := &ctxProductCol{
		fn: func(filter map[string]string) []map[string]any {
			if filter[filterKeyRelatedTo] == "p-cur" {
				return []map[string]any{
					{"id": "p-cur", "name": "当前商品"},
					{"id": "p-rel-1", "name": "关联商品A"},
				}
			}
			return nil
		},
	}
	v, err := BuildView(node, p, &core.RenderContext{
		Content:    ctxStubContent{"product.id": "p-cur"},
		Collection: col1,
	})
	if err != nil {
		t.Fatalf("BuildView(relatedTo hit): %v", err)
	}
	if len(v.Cards) != 1 || v.Cards[0].Title != "关联商品A" {
		t.Fatalf("期望仅保留关联商品A并剔除自身，实际 %+v", v.Cards)
	}
	if len(col1.calls) != 1 || col1.calls[0][filterKeyRelatedTo] != "p-cur" {
		t.Fatalf("期望下传 relatedTo=p-cur，实际 calls=%v", col1.calls)
	}

	// 2. relatedTo 返回空时按同分类兜底，且剔除当前商品
	col2 := &ctxProductCol{
		fn: func(filter map[string]string) []map[string]any {
			if filter[filterKeyRelatedTo] != "" {
				return nil
			}
			if filter[filterKeyCategoryIDs] == "cat-1,cat-2" {
				return []map[string]any{
					{"id": "p-cur", "name": "当前商品"},
					{"id": "p-cat-1", "name": "同分类商品B"},
				}
			}
			return nil
		},
	}
	v2, err := BuildView(node, p, &core.RenderContext{
		Content: ctxStubContent{
			"product.id":          "p-cur",
			"product.categoryIds": `["cat-1","cat-2"]`,
		},
		Collection: col2,
	})
	if err != nil {
		t.Fatalf("BuildView(relatedTo fallback): %v", err)
	}
	if len(v2.Cards) != 1 || v2.Cards[0].Title != "同分类商品B" {
		t.Fatalf("期望降级到同分类并剔除自身，实际 %+v", v2.Cards)
	}
	if len(col2.calls) != 2 {
		t.Fatalf("期望两次查询（relatedTo + categoryIds 兜底），实际 %d 次", len(col2.calls))
	}

	// 3. filterCategoryId="current" 解析为当前分类列表，不原样下发 "current"
	pCat := &Props{
		DataMode:         DataModeCollection,
		CollectionSource: collectionSourceProduct,
		FilterCategoryID: "current",
		TitleField:       "item.name",
	}
	col3 := &ctxProductCol{
		fn: func(filter map[string]string) []map[string]any {
			return []map[string]any{
				{"id": "p-cur", "name": "当前商品"},
				{"id": "p-other", "name": "同类新品"},
			}
		},
	}
	v3, err := BuildView(node, pCat, &core.RenderContext{
		Content: ctxStubContent{
			"product.id":          "p-cur",
			"product.categoryIds": `["cat-9"]`,
		},
		Collection: col3,
	})
	if err != nil {
		t.Fatalf("BuildView(filterCategoryId=current): %v", err)
	}
	if len(col3.calls) != 1 || col3.calls[0][filterKeyCategoryID] != "" || col3.calls[0][filterKeyCategoryIDs] != "cat-9" {
		t.Fatalf("期望展开为 categoryIds=cat-9 且清空字面量 categoryId，实际 %v", col3.calls)
	}
	if len(v3.Cards) != 1 || v3.Cards[0].Title != "同类新品" {
		t.Fatalf("期望剔除当前商品只剩同类新品，实际 %+v", v3.Cards)
	}
}
