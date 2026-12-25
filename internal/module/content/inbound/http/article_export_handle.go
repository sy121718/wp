package contenthttp

import (
	"context"
	"fmt"
	contentenums "go_wp/internal/module/content/enums"
	contentservice "go_wp/internal/module/content/service"
	"net/http"
	"net/url"
	"strings"

	contentdto "go_wp/internal/module/content/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/response"
	"go_wp/pkg/utils/export"
	"go_wp/pkg/web"
)

func articleExportColumns() []export.Column[contentservice.ArticleExportRow] {
	return []export.Column[contentservice.ArticleExportRow]{
		{Key: "id", Label: "ID", Extract: func(r contentservice.ArticleExportRow) any { return r.Row.ID }},
		{Key: "title", Label: "标题", Extract: func(r contentservice.ArticleExportRow) any { return r.Row.Title }},
		{Key: "slug", Label: "路径", Extract: func(r contentservice.ArticleExportRow) any { return r.Row.Slug }},
		{Key: "category", Label: "分类", Extract: func(r contentservice.ArticleExportRow) any { return r.Row.CategoryName }},
		{Key: "excerpt", Label: "摘要", Extract: func(r contentservice.ArticleExportRow) any { return r.Row.Excerpt }},
		{Key: "published", Label: "已发布", Extract: func(r contentservice.ArticleExportRow) any { return r.Row.Published }},
		{Key: "publicUrl", Label: "线上链接", Extract: func(r contentservice.ArticleExportRow) any { return r.Row.PublicURL }},
		{Key: "featuredImage", Label: "封面图链接", Extract: func(r contentservice.ArticleExportRow) any { return r.FeaturedImage }},
		{Key: "revision", Label: "版本", Extract: func(r contentservice.ArticleExportRow) any { return r.Row.Revision }},
		{Key: "updatedAt", Label: "更新时间", Extract: func(r contentservice.ArticleExportRow) any { return r.Row.UpdatedAt }},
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

// ArticlesExport 按当前筛选条件或勾选 ID 导出文章列表（xlsx / json / csv）。
func (h *Handle) ArticlesExport(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[contentdto.ArticleListQuery](c)
	if err != nil {
		return nil, facing.WithStatus(contentenums.Err(contentenums.ErrInvalidParam), http.StatusBadRequest)
	}
	format, cols, projectID, rows, err := h.prepareArticlesExport(c.Request().Context(), c.Request().URL.Query(), articleRequestOrigin(c.Request()), q)
	if err != nil {
		return nil, err
	}
	if err := writeArticlesExport(c.Writer(), projectID, format, cols, rows); err != nil {
		if !c.Written() {
			clearArticleDownloadHeaders(c.Writer())
			return nil, err
		}
		logger.Scene("content").Error(err, "导出文章响应写入失败")
		return nil, response.ErrHandled
	}
	return nil, response.ErrHandled
}

func (h *Handle) prepareArticlesExport(ctx context.Context, qs url.Values, origin string, q *contentdto.ArticleListQuery) (string, []export.Column[contentservice.ArticleExportRow], string, []contentservice.ArticleExportRow, error) {
	format, err := export.ParseFormat(qs.Get("format"))
	if err != nil {
		return "", nil, "", nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	cols, err := export.ResolveColumns(articleExportColumns(), qs["fields"])
	if err != nil {
		return "", nil, "", nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	rows, err := contentservice.ExportArticles(ctx, h.svc, h.projects, h.publishedEntities, q, qs["ids"], origin)
	return format, cols, q.ProjectID, rows, err
}

func clearArticleDownloadHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Del("Content-Type")
	h.Del("Content-Disposition")
	h.Del("Cache-Control")
	h.Del("X-Content-Type-Options")
}

func writeArticlesExport(w http.ResponseWriter, projectID, format string, cols []export.Column[contentservice.ArticleExportRow], rows []contentservice.ArticleExportRow) error {
	export.SetDownloadHeaders(w, fmt.Sprintf("articles-%s", projectID[:min(8, len(projectID))]), format)
	if format == export.FormatCSV {
		return export.WriteCSV(w, cols, rows)
	}
	if format == export.FormatJSON {
		return export.WriteJSON(w, cols, rows)
	}
	return export.WriteXLSX(w, "文章", cols, rows)
}
