package commenthttp

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	commentdto "go_wp/internal/module/comment/dto"
	commentservice "go_wp/internal/module/comment/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"

	"go_wp/pkg/utils/export"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

func commentExportColumns() []export.Column[commentdto.AdminItem] {
	return []export.Column[commentdto.AdminItem]{
		{Key: "id", Label: "ID", Extract: func(it commentdto.AdminItem) any { return it.ID }},
		{Key: "entityType", Label: "实体类型", Extract: func(it commentdto.AdminItem) any { return it.EntityType }},
		{Key: "entityId", Label: "实体ID", Extract: func(it commentdto.AdminItem) any { return it.EntityID }},
		{Key: "userId", Label: "用户ID", Extract: func(it commentdto.AdminItem) any { return it.UserID }},
		{Key: "authorName", Label: "用户昵称", Extract: func(it commentdto.AdminItem) any { return it.AuthorName }},
		{Key: "rating", Label: "星级评分", Extract: func(it commentdto.AdminItem) any {
			if it.Rating == nil {
				return ""
			}
			return *it.Rating
		}},
		{Key: "verifiedPurchase", Label: "已购认证", Extract: func(it commentdto.AdminItem) any { return it.VerifiedPurchase }},
		{Key: "locale", Label: "语言区", Extract: func(it commentdto.AdminItem) any { return it.Locale }},
		{Key: "status", Label: "审核状态", Extract: func(it commentdto.AdminItem) any { return it.Status }},
		{Key: "isReply", Label: "是否回复", Extract: func(it commentdto.AdminItem) any { return it.IsReply }},
		{Key: "body", Label: "评论内容", Extract: func(it commentdto.AdminItem) any { return it.Body }},
		{Key: "reviewerId", Label: "审核人ID", Extract: func(it commentdto.AdminItem) any {
			if it.ReviewerID == nil {
				return ""
			}
			return *it.ReviewerID
		}},
		{Key: "reviewedAt", Label: "审核时间", Extract: func(it commentdto.AdminItem) any {
			if it.ReviewedAt == nil {
				return ""
			}
			return it.ReviewedAt.String()
		}},
		{Key: "createTime", Label: "提交时间", Extract: func(it commentdto.AdminItem) any { return it.CreateTime.String() }},
	}
}

// CommentsExport 按当前筛选条件或勾选 ID 导出评论数据（xlsx / csv / json），用于数据分析与用户画像。
func (h *Handle) CommentsExport(c *web.Ctx) {
	query, err := binding.Query[commentdto.CommentsPageQueryReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "comment", err)
		return
	}
	format, cols, selected, rows, err := h.prepareCommentsExport(c.Request().Context(), c.Request().URL.Query(), query)
	if err != nil {
		pageview.FailScene(c, "comment", err)
		return
	}
	writeCommentsExport(c.Writer(), selected, format, cols, rows)
}

func (h *Handle) prepareCommentsExport(
	ctx context.Context, qs url.Values, query *commentdto.CommentsPageQueryReq,
) (string, []export.Column[commentdto.AdminItem], string, []commentdto.AdminItem, error) {
	format, err := export.ParseFormat(qs.Get("format"))
	if err != nil {
		return "", nil, "", nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	cols, err := export.ResolveColumns(commentExportColumns(), qs["fields"])
	if err != nil {
		return "", nil, "", nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	projects, err := h.listProjects(ctx)
	if err != nil {
		return "", nil, "", nil, err
	}
	selected := pickCommentProject(query.ProjectID, projects)
	if selected == "" {
		selected = strings.TrimSpace(query.ProjectID)
	}
	rows, err := commentservice.ExportComments(ctx, h.svc, h.lookup, selected, qs["ids"], query)
	if err != nil {
		return "", nil, "", nil, err
	}
	return format, cols, selected, rows, nil
}

func writeCommentsExport(w http.ResponseWriter, selected, format string, cols []export.Column[commentdto.AdminItem], rows []commentdto.AdminItem) {
	prefix := selected
	if len(prefix) > 8 {
		prefix = prefix[:8]
	}
	if prefix == "" {
		prefix = "all"
	}
	export.SetDownloadHeaders(w, fmt.Sprintf("comments-%s", prefix), format)
	switch format {
	case export.FormatJSON:
		_ = export.WriteJSON(w, cols, rows)
	case export.FormatCSV:
		_ = export.WriteCSV(w, cols, rows)
	default:
		_ = export.WriteXLSX(w, "评论", cols, rows)
	}
}
