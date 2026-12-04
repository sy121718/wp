package productservice

import (
	"context"
	"errors"

	"gorm.io/gorm"

	productmodel "go_wp/internal/module/product/model"
	"go_wp/pkg/l10n"
)

// CategorySlugSlot 是商品分类本地化 slug 的槽位路径（虚拟槽位，不进渲染文档）。
const CategorySlugSlot = "slug"

// CategoryL10nProvider 把商品分类的文案与 SEO 字段暴露成统一本地化槽位。
//
// 分类是商品模块自己的表，Provider 因此落在本模块；组合根注册后
// page / article / product 走完全同构的写入、审核与快照路径。
type CategoryL10nProvider struct {
	model *productmodel.Model
}

// NewCategoryL10nProvider 显式构造，不做进程级单例。
func NewCategoryL10nProvider(model *productmodel.Model) *CategoryL10nProvider {
	return &CategoryL10nProvider{model: model}
}

// CategoryL10nProvider 返回分类的槽位 Provider，供组合根注册。
func (s *Service) CategoryL10nProvider() *CategoryL10nProvider {
	return NewCategoryL10nProvider(s.m)
}

func (p *CategoryL10nProvider) EntityType() string { return l10n.EntityCategory }

func (p *CategoryL10nProvider) VerifyOwner(ctx context.Context, tx *gorm.DB, projectID, entityID string) error {
	if _, err := p.model.GetCategoryTx(ctx, tx, entityID, projectID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return l10n.ErrNotFound
		}
		return err
	}
	return nil
}

func (p *CategoryL10nProvider) Slots(ctx context.Context, tx *gorm.DB, projectID, entityID string) ([]l10n.SourceSlot, error) {
	row, err := p.model.GetCategoryTx(ctx, tx, entityID, projectID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, l10n.ErrNotFound
		}
		return nil, err
	}
	out := make([]l10n.SourceSlot, 0, 6)
	if row.Name != "" {
		out = append(out, l10n.SourceSlot{Path: "name", Text: row.Name, Kind: l10n.KindPlain})
	}
	if row.Description != "" {
		out = append(out, l10n.SourceSlot{Path: "description", Text: row.Description, Kind: l10n.KindText})
	}
	if row.SEOTitle != "" {
		out = append(out, l10n.SourceSlot{Path: "seo/title", Text: row.SEOTitle, Kind: l10n.KindPlain})
	}
	if row.SEODescription != "" {
		out = append(out, l10n.SourceSlot{Path: "seo/description", Text: row.SEODescription, Kind: l10n.KindText})
	}
	if row.Slug != "" {
		out = append(out, l10n.SourceSlot{Path: CategorySlugSlot, Text: row.Slug, Kind: l10n.KindSlug})
	}
	if row.Image != "" {
		out = append(out, l10n.SourceSlot{Path: "seo/ogImage", Text: row.Image, Kind: l10n.KindMedia})
	}
	return out, nil
}

// SlugSlotPath 声明分类 slug 槽位路径，供 URLResolver 组装本地化路径。
func (p *CategoryL10nProvider) SlugSlotPath() string { return CategorySlugSlot }
