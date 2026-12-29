package contenthttp

import (
	"context"
	"fmt"

	contentdto "go_wp/internal/module/content/dto"
	contentservice "go_wp/internal/module/content/service"
	"go_wp/pkg/binding"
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

// ArticlesExport 按当前筛选条件或勾选 ID 导出文章列表（xlsx / json / csv）。
func (h *Handle) ArticlesExport(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[contentdto.ArticleExportQuery](c)
	if err != nil {
		return nil, err
	}
	format, cols, projectID, rows, err := h.prepareArticlesExport(c.Context(), c.RequestOrigin(), q)
	if err != nil {
		return nil, err
	}
	return export.Serve(c, "content", fmt.Sprintf("articles-%s", projectID[:min(8, len(projectID))]), "文章", format, cols, rows)
}

func (h *Handle) prepareArticlesExport(ctx context.Context, origin string, q *contentdto.ArticleExportQuery) (string, []export.Column[contentservice.ArticleExportRow], string, []contentservice.ArticleExportRow, error) {
	format, err := export.ParseFormat(q.Format)
	if err != nil {
		return "", nil, "", nil, err
	}
	cols, err := export.ResolveColumns(articleExportColumns(), q.Fields)
	if err != nil {
		return "", nil, "", nil, err
	}
	rows, err := contentservice.ExportArticles(ctx, h.service, h.projects, h.publishedEntities, &q.ArticleListQuery, q.IDs, origin)
	return format, cols, q.ProjectID, rows, err
}
