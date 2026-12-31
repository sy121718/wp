package adminservice

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"

	admindto "go_wp/internal/module/admin/dto"
	adminenums "go_wp/internal/module/admin/enums"
	adminmodel "go_wp/internal/module/admin/model"
	"go_wp/pkg/facing"
	"go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
	"go_wp/pkg/web/actor"
)

// RequireActiveSuperAdminTx 不接受系统身份或仅凭缓存的超管判断。
func (s *Service) RequireActiveSuperAdminTx(ctx context.Context, tx *gorm.DB) error {
	if err := adminmodel.RequireGovernanceTx(ctx, tx); err != nil {
		return err
	}
	id := actor.From(ctx).ID
	if id <= 0 {
		return facing.WithStatus(adminenums.Err(adminenums.MsgUnauthorized), http.StatusUnauthorized)
	}
	if s == nil || s.audit == nil {
		return errors.New("admin governance: 审计模型未初始化")
	}
	row, err := s.audit.GovernanceAdminTx(ctx, tx, uint64(id))
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return facing.WithStatus(adminenums.Err(adminenums.MsgUnauthorized), http.StatusUnauthorized)
	}
	if err != nil {
		return err
	}
	if row.Status != adminmodel.AdminStatusActive || row.IsAdmin != 1 {
		return facing.WithStatus(adminenums.Err(adminenums.ErrSuperAdminOnly), http.StatusForbidden)
	}
	return nil
}

func governanceSummary(input admindto.GovernanceAudit) (string, error) {
	id, err := uuid.Parse(input.SubjectID)
	if err != nil || id == uuid.Nil || len(input.SubjectID) != 36 {
		return "", adminenums.BadRequest()
	}
	switch input.TargetKind {
	case "subject", "member", "project", "site_grant", "resource_grant":
	default:
		return "", adminenums.BadRequest()
	}
	switch input.Action {
	case "create", "bind", "grant", "revoke", "enable", "disable":
	default:
		return "", adminenums.BadRequest()
	}
	switch input.Capability {
	case "", "view", "edit", "launch", "stock":
	default:
		return "", adminenums.BadRequest()
	}
	if !utf8.ValidString(input.TargetKey) || strings.TrimSpace(input.TargetKey) == "" || len(input.TargetKey) > 80 || !utf8.ValidString(input.Reason) || strings.TrimSpace(input.Reason) == "" || utf8.RuneCountInString(input.Reason) > 64 || input.BeforeRevision < 0 || input.AfterRevision <= input.BeforeRevision || (input.Action == "create" && (input.BeforeRevision != 0 || input.AfterRevision != 1)) {
		return "", adminenums.BadRequest()
	}
	summary := struct {
		SubjectID      string `json:"s"`
		TargetKind     string `json:"k"`
		TargetKey      string `json:"id"`
		Capability     string `json:"a"`
		BeforeRevision int64  `json:"b"`
		AfterRevision  int64  `json:"n"`
		Reason         string `json:"r"`
	}{input.SubjectID, input.TargetKind, input.TargetKey, input.Capability, input.BeforeRevision, input.AfterRevision, input.Reason}
	encoded, err := jsonx.Marshal(summary)
	if err != nil {
		return "", fmt.Errorf("编码治理审计摘要: %w", err)
	}
	if len(encoded) > 512 {
		return "", adminenums.BadRequest()
	}
	return string(encoded), nil
}

// RecordGovernanceTx 写已提交业务事实；错误必须由外层事务传播并回滚。
func (s *Service) RecordGovernanceTx(ctx context.Context, tx *gorm.DB, input admindto.GovernanceAudit) error {
	if err := s.RequireActiveSuperAdminTx(ctx, tx); err != nil {
		return err
	}
	summary, err := governanceSummary(input)
	if err != nil {
		return err
	}
	a := actor.From(ctx)
	row := &adminmodel.AuditLogEntity{OperatorID: a.ID, OperatorName: truncateStr(a.Name, 128), Method: "INTERNAL", Path: "businessentity/governance", Module: "businessentity", Action: "governance." + input.Action, StatusCode: 200, QuerySummary: summary, CreateTime: time.Now()}
	if input.TargetKind == "project" {
		id, err := uuid.Parse(input.TargetKey)
		if err != nil || id == uuid.Nil || len(input.TargetKey) != 36 {
			return adminenums.BadRequest()
		}
		row.ProjectID = &input.TargetKey
	}
	if err := s.audit.InsertTx(ctx, tx, row); err != nil {
		return fmt.Errorf("写入治理审计: %w", err)
	}
	return nil
}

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

func (s *Service) GetAuditSummary(ctx context.Context, projectID string) admindto.AuditSummaryResp {
	if s == nil || s.audit == nil {
		return admindto.AuditSummaryResp{}
	}
	row, err := s.audit.Summary(ctx, projectID)
	if err != nil {
		logger.Scene("audit").With("project_id", projectID).Error(err, "加载审计汇总指标失败")
	}
	return admindto.AuditSummaryResp{
		Total:           row.Total,
		Today:           row.Today,
		Failed:          row.Failed,
		ActiveOperators: row.ActiveOperators,
		SettingTotal:    row.SettingTotal,
	}
}

func auditOperations(q admindto.AuditLogQuery) (admindto.AuditLogQuery, error) {
	var ids []string
	for _, raw := range q.IDs {
		for _, part := range strings.Split(raw, ",") {
			id := strings.TrimSpace(part)
			if id == "" {
				continue
			}
			if len(id) != 36 || uuid.Validate(id) != nil {
				return admindto.AuditLogQuery{}, adminenums.BadRequest()
			}
			ids = append(ids, id)
		}
	}
	q.IDs = ids
	q.Keyword = strings.TrimSpace(q.Keyword)
	q.Module = strings.TrimSpace(q.Module)
	q.Method = strings.ToUpper(strings.TrimSpace(q.Method))
	q.ActionType = strings.TrimSpace(q.ActionType)
	q.Operator = strings.TrimSpace(q.Operator)
	q.Status = strings.TrimSpace(q.Status)
	q.DateFrom = strings.TrimSpace(q.DateFrom)
	q.DateTo = strings.TrimSpace(q.DateTo)
	return q, nil
}

func auditQueryFilter(f admindto.AuditLogQuery) adminmodel.AuditQueryFilter {
	return adminmodel.AuditQueryFilter{
		IDs: f.IDs, Keyword: f.Keyword, Module: f.Module, Method: f.Method, ActionType: f.ActionType,
		Operator: f.Operator, Status: f.Status, DateFrom: f.DateFrom, DateTo: f.DateTo,
	}
}

// AuditReport 操作流水属于平台，设置变更按工程隔离，两侧独立校验和加载。
func (s *Service) AuditReport(ctx context.Context, q *admindto.AuditReportQuery) *admindto.AuditReport {
	f := q.SettingAuditQuery
	f.ProjectID = strings.TrimSpace(f.ProjectID)
	if f.ProjectID == "" {
		f.ProjectID = strings.TrimSpace(q.ProjectID)
	}
	f.Keyword = strings.TrimSpace(f.Keyword)
	f.Module = strings.TrimSpace(f.Module)
	f.Operator = strings.TrimSpace(f.Operator)
	f.DateFrom = strings.TrimSpace(f.DateFrom)
	f.DateTo = strings.TrimSpace(f.DateTo)
	page, _ := pagination.ParsePageParams(f.Page, "")
	if page <= 0 {
		f.Page = ""
	}
	ops, err := auditOperations(q.AuditLogQuery)
	report := &admindto.AuditReport{
		RequestedTab: strings.ToLower(strings.TrimSpace(q.Tab)),
		OpsFiltered:  len(ops.IDs) > 0 || ops.Keyword != "" || ops.Module != "" || ops.Method != "" || ops.ActionType != "" || ops.Operator != "" || ops.Status != "" || ops.DateFrom != "" || ops.DateTo != "",
		SetsFiltered: f.Keyword != "" || f.Module != "" || f.Operator != "" || f.DateFrom != "" || f.DateTo != "",
		OpsFilter:    ops, SetsFilter: f,
		InvalidIDs:     err != nil,
		InvalidProject: f.ProjectID != "" && (len(f.ProjectID) != 36 || uuid.Validate(f.ProjectID) != nil),
	}
	if !report.InvalidIDs {
		report.Ops, err = s.listAuditLogs(ctx, ops)
		if err != nil {
			logger.Scene("audit").Error(err, "加载操作审计日志失败")
			report.OpsFailed = true
		}
	}
	if !report.InvalidProject {
		report.Summary = s.GetAuditSummary(ctx, f.ProjectID)
		report.Sets, err = s.listSettingAuditLogs(ctx, f, page)
		if err != nil {
			logger.Scene("audit").Error(err, "加载设置变更审计日志失败")
			report.SetsFailed = true
		}
	}
	return report
}

func (s *Service) listAuditLogs(ctx context.Context, f admindto.AuditLogQuery) (admindto.AuditEntries[admindto.AuditLogItem], error) {
	page, limit := pagination.ParsePageParams(f.Page, f.Limit)
	rows, total, err := s.audit.List(ctx, auditQueryFilter(f), pagination.ByPage(page, limit))
	if err != nil {
		return admindto.AuditEntries[admindto.AuditLogItem]{}, err
	}
	items := mapAuditItems(rows)
	dbMods, _ := s.audit.ListModules(ctx)
	ops, _ := s.audit.ListOperators(ctx)
	return admindto.AuditEntries[admindto.AuditLogItem]{
		Rows: items, Page: pagination.NewPage(total, page, limit),
		Modules: mergeAuditModuleCodes(dbMods), Operators: ops,
	}, nil
}

func (s *Service) ExportAuditLogs(ctx context.Context, q admindto.AuditLogQuery, maxRows int) ([]admindto.AuditLogItem, error) {
	f, err := auditOperations(q)
	if err != nil {
		return nil, err
	}
	rows, err := s.audit.ListForExport(ctx, auditQueryFilter(f), maxRows)
	if err != nil {
		return nil, err
	}
	return mapAuditItems(rows), nil
}

func (s *Service) listSettingAuditLogs(ctx context.Context, f admindto.SettingAuditQuery, page int) (admindto.AuditEntries[admindto.SettingAuditItem], error) {
	page, limit := pagination.NormalizePageParams(page, 20, 20, 100)
	rows, total, err := s.audit.ListSettingAudits(ctx, adminmodel.SettingAuditQueryFilter{
		ProjectID: f.ProjectID, Keyword: f.Keyword, Module: f.Module, Operator: f.Operator, DateFrom: f.DateFrom, DateTo: f.DateTo,
	}, pagination.ByPage(page, limit))
	if err != nil {
		return admindto.AuditEntries[admindto.SettingAuditItem]{}, err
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
	dbMods, _ := s.audit.ListSettingModules(ctx, f.ProjectID)
	ops, _ := s.audit.ListSettingOperators(ctx, f.ProjectID)
	return admindto.AuditEntries[admindto.SettingAuditItem]{
		Rows: items, Page: pagination.NewPage(total, page, limit),
		Modules: mergeAuditModuleCodes(dbMods), Operators: ops,
	}, nil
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

func truncateStr(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes])
}
