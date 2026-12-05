package navigationservice

import (
	"context"
	"strings"

	l10ncontract "go_wp/internal/module/l10n/contract"
	navigationmodel "go_wp/internal/module/navigation/model"
	"go_wp/pkg/pagination"
)

// L10nDirectory 是本模块的翻译目录实现（AGENTS.md 不变量 9：由组合根注册给 l10n）。
type L10nDirectory struct{ model *navigationmodel.Model }

// L10nDirectory 暴露实体目录实现；Service 只做装配，不缓存状态。
// NewL10nDirectory 构造目录实现；组合根与测试都经它，不依赖 Service 装配。
func NewL10nDirectory(model *navigationmodel.Model) *L10nDirectory {
	return &L10nDirectory{model: model}
}

func (s *Service) L10nDirectory() *L10nDirectory { return NewL10nDirectory(s.m) }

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
