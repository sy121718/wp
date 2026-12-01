package publicsearch

import (
	"context"

	contentcontract "go_wp/internal/module/content/contract"
	productcontract "go_wp/internal/module/product/contract"
)

var _ contentcontract.EntitySearchSource = (*Adapter)(nil)

// Adapter 把商品搜索端口适配成 content 公开搜索所需的中立实体检索数据源。
type Adapter struct {
	src productcontract.SearchPort
}

// New 构造商品公开搜索适配器；若商品搜索端口未提供则返回 nil。
func New(src productcontract.SearchPort) contentcontract.EntitySearchSource {
	if src == nil {
		return nil
	}
	return &Adapter{src: src}
}

func (a *Adapter) EntityKind() string {
	return productcontract.EntityTypeProduct
}

func (a *Adapter) SearchPublishedEntities(ctx context.Context, projectID, keyword string, limit int) ([]*contentcontract.EntitySearchHit, error) {
	hits, err := a.src.SearchPublishedProducts(ctx, projectID, keyword, limit)
	if err != nil {
		return nil, err
	}
	out := make([]*contentcontract.EntitySearchHit, 0, len(hits))
	for _, h := range hits {
		if h == nil {
			continue
		}
		out = append(out, &contentcontract.EntitySearchHit{
			ID:       h.ID,
			Title:    h.Name,
			Subtitle: h.Subtitle,
		})
	}
	return out, nil
}
