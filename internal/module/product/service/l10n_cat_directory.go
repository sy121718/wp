package productservice

import (
	"context"
	"strings"

	l10ncontract "go_wp/internal/module/l10n/contract"
	productmodel "go_wp/internal/module/product/model"
	"go_wp/pkg/pagination"
)

// L10nCategoryDirectory 是商品分类的翻译目录实现。
type L10nCategoryDirectory struct{ model *productmodel.Model }

// L10nCategoryDirectory 暴露分类目录实现。
// NewL10nCategoryDirectory 构造目录实现；组合根与测试都经它，不依赖 Service 装配。
func NewL10nCategoryDirectory(model *productmodel.Model) *L10nCategoryDirectory {
	return &L10nCategoryDirectory{model: model}
}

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
