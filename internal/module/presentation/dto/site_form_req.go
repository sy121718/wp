package presentationdto

// SiteFormSubmitReq 站点表单提交（core.form 的访客收件入口）。
//
// Contract 是浏览器回传的版本索引，服务端只在当前激活的产物里匹配它。
type SiteFormSubmitReq struct {
	ProjectID    string
	SourceSiteID string
	SourceDomain string
	PagePath     string
	Contract     string
	IPHash       string
	Fields       map[string]string
}

// SiteFormSubmitForm 是浏览器表单的显式入口形态（binding.Form 绑定）：
// project、page_path、_form 仅定位当前发布声明，不作为归属或权限事实。
type SiteFormSubmitForm struct {
	Project  string `form:"project"`
	Page     string `form:"page_path"`
	Contract string `form:"_form"`
	Honeypot string `form:"_hp" binding:"max=200"`
}

// SiteFormInboxQuery 选择工程、页面、产物语言、表单与处理状态。
type SiteFormInboxQuery struct {
	Project  string `form:"project" binding:"omitempty,uuid"`
	SiteID   string `form:"siteId" binding:"omitempty,uuid"`
	PageID   string `form:"pageId" binding:"omitempty,uuid"`
	Locale   string `form:"locale" binding:"max=35"`
	Instance string `form:"instance" binding:"max=500"`
	Keyword  string `form:"keyword" binding:"max=120"`
	Status   string `form:"status" binding:"max=20"`
	Page     int    `form:"page"`
	Limit    int    `form:"limit"`
}

// SiteFormInboxStatusFormReq 是标记站点表单收件状态、隔离或恢复的提交参数。
type SiteFormInboxStatusFormReq struct {
	ID        int64  `form:"id" binding:"required,min=1"`
	ProjectID string `form:"projectId" binding:"required,uuid"`
	Status    string `form:"status" binding:"required,max=20"`
}

// SiteFormInboxBulkStatusFormReq 是站点表单收件批量改状态提交参数。
type SiteFormInboxBulkStatusFormReq struct {
	ProjectID string   `form:"projectId" binding:"required,uuid"`
	IDs       []string `form:"ids"`
	Status    string   `form:"status" binding:"required,max=20"`
}

// SiteFormInboxBulkDeleteFormReq 是站点表单收件批量删除提交参数。
type SiteFormInboxBulkDeleteFormReq struct {
	ProjectID string   `form:"projectId" binding:"required,uuid"`
	IDs       []string `form:"ids"`
}

// FormNotificationRetryReq 的站点、轮次和操作均在服务端重新核验。
type FormNotificationRetryReq struct {
	ID         string `form:"id" binding:"required,uuid"`
	ProjectID  string `form:"projectId" binding:"required,uuid"`
	SiteID     string `form:"siteId" binding:"required,uuid"`
	Round      int    `form:"round" binding:"required,min=1"`
	Decision   string `form:"decision" binding:"required,oneof=retry accepted"`
	Confirmed  bool   `form:"confirmed"`
	ReviewNote string `form:"reviewNote" binding:"max=500"`
	OperatorID string `form:"-" json:"-"`
}
