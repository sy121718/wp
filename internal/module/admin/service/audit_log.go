package adminservice

import (
	"context"
	"strings"
	"time"

	admindto "go_wp/internal/module/admin/dto"
	adminmodel "go_wp/internal/module/admin/model"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
)

var canonicalAuditModuleCodes = []string{
	"sysconfig", "system", "admin", "role", "permission", "menu", "datarule",
	"product", "order", "user", "content", "inventory", "purchase", "payment",
	"fx", "mail", "project", "page", "block", "media", "seo", "analytics",
	"ai", "i18n", "l10n", "masterdata", "livechat", "imbot", "comment",
	"cart", "membership", "navigation", "webhook",
}

// RecordAudit 记录一条控制面操作审计日志（失败仅写告警日志，不阻断业务响应）。
func (s *Service) RecordAudit(ctx context.Context, rec admindto.AuditLogRecord) {
	if s == nil || s.audit == nil || strings.TrimSpace(rec.Path) == "" || strings.TrimSpace(rec.Method) == "" {
		return
	}
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()

	var pid *string
	if v := strings.TrimSpace(rec.ProjectID); v != "" {
		pid = &v
	}
	row := &adminmodel.AuditLogEntity{
		ProjectID:    pid,
		OperatorID:   rec.OperatorID,
		OperatorName: truncateStr(rec.OperatorName, 128),
		Method:       truncateStr(strings.ToUpper(strings.TrimSpace(rec.Method)), 16),
		Path:         truncateStr(strings.TrimSpace(rec.Path), 512),
		Module:       truncateStr(strings.TrimSpace(rec.Module), 64),
		Action:       truncateStr(strings.TrimSpace(rec.Action), 64),
		StatusCode:   rec.StatusCode,
		LatencyMs:    max(0, rec.LatencyMs),
		ClientIP:     truncateStr(strings.TrimSpace(rec.ClientIP), 64),
		UserAgent:    truncateStr(strings.TrimSpace(rec.UserAgent), 320),
		QuerySummary: truncateStr(strings.TrimSpace(rec.QuerySummary), 512),
		CreateTime:   time.Now(),
	}
	if err := s.audit.Insert(wctx, row); err != nil {
		logger.Scene("audit").With("path", row.Path).With("method", row.Method).Warn("写入操作审计日志失败: " + err.Error())
	}
}

func (s *Service) GetAuditSummary(ctx context.Context) admindto.AuditSummaryResp {
	if s == nil || s.audit == nil {
		return admindto.AuditSummaryResp{}
	}
	row, err := s.audit.Summary(ctx)
	if err != nil {
		return admindto.AuditSummaryResp{}
	}
	return admindto.AuditSummaryResp{
		Total:           row.Total,
		Today:           row.Today,
		Failed:          row.Failed,
		ActiveOperators: row.ActiveOperators,
		SettingTotal:    row.SettingTotal,
	}
}

func (s *Service) ListAuditLogs(ctx context.Context, f admindto.AuditLogFilter) (pagination.Result[admindto.AuditLogItem], []string, []string, error) {
	page, limit := clampPageLimit(f.Page, f.Limit, 20, 100)
	rows, total, err := s.audit.List(ctx, adminmodel.AuditQueryFilter{
		IDs:        f.IDs,
		Keyword:    f.Keyword,
		Module:     f.Module,
		Method:     f.Method,
		ActionType: f.ActionType,
		Operator:   f.Operator,
		Status:     f.Status,
		DateFrom:   f.DateFrom,
		DateTo:     f.DateTo,
		Page:       page,
		Limit:      limit,
	})
	if err != nil {
		return pagination.Result[admindto.AuditLogItem]{}, nil, nil, err
	}
	items := mapAuditItems(rows)
	dbMods, _ := s.audit.ListModules(ctx)
	ops, _ := s.audit.ListOperators(ctx)
	return pagination.Result[admindto.AuditLogItem]{Items: items, Total: total, Page: page, Limit: limit}, mergeAuditModuleCodes(dbMods), ops, nil
}

func (s *Service) ExportAuditLogs(ctx context.Context, f admindto.AuditLogFilter, maxRows int) ([]admindto.AuditLogItem, error) {
	rows, err := s.audit.ListForExport(ctx, adminmodel.AuditQueryFilter{
		IDs:        f.IDs,
		Keyword:    f.Keyword,
		Module:     f.Module,
		Method:     f.Method,
		ActionType: f.ActionType,
		Operator:   f.Operator,
		Status:     f.Status,
		DateFrom:   f.DateFrom,
		DateTo:     f.DateTo,
	}, maxRows)
	if err != nil {
		return nil, err
	}
	return mapAuditItems(rows), nil
}

func (s *Service) ListSettingAuditLogs(ctx context.Context, keyword, module, operator, dateFrom, dateTo string, page, limit int) (pagination.Result[admindto.SettingAuditItem], []string, []string, error) {
	page, limit = clampPageLimit(page, limit, 20, 100)
	rows, total, err := s.audit.ListSettingAudits(ctx, adminmodel.SettingAuditQueryFilter{
		Keyword:  keyword,
		Module:   module,
		Operator: operator,
		DateFrom: dateFrom,
		DateTo:   dateTo,
		Page:     page,
		Limit:    limit,
	})
	if err != nil {
		return pagination.Result[admindto.SettingAuditItem]{}, nil, nil, err
	}
	items := make([]admindto.SettingAuditItem, 0, len(rows))
	for _, r := range rows {
		pid := ""
		if r.ProjectID != nil {
			pid = *r.ProjectID
		}
		items = append(items, admindto.SettingAuditItem{
			ID:           r.ID,
			ProjectID:    pid,
			Module:       r.Module,
			SettingKey:   r.SettingKey,
			OldValue:     r.OldValue,
			NewValue:     r.NewValue,
			OperatorID:   r.OperatorID,
			OperatorName: r.OperatorName,
			CreateTime:   utils.NewJSONTime(r.CreateTime),
		})
	}
	dbMods, _ := s.audit.ListSettingModules(ctx)
	ops, _ := s.audit.ListSettingOperators(ctx)
	return pagination.Result[admindto.SettingAuditItem]{Items: items, Total: total, Page: page, Limit: limit}, mergeAuditModuleCodes(dbMods), ops, nil
}

func mapAuditItems(rows []adminmodel.AuditLogEntity) []admindto.AuditLogItem {
	items := make([]admindto.AuditLogItem, 0, len(rows))
	for _, r := range rows {
		pid := ""
		if r.ProjectID != nil {
			pid = *r.ProjectID
		}
		items = append(items, admindto.AuditLogItem{
			ID:           r.ID,
			ProjectID:    pid,
			OperatorID:   r.OperatorID,
			OperatorName: r.OperatorName,
			Method:       r.Method,
			Path:         r.Path,
			Module:       r.Module,
			Action:       r.Action,
			ActionKind:   classifyAuditActionKind(r.Method, r.Path, r.Action),
			StatusCode:   r.StatusCode,
			LatencyMs:    r.LatencyMs,
			ClientIP:     r.ClientIP,
			UserAgent:    r.UserAgent,
			QuerySummary: r.QuerySummary,
			CreateTime:   utils.NewJSONTime(r.CreateTime),
		})
	}
	return items
}

func mergeAuditModuleCodes(dbMods []string) []string {
	out := make([]string, 0, len(canonicalAuditModuleCodes)+len(dbMods))
	seen := make(map[string]bool, len(canonicalAuditModuleCodes)+len(dbMods))
	for _, code := range canonicalAuditModuleCodes {
		out = append(out, code)
		seen[code] = true
	}
	for _, m := range dbMods {
		m = strings.TrimSpace(m)
		if m == "" || seen[m] {
			continue
		}
		out = append(out, m)
		seen[m] = true
	}
	return out
}

func classifyAuditActionKind(method, path, action string) string {
	a := strings.ToLower(strings.TrimSpace(action))
	p := strings.ToLower(strings.TrimSpace(path))
	switch {
	case a == "login" || strings.HasSuffix(p, "/login"):
		return "login"
	case a == "logout" || strings.HasSuffix(p, "/logout"):
		return "logout"
	case a == "export" || strings.HasSuffix(p, "/export"):
		return "export"
	case strings.EqualFold(method, "DELETE") || strings.Contains(a, "delete") || a == "remove" || a == "unbind" || a == "revoke":
		return "delete"
	case a == "save" || strings.Contains(a, "save"):
		return "save"
	case a == "create" || strings.Contains(a, "create") || a == "add" || a == "bind" || a == "upload" || a == "import":
		return "create"
	case a == "update" || strings.Contains(a, "update") || a == "edit" || a == "patch":
		return "update"
	case a == "test" || a == "capture":
		return "test"
	case a == "activate" || a == "enable":
		return "enable"
	case a == "disable":
		return "disable"
	case a == "verify":
		return "verify"
	default:
		if a == "" {
			return strings.ToUpper(method)
		}
		return a
	}
}

func clampPageLimit(page, limit, defLimit, maxLimit int) (int, int) {
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = defLimit
	} else if limit > maxLimit {
		limit = maxLimit
	}
	return page, limit
}

func truncateStr(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes])
}
