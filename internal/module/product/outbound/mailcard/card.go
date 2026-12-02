// Package mailcard 把 product 的商品事实适配成 mail 模块的商品卡片只读端口。
//
// 只经 product service 的只读方法与 fx 的 contract 读币种，不直连 product/model。
package mailcard

import (
	"context"
	"strings"

	"gorm.io/gorm"

	mailcontract "go_wp/internal/module/mail/contract"
	"go_wp/pkg/rls"
	"go_wp/pkg/seo"
)

// ProductCardFactsReader 是 product service 暴露的只读事实方法（避免依赖具体实现类型）。
type ProductCardFactsReader interface {
	ProductCardFacts(ctx context.Context, projectID, productID string) (mailcontract.ProductCardFacts, bool, error)
}

// CurrencyReader 是 fx 的主币种读口。
type CurrencyReader interface {
	BaseCurrency(ctx context.Context, projectID string) (string, error)
}

// Reader 实现 mailcontract.ProductCardPort。
type Reader struct {
	db         *gorm.DB
	Products   ProductCardFactsReader
	Currencies CurrencyReader
}

// New 构造商品卡片读口；db 用于给读口套工程 RLS 作用域。
func New(db *gorm.DB, products ProductCardFactsReader, currencies CurrencyReader) *Reader {
	return &Reader{db: db, Products: products, Currencies: currencies}
}

var _ mailcontract.ProductCardPort = (*Reader)(nil)

// ProductCardFacts 取商品事实并补齐币种与站点绝对链接。
func (r *Reader) ProductCardFacts(ctx context.Context, projectID, productID string) (mailcontract.ProductCardFacts, bool, error) {
	if r == nil || r.Products == nil || strings.TrimSpace(productID) == "" {
		return mailcontract.ProductCardFacts{}, false, nil
	}
	// product 表带 FORCE RLS：必须在工程作用域内读，否则缺 project_id 时查空。
	// projectID 为空时明确返回 found=false（不猜工程），由调用方决定是否降级为空卡片。
	if strings.TrimSpace(projectID) == "" {
		return mailcontract.ProductCardFacts{}, false, nil
	}
	var facts mailcontract.ProductCardFacts
	var found bool
	if err := rls.InProjectScope(ctx, r.db, projectID, func(tx *gorm.DB) error {
		f, ok, cerr := r.Products.ProductCardFacts(ctx, projectID, productID)
		if cerr != nil {
			return cerr
		}
		facts, found = f, ok
		return nil
	}); err != nil {
		return mailcontract.ProductCardFacts{}, false, err
	}
	if !found {
		return facts, false, nil
	}
	if r.Currencies != nil && strings.TrimSpace(projectID) != "" {
		if cur, cerr := r.Currencies.BaseCurrency(ctx, projectID); cerr == nil {
			facts.Currency = strings.TrimSpace(cur)
		}
	}
	if facts.URL != "" {
		facts.URL = seo.SiteBaseURL() + facts.URL
	}
	return facts, true, nil
}
