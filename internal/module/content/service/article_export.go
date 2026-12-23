package contentservice

import (
	"context"
	"github.com/google/uuid"
	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	presentationcontract "go_wp/internal/module/presentation/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/facing"
	"go_wp/pkg/utils/export"
	"net/http"
	"slices"
	"strings"
)

type ArticleExportRow struct {
	Row           contentdto.ArticleListRowResp
	FeaturedImage string
}

func articleAbsURL(origin, raw string) string {
	u := strings.TrimSpace(raw)
	if u == "" || strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") || origin == "" {
		return u
	}
	if !strings.HasPrefix(u, "/") {
		u = "/" + u
	}
	return origin + u
}

// ExportArticles 使用文章列表同一筛选和有效页参数，勾选范围也进入计数与取数条件。
func ExportArticles(ctx context.Context, reader contentcontract.ContentService, projects projectcontract.ProjectReader, index presentationcontract.PublishedEntityIndex, q *contentdto.ArticleListQuery, rawIDs []string, origin string) ([]ArticleExportRow, error) {
	q.Normalize()
	req := &contentdto.ListPageReq{EntityType: contentcontract.EntityTypeArticle, Keyword: q.Keyword, CategoryIDs: q.CategoryIDs, Status: q.Status, DateFrom: q.DateFrom, DateTo: q.DateTo, Page: 1, Limit: 100}
	for _, raw := range rawIDs {
		for _, part := range strings.Split(raw, ",") {
			id, err := uuid.Parse(strings.TrimSpace(part))
			if err != nil || id == uuid.Nil {
				return nil, contentenums.Err(contentenums.ErrInvalidParam)
			}
			req.SelectedIDs = append(req.SelectedIDs, id.String())
		}
	}
	pid, err := articleProject(ctx, projects, q.ProjectID)
	if err != nil {
		return nil, err
	}
	q.ProjectID = pid
	req.ProjectID = pid
	var paths map[string]string
	if index != nil {
		paths, err = index.PublishedEntityIndex(ctx, pid, req.EntityType, "")
		if err != nil {
			return nil, err
		}
		for id, path := range paths {
			if strings.TrimSpace(path) != "" {
				req.PublishedIDs = append(req.PublishedIDs, id)
			}
		}
		slices.Sort(req.PublishedIDs)
	}
	cats, err := reader.ListAllArticleCategories(ctx, pid)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]string, len(cats))
	for _, cat := range cats {
		if cat != nil {
			byID[cat.ID] = scalarString(cat.Data["title"])
		}
	}
	rows := make([]ArticleExportRow, 0)
	for {
		result, err := reader.ListPage(ctx, req)
		if err != nil {
			return nil, err
		}
		if result == nil || result.Pagination.Page != req.Page {
			return nil, contentenums.Err(contentenums.ErrInvalidParam)
		}
		if result.Total > export.MaxRows || len(rows)+len(result.Items) > export.MaxRows {
			return nil, facing.WithStatus(export.ErrTooManyRows, http.StatusBadRequest)
		}
		for _, it := range result.Items {
			names := articleExportCategoryNames(it.Data, byID)
			path := strings.TrimSpace(paths[it.ID])
			row := contentdto.ArticleListRowResp{ID: it.ID, Title: scalarString(it.Data["title"]), Excerpt: scalarString(it.Data["excerpt"]), Slug: it.Slug, Revision: it.Revision, UpdatedAt: it.UpdatedAt, Published: path != "", PublicURL: articleAbsURL(origin, path), CategoryName: names}
			rows = append(rows, ArticleExportRow{Row: row, FeaturedImage: articleAbsURL(origin, scalarString(it.Data["featuredImage"]))})
		}
		if !result.Pagination.HasNext {
			return rows, nil
		}
		req.Page = result.Pagination.NextPage
	}
}
func articleExportCategoryNames(data map[string]any, byID map[string]string) string {
	var ids []string
	switch list := data["categoryIds"].(type) {
	case []string:
		ids = list
	case []any:
		for _, item := range list {
			ids = append(ids, scalarString(item))
		}
	}
	if len(ids) == 0 {
		ids = []string{scalarString(data["categoryId"])}
	}
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		if name := strings.TrimSpace(byID[id]); name != "" {
			names = append(names, name)
		}
	}
	return strings.Join(names, "、")
}
