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

type AuditEntries[T any] struct {
	Rows               []T
	Page               pagination.Page
	Modules, Operators []string
}

// AuditReport 保留两个独立分页结果；一侧查询失败时另一侧仍可使用。
type AuditReport struct {
	RequestedTab               string
	OpsFiltered, SetsFiltered  bool
	Summary                    AuditSummaryResp
	Ops                        AuditEntries[AuditLogItem]
	OpsFilter                  AuditLogQuery
	Sets                       AuditEntries[SettingAuditItem]
	SetsFilter                 SettingAuditQuery
	InvalidIDs, InvalidProject bool
	OpsFailed, SetsFailed      bool
}
