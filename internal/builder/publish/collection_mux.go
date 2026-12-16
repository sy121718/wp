package pipeline

import (
	"context"

	"go_wp/internal/builder/commerceport"
	"go_wp/pkg/builder/core"
)

// collectionMux 把内容集合与商品集合合并为编译期唯一 CollectionResolver：
// 通用组件只认识 ctx.Collection，不需要知道商品模块的业务数据源。
type collectionMux struct {
	primary core.CollectionResolver
	product core.CollectionResolver
}

// NewCollectionMux 组合内容与商品集合源；任一可为 nil，按 source 分派。
func NewCollectionMux(primary, product core.CollectionResolver) core.CollectionResolver {
	if primary == nil {
		return product
	}
	if product == nil {
		return primary
	}
	return &collectionMux{primary: primary, product: product}
}

func (m *collectionMux) pick(source string) core.CollectionResolver {
	if source == commerceport.CollectionSourceProduct && m.product != nil {
		return m.product
	}
	if m.primary != nil {
		return m.primary
	}
	return m.product
}

func (m *collectionMux) ResolveCollection(ctx context.Context, source string, filter map[string]string) ([]map[string]any, error) {
	r := m.pick(source)
	if r == nil {
		return nil, nil
	}
	items, err := r.ResolveCollection(ctx, source, filter)
	if err != nil && r != m.primary && m.primary != nil {
		return m.primary.ResolveCollection(ctx, source, filter)
	}
	if err != nil && r != m.product && m.product != nil {
		return m.product.ResolveCollection(ctx, source, filter)
	}
	return items, err
}

func (m *collectionMux) ResolveCollectionPage(ctx context.Context, source string, q core.CollectionQuery) (core.CollectionPage, error) {
	r := m.pick(source)
	if pager, ok := r.(core.CollectionPager); ok {
		return pager.ResolveCollectionPage(ctx, source, q)
	}
	items, err := m.ResolveCollection(ctx, source, q.Filter)
	if err != nil {
		return core.CollectionPage{}, err
	}
	total := len(items)
	start := q.Offset
	if start < 0 {
		start = 0
	}
	if start > len(items) {
		start = len(items)
	}
	end := len(items)
	if q.Limit > 0 && start+q.Limit < end {
		end = start + q.Limit
	}
	return core.CollectionPage{Items: items[start:end], Total: total}, nil
}

func (m *collectionMux) CollectionSchemas(ctx context.Context) ([]core.CollectionSchema, error) {
	seen := map[string]bool{}
	var out []core.CollectionSchema
	appendSchemas := func(r core.CollectionResolver) error {
		sp, ok := r.(core.CollectionSchemaProvider)
		if !ok {
			return nil
		}
		list, err := sp.CollectionSchemas(ctx)
		if err != nil {
			return err
		}
		for _, s := range list {
			if seen[s.Source] {
				continue
			}
			seen[s.Source] = true
			out = append(out, s)
		}
		return nil
	}
	// 商品 schema 优先：content:product 的字段白名单以商品模块为准。
	if err := appendSchemas(m.product); err != nil {
		return nil, err
	}
	if err := appendSchemas(m.primary); err != nil {
		return nil, err
	}
	return out, nil
}

func (m *collectionMux) CollectionFilterOptions(ctx context.Context, source, projectID string) (core.CollectionFilterOptions, error) {
	r := m.pick(source)
	if provider, ok := r.(core.CollectionFilterOptionsProvider); ok {
		return provider.CollectionFilterOptions(ctx, source, projectID)
	}
	return core.CollectionFilterOptions{}, nil
}

var (
	_ core.CollectionResolver              = (*collectionMux)(nil)
	_ core.CollectionPager                 = (*collectionMux)(nil)
	_ core.CollectionSchemaProvider        = (*collectionMux)(nil)
	_ core.CollectionFilterOptionsProvider = (*collectionMux)(nil)
)
