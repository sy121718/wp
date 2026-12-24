package maildto

type SaveCampaignReq struct {
	ID         uint64         `form:"id" json:"id"`
	Name       string         `form:"name" json:"name"`
	AccountID  uint64         `form:"accountId" json:"accountId"`
	TemplateID uint64         `form:"templateId" json:"templateId"`
	SegmentID  uint64         `form:"segmentId" json:"segmentId"`
	Subject    string         `form:"subject" json:"subject"`
	Variables  map[string]any `form:"-" json:"variables"`
	OperatorID uint64         `form:"-" json:"-"`
}

type StartCampaignReq struct {
	CampaignID uint64 `form:"campaignId" json:"campaignId"`
	OperatorID uint64 `form:"-" json:"-"`
}

// MailCampaignAssignFormReq 是邮件活动分配表单：管理员与角色都可多选。
type MailCampaignAssignFormReq struct {
	RecordID  string   `form:"recordId"`
	AdminIDs  []uint64 `form:"adminIds"`
	RoleCodes []string `form:"roleCodes"`
}

type CampaignListReq struct {
	Status   string
	Statuses []string
	// Keyword 是列表筛选关键词（名称 / 主题模糊匹配）。
	Keyword  string
	Page     int
	PageSize int
	// IDs 是页面可见范围过滤，只由服务端填充。
	IDs []uint64
}

// MailCampaignAssignQueryReq 是邮件活动分配抽屉的查询参数。
type MailCampaignAssignQueryReq struct {
	RecordID uint64 `form:"recordId" binding:"required"`
}
