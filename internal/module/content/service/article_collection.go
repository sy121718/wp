package contentservice

import (
	"context"
	"fmt"

	contentcontract "go_wp/internal/module/content/contract"
	contentenums "go_wp/internal/module/content/enums"
	"go_wp/pkg/builder/core"
)

// 与文章列表读取全部候选时的上限一致。跨模块不联表；先按内容顺序分批取数，再按站点实发结果分页。
const maxArticleCandidates = 5000

func (s *Service) siteArticlePage(ctx context.Context, projectID, siteID string, q core.CollectionQuery) (core.CollectionPage, error) {
	if s.publishedLocator == nil {
		return core.CollectionPage{}, fmt.Errorf("站点文章集合缺少展示实例发布索引")
	}
	const typ = contentcontract.EntityTypeArticle
	lang := core.BuildLang(ctx)
	fields := contentcontract.CollectionFieldWhitelist(typ)
	offset, limit, scan := max(0, q.Offset), q.Limit, q.ScanOffset
	if limit <= 0 {
		limit = 100
	}
	if scan < 0 || scan > maxArticleCandidates || offset > maxArticleCandidates || limit > maxArticleCandidates || scan > 0 && scan < offset {
		return core.CollectionPage{}, contentenums.Err(contentenums.ErrInvalidParam)
	}
	visible := 0
	if scan > 0 {
		visible = offset
	}
	page := core.CollectionPage{Total: -1}
	batch := min(100, max(16, limit+offset-visible))
	for scan < maxArticleCandidates {
		size := min(maxArticleCandidates-scan, batch)
		// 多读一条以识别末页与上限外的候选，避免按全工程行数谎报可见总数。
		rows, err := s.m.ListForCollection(ctx, projectID, typ, fields, q.Filter, scan, size+1)
		if err != nil {
			return core.CollectionPage{}, err
		}
		if len(rows) == 0 {
			page.Total = visible
			return page, nil
		}
		last := len(rows) <= size
		if !last {
			rows = rows[:size]
		}
		ids := make([]string, len(rows))
		for i, row := range rows {
			ids[i] = row.ID
		}
		paths, err := s.publishedLocator.PublishedSiteEntityPaths(ctx, projectID, siteID, typ, lang, ids)
		if err != nil {
			return core.CollectionPage{}, err
		}
		for i, row := range rows {
			path := paths[row.ID]
			if path == "" {
				continue
			}
			item, err := collectionItem(typ, q.Filter, row, path)
			if err != nil {
				return core.CollectionPage{}, err
			}
			if item == nil {
				continue
			}
			if len(page.Items) == limit {
				page.ScanOffset = scan + i
				return page, nil
			}
			if visible >= offset {
				page.Items = append(page.Items, item)
			}
			visible++
		}
		scan += len(rows)
		// 发布稀疏时扩大后续批次，避免每次只补一两条候选。
		batch = min(100, batch*2)
		if last {
			page.Total = visible
			return page, nil
		}
		if len(page.Items) == limit && scan < maxArticleCandidates {
			page.ScanOffset = scan
			return page, nil
		}
	}
	return core.CollectionPage{}, fmt.Errorf("站点文章候选超过 %d 条，请缩小筛选范围", maxArticleCandidates)
}
