package productservice

import (
	"context"
	"errors"

	"gorm.io/gorm"

	productmodel "go_wp/internal/module/product/model"
	"go_wp/pkg/l10n"
)

// ProductSlugSlot 是商品本地化 slug 的槽位路径（虚拟槽位，不进渲染文档）。
const ProductSlugSlot = "slug"

// L10nProvider 把商品文案字段暴露为 3 层本地化槽位。
type L10nProvider struct {
	model *productmodel.Model
}

// NewL10nProvider 显式构造，注册进 pkg/l10n.Registry（AGENTS.md 不变量 9）。
func NewL10nProvider(model *productmodel.Model) *L10nProvider {
	return &L10nProvider{model: model}
}

// L10nProvider 返回本模块的槽位 Provider，供组合根注册。
func (s *Service) L10nProvider() *L10nProvider {
	return NewL10nProvider(s.m)
}

func (p *L10nProvider) EntityType() string { return l10n.EntityProduct }

func (p *L10nProvider) VerifyOwner(ctx context.Context, tx *gorm.DB, projectID, entityID string) error {
	_, err := p.model.GetForUpdateTx(ctx, tx, entityID, projectID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return l10n.ErrNotFound
	}
	return err
}

func (p *L10nProvider) Slots(ctx context.Context, tx *gorm.DB, projectID, entityID string) ([]l10n.SourceSlot, error) {
	row, err := p.model.GetForUpdateTx(ctx, tx, entityID, projectID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, l10n.ErrNotFound
		}
		return nil, err
	}
	out := make([]l10n.SourceSlot, 0, 4)
	if row.Name != "" {
		out = append(out, l10n.SourceSlot{Path: "name", Text: row.Name, Kind: l10n.KindPlain})
	}
	if row.Subtitle != "" {
		out = append(out, l10n.SourceSlot{Path: "subtitle", Text: row.Subtitle, Kind: l10n.KindText})
	}
	if row.SEOTitle != "" {
		out = append(out, l10n.SourceSlot{Path: "seo/title", Text: row.SEOTitle, Kind: l10n.KindPlain})
	}
	if row.SEODescription != "" {
		out = append(out, l10n.SourceSlot{Path: "seo/description", Text: row.SEODescription, Kind: l10n.KindText})
	}
	if row.Slug != "" {
		out = append(out, l10n.SourceSlot{Path: ProductSlugSlot, Text: row.Slug, Kind: l10n.KindSlug})
	}
	if row.DefaultImage != "" {
		out = append(out, l10n.SourceSlot{Path: "seo/ogImage", Text: row.DefaultImage, Kind: l10n.KindMedia})
	}
	return out, nil
}

// SlugSlotPath 声明商品 slug 槽位路径，供 URLResolver 组装本地化路径。
func (p *L10nProvider) SlugSlotPath() string { return ProductSlugSlot }
