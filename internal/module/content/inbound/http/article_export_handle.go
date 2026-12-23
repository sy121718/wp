package contenthttp

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	contentdto "go_wp/internal/module/content/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/utils/export"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

const articleExportPageSize = 200

type articleExportRow struct {
	Row           contentdto.ArticleListRowResp
	FeaturedImage string
}

func articleExportColumns() []export.Column[articleExportRow] {
	return []export.Column[articleExportRow]{
		{Key: "id", Label: "ID", Extract: func(r articleExportRow) any { return r.Row.ID }},
		{Key: "title", Label: "标题", Extract: func(r articleExportRow) any { return r.Row.Title }},
		{Key: "slug", Label: "路径", Extract: func(r articleExportRow) any { return r.Row.Slug }},
		{Key: "category", Label: "分类", Extract: func(r articleExportRow) any { return r.Row.CategoryName }},
		{Key: "excerpt", Label: "摘要", Extract: func(r articleExportRow) any { return r.Row.Excerpt }},
		{Key: "published", Label: "已发布", Extract: func(r articleExportRow) any { return r.Row.Published }},
		{Key: "publicUrl", Label: "线上链接", Extract: func(r articleExportRow) any { return r.Row.PublicURL }},
		{Key: "featuredImage", Label: "封面图链接", Extract: func(r articleExportRow) any { return r.FeaturedImage }},
		{Key: "revision", Label: "版本", Extract: func(r articleExportRow) any { return r.Row.Revision }},
		{Key: "updatedAt", Label: "更新时间", Extract: func(r articleExportRow) any { return r.Row.UpdatedAt }},
	}
}

func articleRequestOrigin(r *http.Request) string {
	if r == nil || strings.TrimSpace(r.Host) == "" {
		return ""
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + r.Host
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

// ArticlesExport 按当前筛选条件或勾选 ID 导出文章列表（xlsx / json）。
func (h *Handle) ArticlesExport(c *web.Ctx) {
	q, _ := binding.ParseQuery[contentdto.ArticleListQuery](c)
	format, cols, projectID, rows, err := h.prepareArticlesExport(c.Request().Context(), c.Request().URL.Query(), articleRequestOrigin(c.Request()), q)
	if err != nil {
		pageview.FailScene(c, "article_export", err)
		return
	}
	writeArticlesExport(c.Writer(), projectID, format, cols, rows)
}

func (h *Handle) prepareArticlesExport(ctx context.Context, qs url.Values, origin string, q *contentdto.ArticleListQuery) (string, []export.Column[articleExportRow], string, []articleExportRow, error) {
	format, err := export.ParseFormat(qs.Get("format"))
	if err != nil {
		return "", nil, "", nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	cols, err := export.ResolveColumns(articleExportColumns(), qs["fields"])
	if err != nil {
		return "", nil, "", nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	if q == nil {
		q = &contentdto.ArticleListQuery{}
	}
	q.Normalize()
	projectID := articleProjectOrDefault(q.ProjectID, articleProjectOptions(ctx, h))
	rows, err := h.collectArticleExportRows(ctx, qs["ids"], origin, projectID, q)
	return format, cols, projectID, rows, err
}

func (h *Handle) collectArticleExportRows(ctx context.Context, rawIDs []string, origin, projectID string, q *contentdto.ArticleListQuery) ([]articleExportRow, error) {
	published := articlePublishedPathsOf(ctx, h, projectID)
	publishedIDs := sortedPathIDs(published)
	cats := articleCategoryOptionsOf(ctx, h, projectID)
	idFilter := parseStringIDSet(rawIDs)
	catID := ""
	if len(q.CategoryIDs) > 0 {
		catID = q.CategoryIDs[0]
	}
	rows := make([]articleExportRow, 0)
	for page := 1; ; page++ {
		res, err := h.svc.ListPage(ctx, &contentdto.ListPageReq{
			ProjectID: projectID, EntityType: articleEntityType, Keyword: q.Keyword,
			CategoryID: catID, CategoryIDs: q.CategoryIDs, Status: q.Status,
			PublishedIDs: publishedIDs, DateFrom: q.DateFrom, DateTo: q.DateTo,
			Page: page, Limit: articleExportPageSize,
		})
		if err != nil {
			return nil, err
		}
		if res == nil || len(res.Items) == 0 {
			break
		}
		for _, it := range res.Items {
			if it == nil || (len(idFilter) > 0 && !idFilter[it.ID]) {
				continue
			}
			row := articleListRow(it, published[it.ID], projectID, cats)
			row.PublicURL = articleAbsURL(origin, row.PublicURL)
			rows = append(rows, articleExportRow{Row: row, FeaturedImage: articleAbsURL(origin, articleStr(it.Data, "featuredImage"))})
			if len(rows) > export.MaxRows {
				return nil, facing.WithStatus(export.ErrTooManyRows, http.StatusBadRequest)
			}
		}
		if int64(page*articleExportPageSize) >= res.Total || len(res.Items) < articleExportPageSize {
			break
		}
	}
	return rows, nil
}

func parseStringIDSet(rawIDs []string) map[string]bool {
	out := map[string]bool{}
	for _, raw := range rawIDs {
		for _, part := range strings.Split(raw, ",") {
			if id := strings.TrimSpace(part); id != "" {
				out[id] = true
			}
		}
	}
	return out
}

func writeArticlesExport(w http.ResponseWriter, projectID, format string, cols []export.Column[articleExportRow], rows []articleExportRow) {
	export.SetDownloadHeaders(w, fmt.Sprintf("articles-%s", projectID[:min(8, len(projectID))]), format)
	if format == export.FormatJSON {
		_ = export.WriteJSON(w, cols, rows)
		return
	}
	_ = export.WriteXLSX(w, "文章", cols, rows)
}
