package admindto

// AuditLogQuery 由操作流水与导出共用。分页参数保留原值，业务层分别处理两组分页的缺省与越界。
type AuditLogQuery struct {
	IDs        []string `form:"ids"`
	Keyword    string   `form:"keyword"`
	Module     string   `form:"module"`
	Method     string   `form:"method"`
	ActionType string   `form:"actionType"`
	Operator   string   `form:"operator"`
	Status     string   `form:"status"`
	DateFrom   string   `form:"dateFrom"`
	DateTo     string   `form:"dateTo"`
	Page       string   `form:"page"`
	Limit      string   `form:"limit"`
}

type SettingAuditQuery struct {
	ProjectID string `form:"project"`
	Keyword   string `form:"setKeyword"`
	Module    string `form:"setModule"`
	Operator  string `form:"setOperator"`
	DateFrom  string `form:"setDateFrom"`
	DateTo    string `form:"setDateTo"`
	Page      string `form:"setPage"`
}

type AuditReportQuery struct {
	AuditLogQuery
	SettingAuditQuery
	ProjectID string `form:"projectId"`
	Tab       string `form:"tab"`
}

type AuditExportQuery struct {
	AuditLogQuery
	Format string   `form:"format"`
	Fields []string `form:"fields"`
}
