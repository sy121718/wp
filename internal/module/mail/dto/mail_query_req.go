package maildto

import (
	"strconv"
	"strings"

	mailenums "go_wp/internal/module/mail/enums"
)

// PageQuery 是后台邮件页通用分页查询：键名与页面链接一致。
type PageQuery struct {
	Page string `form:"page"`
	// Keyword / Status / Statuses 是列表页的可选筛选（活动页用；其它页忽略未用字段）。
	Keyword  string   `form:"keyword"`
	Status   string   `form:"-"`
	Statuses []string `form:"status"`
}

// AutomationRunQuery 是排障列表的查询：分页 + 活动 + 状态。
type AutomationRunQuery struct {
	Page         string   `form:"page"`
	AutomationID string   `form:"automationId"`
	ID           uint64   `form:"-"`
	RunStatuses  []string `form:"runStatus"`
}

// 空筛选表示全部流程，显式传入零值或非法编号应拒绝。
func (q *AutomationRunQuery) Validate() error {
	q.AutomationID = strings.TrimSpace(q.AutomationID)
	if q.AutomationID == "" {
		return nil
	}
	id, err := strconv.ParseUint(q.AutomationID, 10, 64)
	if err != nil || id == 0 {
		return mailenums.Err(mailenums.ErrInvalidParam)
	}
	q.ID = id
	return nil
}

type AutomationCanvasQuery struct {
	ID *uint64 `form:"id" binding:"omitempty,gt=0"`
}

// CampaignReportQuery 是活动报表查询。
type CampaignReportQuery struct {
	RequiredIDQuery
	Page string `form:"page"`
}

// ContactListQuery 是联系人列表的筛选。
type ContactListQuery struct {
	Page     string   `form:"page"`
	Keyword  string   `form:"keyword"`
	Status   string   `form:"-"`
	Statuses []string `form:"status"`
	Tags     string   `form:"tags"`
}

// MailTemplateQuery 是模板列表与模板文案查询。
type MailTemplateQuery struct {
	Page        string `form:"page"`
	TemplateKey string `form:"templateKey"`
	Locale      string `form:"locale"`

	// Keyword 是列表筛选关键词（标识 / 名称 / 主题模糊匹配）。
	Keyword string `form:"keyword"`
}

// MailAccountQuery 是账户列表的分页。
type MailAccountQuery struct {
	AccountPage string `form:"account_page"`
}

// MailAccountListQuery 是账户 API 列表的用途筛选。
type MailAccountListQuery struct {
	Purpose string `form:"purpose"`
}

// MailTemplateListQuery 是模板 API 列表的键筛选。
type MailTemplateListQuery struct {
	TemplateKey string `form:"templateKey"`
}

// MailContactListQuery 是联系人 API 列表的筛选与分页。
type MailContactListQuery struct {
	Keyword  string `form:"keyword"`
	Status   string `form:"status"`
	Tags     string `form:"tags"`
	Page     string `form:"page"`
	PageSize string `form:"pageSize"`
}

// MailCampaignListQuery 是群发活动 API 列表的筛选与分页。
type MailCampaignListQuery struct {
	Status   string `form:"status"`
	Page     string `form:"page"`
	PageSize string `form:"pageSize"`
}

// MailAutomationListQuery 是自动化流程 API 列表的筛选与分页。
type MailAutomationListQuery struct {
	Status   string `form:"status"`
	Page     string `form:"page"`
	PageSize string `form:"pageSize"`
}

// MailAutomationRunListQuery 是自动化运行记录 API 列表的筛选与分页。
type MailAutomationRunListQuery struct {
	AutomationID string `form:"automationId"`
	Status       string `form:"status"`
	Page         string `form:"page"`
	PageSize     string `form:"pageSize"`
}

// 邮件 API 的只读查询串入口：删除 / 默认 / 定时这几条写端点只从 URL query
// 取标识与上限，body 不参与。声明成 DTO 后写端点契约能给出确定协议与字段表，
// 不再逐字段手工读查询串。
type MailIDQuery struct {
	ID string `form:"id"`
}

type MailTemplateKeyQuery struct {
	TemplateKey string `form:"templateKey"`
	Locale      string `form:"locale"`
}

type MailTickQuery struct {
	Limit int `form:"limit"`
}

const (
	AccountPurposeMarketing     = "marketing"
	AccountPurposeTransactional = "transactional"
	ContactStatusPending        = "pending"
	ContactStatusSubscribed     = "subscribed"
	ContactStatusUnsubscribed   = "unsubscribed"
	ContactStatusBounced        = "bounced"
	ContactSourceImport         = "import"
)

// RequiredIDQuery 用于必须指定单条记录的查询。
type RequiredIDQuery struct {
	ID uint64 `form:"id" binding:"required"`
}
