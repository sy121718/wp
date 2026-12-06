package productservice

import (
	"context"
	"errors"
	l10ncontract "go_wp/internal/module/l10n/contract"
	productmodel "go_wp/internal/module/product/model"
	"go_wp/pkg/l10n"
	"go_wp/pkg/pagination"
	"gorm.io/gorm"
	"strings"
)

// ProductSlugSlot 是商品本地化 slug 的槽位路径（虚拟槽位，不进渲染文档）。
const ProductSlugSlot = "slug"

// L10nProvider 把商品文案字段暴露为 3 层本地化槽位。
type L10nProvider struct {
	model *productmodel.Model
}

// L10nProvider 返回本模块的槽位 Provider，供组合根注册。
func (s *Service) L10nProvider() *L10nProvider {
	return &L10nProvider{model: s.m}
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
	return extractProductSlots(row), nil
}

// SlotsBatch 一次批量读取多件商品的本地化源槽位。
func (p *L10nProvider) SlotsBatch(ctx context.Context, tx *gorm.DB, projectID string, entityIDs []string) (map[string][]l10n.SourceSlot, error) {
	out := make(map[string][]l10n.SourceSlot, len(entityIDs))
	if len(entityIDs) == 0 {
		return out, nil
	}
	rows, err := p.model.ListByIDsTx(ctx, tx, projectID, entityIDs)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if r != nil {
			out[r.ID] = extractProductSlots(r)
		}
	}
	return out, nil
}

func extractProductSlots(row *productmodel.ProductEntity) []l10n.SourceSlot {
	out := make([]l10n.SourceSlot, 0, 6)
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
	return out
}

// SlugSlotPath 声明商品 slug 槽位路径，供 URLResolver 组装本地化路径。
func (p *L10nProvider) SlugSlotPath() string { return ProductSlugSlot }

// CategorySlugSlot 是商品分类本地化 slug 的槽位路径（虚拟槽位，不进渲染文档）。
const CategorySlugSlot = "slug"

// CategoryL10nProvider 把商品分类的文案与 SEO 字段暴露成统一本地化槽位。
//
// 分类是商品模块自己的表，Provider 因此落在本模块；组合根注册后
// page / article / product 走完全同构的写入、审核与快照路径。
type CategoryL10nProvider struct {
	model *productmodel.Model
}

// CategoryL10nProvider 返回分类的槽位 Provider，供组合根注册。
func (s *Service) CategoryL10nProvider() *CategoryL10nProvider {
	return &CategoryL10nProvider{model: s.m}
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

// L10nDirectory 是本模块的翻译目录实现（AGENTS.md 不变量 9：由组合根注册给 l10n）。
type L10nDirectory struct{ model *productmodel.Model }

// L10nDirectory 暴露实体目录实现；Service 只做装配，不缓存状态。
func (s *Service) L10nDirectory() *L10nDirectory { return &L10nDirectory{model: s.m} }

// ListL10nEntities 分页列举可翻译实体。
func (d *L10nDirectory) ListL10nEntities(ctx context.Context, projectID string, q l10ncontract.EntityQuery) (pagination.Result[l10ncontract.EntitySummary], error) {
	out := pagination.Result[l10ncontract.EntitySummary]{}
	page, limit := normalizeL10nPage(q)
	rows, total, err := d.model.ListL10nEntities(ctx, projectID, strings.TrimSpace(q.Keyword), limit, (page-1)*limit)
	if err != nil {
		return out, err
	}
	items := make([]l10ncontract.EntitySummary, 0, len(rows))
	for _, r := range rows {
		items = append(items, l10ncontract.EntitySummary{ID: r.ID, Title: r.Title, Path: r.Path, UpdatedAt: r.UpdatedAt})
	}
	out.Items = items
	out.Total = total
	out.Page = pagination.ClampPage(page, limit, total)
	out.Limit = limit
	return out, nil
}

func normalizeL10nPage(q l10ncontract.EntityQuery) (int, int) {
	page, limit := q.Page, q.Limit
	if page < 1 {
		page = 1
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	return page, limit
}

// L10nCategoryDirectory 是商品分类的翻译目录实现。
type L10nCategoryDirectory struct{ model *productmodel.Model }

// L10nCategoryDirectory 暴露分类目录实现；由组合根注册给 l10n。
func (s *Service) L10nCategoryDirectory() *L10nCategoryDirectory {
	return &L10nCategoryDirectory{model: s.m}
}

// ListL10nEntities 分页列举可翻译商品分类。
func (d *L10nCategoryDirectory) ListL10nEntities(ctx context.Context, projectID string, q l10ncontract.EntityQuery) (pagination.Result[l10ncontract.EntitySummary], error) {
	out := pagination.Result[l10ncontract.EntitySummary]{}
	page, limit := normalizeL10nPage(q)
	rows, total, err := d.model.ListL10nCategoryEntities(ctx, projectID, strings.TrimSpace(q.Keyword), limit, (page-1)*limit)
	if err != nil {
		return out, err
	}
	items := make([]l10ncontract.EntitySummary, 0, len(rows))
	for _, r := range rows {
		items = append(items, l10ncontract.EntitySummary{ID: r.ID, Title: r.Title, Path: r.Path, UpdatedAt: r.UpdatedAt})
	}
	out.Items = items
	out.Total = total
	out.Page = pagination.ClampPage(page, limit, total)
	out.Limit = limit
	return out, nil
}
