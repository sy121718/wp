package productservice

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"

	mailcontract "go_wp/internal/module/mail/contract"
)

// ProductCardFacts 按商品 ID 返回邮件商品卡片所需的只读事实（名称/默认价格/图片/站点内链接）。
// 价格币种由 site 主币种给出（由调用方注入 fx 读口后传入）；这里只交商品事实。
func (s *Service) ProductCardFacts(ctx context.Context, projectID, productID string) (mailcontract.ProductCardFacts, bool, error) {
	if s == nil || s.m == nil || strings.TrimSpace(productID) == "" {
		return mailcontract.ProductCardFacts{}, false, nil
	}
	e, err := s.m.Get(ctx, productID, projectID)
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
		facts.URL = "/p/" + slug
	}
	return facts, true, nil
}
