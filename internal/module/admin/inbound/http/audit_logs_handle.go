package adminhttp

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	admindto "go_wp/internal/module/admin/dto"
	"go_wp/pkg/facing"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils/export"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

const auditLogsPageTemplate = "admin/system/audit_logs"

type auditReader interface {
	GetAuditSummary(ctx context.Context) admindto.AuditSummaryResp
	ListAuditLogs(ctx context.Context, f admindto.AuditLogFilter) (pagination.Result[admindto.AuditLogItem], []string, []string, error)
	ExportAuditLogs(ctx context.Context, f admindto.AuditLogFilter, maxRows int) ([]admindto.AuditLogItem, error)
	ListSettingAuditLogs(ctx context.Context, keyword, module, operator, dateFrom, dateTo string, page, limit int) (pagination.Result[admindto.SettingAuditItem], []string, []string, error)
}

func auditFilterFromQuery(q map[string][]string) admindto.AuditLogFilter {
	get := func(k string) string {
		if vals := q[k]; len(vals) > 0 {
			return strings.TrimSpace(vals[0])
		}
		return ""
	}
	page, _ := strconv.Atoi(get("page"))
	limit, _ := strconv.Atoi(get("limit"))
	var ids []string
	for _, raw := range q["ids"] {
		for _, part := range strings.Split(raw, ",") {
			if id := strings.TrimSpace(part); id != "" {
				ids = append(ids, id)
			}
		}
	}
	return admindto.AuditLogFilter{
		IDs:        ids,
		Keyword:    get("keyword"),
		Module:     get("module"),
		Method:     strings.ToUpper(get("method")),
		ActionType: get("actionType"),
		Operator:   get("operator"),
		Status:     get("status"),
		DateFrom:   get("dateFrom"),
		DateTo:     get("dateTo"),
		Page:       page,
		Limit:      limit,
	}
}

func (h *Handle) AuditLogsPage(c *web.Ctx) {
	resp := h.buildAuditLogsPage(c.Request().Context(), c.Request().URL.Query())
	pageview.RenderPage(c, auditLogsPageTemplate, resp)
}

func (h *Handle) buildAuditLogsPage(ctx context.Context, q map[string][]string) *admindto.AuditLogsPageResp {
	get := func(k string) string {
		if vals := q[k]; len(vals) > 0 {
			return strings.TrimSpace(vals[0])
		}
		return ""
	}
	setPage, _ := strconv.Atoi(get("setPage"))
	filter := auditFilterFromQuery(q)

	setKeyword, setModule, setOperator := get("setKeyword"), get("setModule"), get("setOperator")
	setDateFrom, setDateTo := get("setDateFrom"), get("setDateTo")

	opsHasFilter := filter.Keyword != "" || filter.Module != "" || filter.Method != "" ||
		filter.ActionType != "" || filter.Operator != "" || filter.Status != "" ||
		filter.DateFrom != "" || filter.DateTo != ""
	setsHasFilter := setKeyword != "" || setModule != "" || setOperator != "" ||
		setDateFrom != "" || setDateTo != ""

	activeTab := "ops"
	if strings.EqualFold(get("tab"), "settings") || setsHasFilter || setPage > 0 {
		if !strings.EqualFold(get("tab"), "ops") {
			activeTab = "settings"
		}
	}

	resp := &admindto.AuditLogsPageResp{
		ActiveTab:     activeTab,
		OpsFilter:     filter,
		OpsHasFilter:  opsHasFilter,
		SetKeyword:    setKeyword,
		SetModule:     setModule,
		SetOperator:   setOperator,
		SetDateFrom:   setDateFrom,
		SetDateTo:     setDateTo,
		SetsHasFilter: setsHasFilter,
	}
	if h.audit != nil {
		resp.Summary = h.audit.GetAuditSummary(ctx)
		if opsRes, opsMods, opsOperators, err := h.audit.ListAuditLogs(ctx, filter); err != nil {
			resp.LoadErr = err.Error()
		} else {
			resp.Ops, resp.OpsPagination = opsRes.Items, opsRes
			resp.OpsModules, resp.OpsOperators = opsMods, opsOperators
			resp.OpsTotalText = strconv.FormatInt(opsRes.Total, 10)
		}
		if setsRes, setsMods, setsOperators, serr := h.audit.ListSettingAuditLogs(ctx, setKeyword, setModule, setOperator, setDateFrom, setDateTo, setPage, 20); serr != nil && resp.LoadErr == "" {
			resp.LoadErr = serr.Error()
		} else if serr == nil {
			resp.Sets, resp.SetsPagination = setsRes.Items, setsRes
			resp.SetsModules, resp.SetsOperators = setsMods, setsOperators
			resp.SetsTotalText = strconv.FormatInt(setsRes.Total, 10)
		}
	}
	return resp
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

func (h *Handle) AuditLogsExport(c *web.Ctx) {
	format, cols, items, err := h.prepareAuditExport(c.Request().Context(), c.Request().URL.Query())
	if err != nil {
		pageview.FailScene(c, "audit_export", err)
		return
	}
	writeAuditExport(c.Writer(), format, cols, items)
}

func (h *Handle) prepareAuditExport(ctx context.Context, qs map[string][]string) (string, []export.Column[admindto.AuditLogItem], []admindto.AuditLogItem, error) {
	rawFmt := ""
	if vals := qs["format"]; len(vals) > 0 {
		rawFmt = vals[0]
	}
	format, err := export.ParseFormat(rawFmt)
	if err != nil {
		return "", nil, nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	cols, err := export.ResolveColumns(auditExportColumns(), qs["fields"])
	if err != nil {
		return "", nil, nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	items, err := h.audit.ExportAuditLogs(ctx, auditFilterFromQuery(qs), export.MaxRows)
	return format, cols, items, err
}

func writeAuditExport(w http.ResponseWriter, format string, cols []export.Column[admindto.AuditLogItem], items []admindto.AuditLogItem) {
	export.SetDownloadHeaders(w, "audit-logs", format)
	if format == export.FormatJSON {
		_ = export.WriteJSON(w, cols, items)
		return
	}
	_ = export.WriteXLSX(w, "操作日志", cols, items)
}
