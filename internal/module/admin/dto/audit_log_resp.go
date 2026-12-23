package admindto

import (
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
)

// AuditLogRecord 是中间件写入 sys_audit_logs 的单条记录。
type AuditLogRecord struct {
	ProjectID    string
	OperatorID   int64
	OperatorName string
	Method       string
	Path         string
	Module       string
	Action       string
	StatusCode   int
	LatencyMs    int64
	ClientIP     string
	UserAgent    string
	QuerySummary string
}

type AuditSummaryResp struct {
	Total           int64
	Today           int64
	Failed          int64
	ActiveOperators int64
	SettingTotal    int64
}

type AuditLogFilter struct {
	IDs        []string
	Keyword    string `form:"keyword"`
	Module     string `form:"module"`
	Method     string `form:"method"`
	ActionType string `form:"actionType"`
	Operator   string `form:"operator"`
	Status     string `form:"status"`
	DateFrom   string `form:"dateFrom"`
	DateTo     string `form:"dateTo"`
	Page       int    `form:"page"`
	Limit      int    `form:"limit"`
}

type AuditLogItem struct {
	ID           string
	ProjectID    string
	OperatorID   int64
	OperatorName string
	Method       string
	Path         string
	Module       string
	Action       string
	ActionKind   string
	StatusCode   int
	LatencyMs    int64
	ClientIP     string
	UserAgent    string
	QuerySummary string
	CreateTime   utils.JSONTime
}

type SettingAuditItem struct {
	ID           string
	ProjectID    string
	Module       string
	SettingKey   string
	OldValue     string
	NewValue     string
	OperatorID   string
	OperatorName string
	CreateTime   utils.JSONTime
}

type AuditLogsPageResp struct {
	ActiveTab      string
	Summary        AuditSummaryResp
	Ops            []AuditLogItem
	OpsPagination  pagination.Result[AuditLogItem]
	OpsModules     []string
	OpsOperators   []string
	OpsFilter      AuditLogFilter
	OpsHasFilter   bool
	OpsTotalText   string
	Sets           []SettingAuditItem
	SetsPagination pagination.Result[SettingAuditItem]
	SetsModules    []string
	SetsOperators  []string
	SetsTotalText  string
	SetProjectID   string
	SetKeyword     string
	SetModule      string
	SetOperator    string
	SetDateFrom    string
	SetDateTo      string
	SetsHasFilter  bool
	LoadErrKey     string
}
