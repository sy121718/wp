// Package mailcard 把 product 的商品事实适配成 mail 模块的商品卡片只读端口。
package mailcard

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"

	mailcontract "go_wp/internal/module/mail/contract"
	productmodel "go_wp/internal/module/product/model"
	"go_wp/pkg/seo"
)

// Reader 实现 mailcontract.ProductCardPort，按商品 ID 读取卡片事实。
type Reader struct {
	m *productmodel.Model
}

// New 构造商品卡片读口。
func New(db *gorm.DB) *Reader { return &Reader{m: productmodel.NewModel(db)} }

var _ mailcontract.ProductCardPort = (*Reader)(nil)

// ProductCardFacts 读商品名称、默认价格、默认图片与站点内链接。
func (r *Reader) ProductCardFacts(ctx context.Context, projectID, productID string) (mailcontract.ProductCardFacts, bool, error) {
	if r == nil || r.m == nil || strings.TrimSpace(productID) == "" {
		return mailcontract.ProductCardFacts{}, false, nil
	}
	e, err := r.m.Get(ctx, productID, projectID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return mailcontract.ProductCardFacts{}, false, nil
		}
		return mailcontract.ProductCardFacts{}, false, err
	}
	facts := mailcontract.ProductCardFacts{
		Title:    strings.TrimSpace(e.Name),
		ImageURL: strings.TrimSpace(e.DefaultImage),
	}
	if e.DefaultPrice != nil {
		facts.Price = *e.DefaultPrice
	}
	if slug := strings.TrimSpace(e.Slug); slug != "" {
		facts.URL = seo.SiteBaseURL() + "/p/" + slug
	}
	return facts, true, nil
}
