package l10ncontract

import (
	"context"
	"strings"
	"time"

	"go_wp/pkg/pagination"
)

// EntityRow 声明各模块翻译目录查询行必须具备的最小事实访问器。
// 各模块 model 的行投影实现这四个方法后，可直接把查询函数交给 NewEntityDirectory。
type EntityRow interface {
	EntityID() string
	EntityTitle() string
	EntityPath() string
	EntityUpdatedAt() time.Time
}

// EntityQueryFunc 是模块 model 的分页查询函数签名：按工程与关键字返回一页行与总数。
type EntityQueryFunc[R EntityRow] func(ctx context.Context, projectID, keyword string, limit, offset int) ([]R, int64, error)

type entityDirectory[R EntityRow] struct {
	query func(ctx context.Context, projectID, keyword string, limit, offset int) ([]R, int64, error)
}

// NewEntityDirectory 用模块自己的查询函数构造通用翻译目录适配。
// 分页归一（page≥1、limit 默认 20、上限 100）与 EntitySummary 转换只保留这一份。
func NewEntityDirectory[R EntityRow](query EntityQueryFunc[R]) EntityLister {
	return &entityDirectory[R]{query: query}
}

// ListL10nEntities 分页列举实体。
func (d *entityDirectory[R]) ListL10nEntities(ctx context.Context, projectID string, q EntityQuery) (pagination.Result[EntitySummary], error) {
	out := pagination.Result[EntitySummary]{}
	page, limit := normalizeEntityPage(q)
	rows, total, err := d.query(ctx, projectID, strings.TrimSpace(q.Keyword), limit, pagination.PageOffset(page, limit))
	if err != nil {
		return out, err
	}
	paging := pagination.NewPage(total, page, limit)
	if total > 0 && page != paging.Page {
		rows, _, err = d.query(ctx, projectID, strings.TrimSpace(q.Keyword), limit, paging.Start-1)
		if err != nil {
			return out, err
		}
	}
	items := make([]EntitySummary, 0, len(rows))
	for _, r := range rows {
		items = append(items, EntitySummary{
			ID:        r.EntityID(),
			Title:     r.EntityTitle(),
			Path:      r.EntityPath(),
			UpdatedAt: r.EntityUpdatedAt(),
		})
	}
	out.Items = items
	out.PageFacts = paging
	return out, nil
}

// normalizeEntityPage 归一化分页：page≥1，limit 默认 20、上限 100。
func normalizeEntityPage(q EntityQuery) (int, int) {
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
