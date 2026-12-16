package aidto

import (
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
)

// ToolCallQuery 是工具调用审计的筛选条件。
//
// 没有 UserID 字段：身份只来自认证上下文，请求不能指定「看谁的流水」。
type ToolCallQuery struct {
	Tool     string
	Status   string
	Statuses []string
	Session  int64
	From     string
	To       string
}

// HasFilter 判断工具调用审计当前是否启用了任意筛选条件。
func (q ToolCallQuery) HasFilter() bool {
	return q.From != "" || q.To != "" || q.Tool != "" || len(q.Statuses) > 0 || q.Status != "" || q.Session > 0
}

// ToolCallListReq 是列表接口与审计页共用的查询串绑定结构。
type ToolCallListReq struct {
	Page     int      `form:"page"`
	Size     int      `form:"size"`
	Tool     string   `form:"tool"`
	Status   string   `form:"-"`
	Statuses []string `form:"status"`
	Session  int64    `form:"session"`
	From     string   `form:"from"`
	To       string   `form:"to"`
}

// ToolCallRow 是一行工具调用流水的事实。
//
// ArgumentsSummary / ResultSummary 是**摘要**（长文本写入时已被截断），不是原文。
// Truncated 表示交给模型的执行结果是否被剪枝，与摘要是否截断无关。
// ResultLen 是写入方对结果计的长度：站内与外部 MCP 两条记录路径都按
// len([]rune(text)) 统计，即 Unicode 码点数（不是字节数）；失败行记的是
// 失败事实摘要的码点数，不是原始结果。
// CreateTime 走 utils.JSONTime：JSON 出口给 unix 毫秒时刻，显示格式归模板。
// ErrorKey 故意不进 DTO：它是内部结构化错误事实，页面与 JSON 都不输出原文。
type ToolCallRow struct {
	ID        int64  `json:"id"`
	SessionID int64  `json:"sessionId"`
	ToolName  string `json:"toolName"`
	Status    string `json:"status"`
	LatencyMs int64  `json:"latencyMs"`
	ResultLen int64  `json:"resultLen"`
	Truncated bool   `json:"truncated"`

	ArgumentsSummary string `json:"argumentsSummary"`
	ResultSummary    string `json:"resultSummary"`

	CreateTime utils.JSONTime `json:"createTime"`
}

// ToolCallListResp 是列表接口的响应形状：items + 同口径 total + 回显分页。
//
// 页面视图不用它：页面的 CSRF/权限/分页是模板契约，归 http 层，不混进 JSON 响应对象。
type ToolCallListResp struct {
	Items []ToolCallRow `json:"items"`
	Total int64         `json:"total"`
	Page  int           `json:"page"`
	Size  int           `json:"size"`
}

// ToolCallAuditView 是审计页的装配形状：请求事实 + 一页业务事实 + 分页事实。
type ToolCallAuditView struct {
	CSRFToken string `view:"csrf_token"`
	PermSet   any    `view:"PermSet"`
	Buttons   any    `view:"Buttons"`

	// MineOnly 为真时页面标题与导语按「我的」口径取词。
	MineOnly bool
	// BasePath 是本页的规范路径：筛选表单、重置与分页链接都回到它。
	BasePath string

	Filter    ToolCallQuery
	HasFilter bool
	Rows      []ToolCallRow
	Total  int64
	// TotalText 是 total 的展示文本：Jet 没有整型→字符串的全局函数。
	TotalText string
	Page      int
	PageSize  int

	Pagination pagination.Page
}
