// Package mailcard 把 product 的商品事实适配成 mail 模块的商品卡片只读端口。
//
// 只经 product service 的只读方法与 fx 的 contract 读币种，不直连 product/model。
package mailcard

import (
	"context"
	"strings"

	mailcontract "go_wp/internal/module/mail/contract"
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
	Products   ProductCardFactsReader
	Currencies CurrencyReader
}

// New 构造商品卡片读口；工程 RLS 作用域由 product service 的读口自身保证。
func New(products ProductCardFactsReader, currencies CurrencyReader) *Reader {
	return &Reader{Products: products, Currencies: currencies}
}

var _ mailcontract.ProductCardPort = (*Reader)(nil)

// ProductCardFacts 取商品事实并补齐币种与站点绝对链接。
//
// product 表带 FORCE RLS，作用域由 ProductCardFacts 读口自己在其事务内设置；
// 这里再包一层 InProjectScope 也不会把 tx 传下去（契约不接受事务句柄），
// 外层作用域对读口使用的连接池无效，反而是假作用域——故不重复包装。
func (r *Reader) ProductCardFacts(ctx context.Context, projectID, productID string) (mailcontract.ProductCardFacts, bool, error) {
	if r == nil || r.Products == nil || strings.TrimSpace(productID) == "" {
		return mailcontract.ProductCardFacts{}, false, nil
	}
	// projectID 为空时明确返回 found=false（不猜工程），由调用方决定是否降级为空卡片。
	if strings.TrimSpace(projectID) == "" {
		return mailcontract.ProductCardFacts{}, false, nil
	}
	facts, found, err := r.Products.ProductCardFacts(ctx, projectID, productID)
	if err != nil {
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
