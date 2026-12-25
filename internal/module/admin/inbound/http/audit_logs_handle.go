package adminhttp

import (
	"context"
	"net/http"

	admindto "go_wp/internal/module/admin/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/response"
	"go_wp/pkg/utils/export"
	"go_wp/pkg/web"
)


type auditReader interface {
	AuditReport(context.Context, *admindto.AuditReportQuery) *admindto.AuditReport
	ExportAuditLogs(context.Context, admindto.AuditLogQuery, int) ([]admindto.AuditLogItem, error)
}

func (h *Handle) AuditLogsPage(c *web.Ctx) (any, error) {
	q, err := binding.Query[admindto.AuditReportQuery](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()
	data := h.audit.AuditReport(ctx, q)

	return data, nil
}

func auditExportColumns() []export.Column[admindto.AuditLogItem] {
	return []export.Column[admindto.AuditLogItem]{
		{Key: "time", Label: "时间", Extract: func(r admindto.AuditLogItem) any { return r.CreateTime }},
		{Key: "operator", Label: "操作人", Extract: func(r admindto.AuditLogItem) any { return r.OperatorName }},
		{Key: "operatorId", Label: "操作人ID", Extract: func(r admindto.AuditLogItem) any { return r.OperatorID }},
		{Key: "method", Label: "HTTP方法", Extract: func(r admindto.AuditLogItem) any { return r.Method }},
		{Key: "module", Label: "模块", Extract: func(r admindto.AuditLogItem) any { return r.Module }},
		{Key: "action", Label: "动作", Extract: func(r admindto.AuditLogItem) any { return r.ActionKind }},
		{Key: "path", Label: "请求路径", Extract: func(r admindto.AuditLogItem) any { return r.Path }},
		{Key: "status", Label: "状态码", Extract: func(r admindto.AuditLogItem) any { return r.StatusCode }},
		{Key: "latencyMs", Label: "耗时(ms)", Extract: func(r admindto.AuditLogItem) any { return r.LatencyMs }},
		{Key: "ip", Label: "客户端IP", Extract: func(r admindto.AuditLogItem) any { return r.ClientIP }},
		{Key: "query", Label: "脱敏参数", Extract: func(r admindto.AuditLogItem) any { return r.QuerySummary }},
		{Key: "userAgent", Label: "User-Agent", Extract: func(r admindto.AuditLogItem) any { return r.UserAgent }},
	}
}

func (h *Handle) AuditLogsExport(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[admindto.AuditExportQuery](c)
	if err != nil {
		return nil, err
	}
	format, err := export.ParseFormat(q.Format)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	cols, err := export.ResolveColumns(auditExportColumns(), q.Fields)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	items, err := h.audit.ExportAuditLogs(c.Request().Context(), q.AuditLogQuery, export.MaxRows)
	if err != nil {
		return nil, err
	}
	if err := writeAuditExport(c.Writer(), format, cols, items); err != nil {
		if !c.Written() {
			clearAuditDownloadHeaders(c.Writer())
			return nil, err
		}
		logger.Scene("admin").Error(err, "导出操作日志响应写入失败")
		return nil, response.ErrHandled
	}
	return nil, response.ErrHandled
}

func clearAuditDownloadHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Del("Content-Type")
	h.Del("Content-Disposition")
	h.Del("Cache-Control")
	h.Del("X-Content-Type-Options")
}

func writeAuditExport(w http.ResponseWriter, format string, cols []export.Column[admindto.AuditLogItem], items []admindto.AuditLogItem) error {
	export.SetDownloadHeaders(w, "audit-logs", format)
	if format == export.FormatJSON {
		return export.WriteJSON(w, cols, items)
	}
	return export.WriteXLSX(w, "操作日志", cols, items)
}
