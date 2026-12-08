package presentationdto

// SiteFormSubmitReq 站点表单提交（core.form 的访客收件入口）。
//
// Contract 是浏览器回传的版本索引，服务端只在当前激活的产物里匹配它。
type SiteFormSubmitReq struct {
	ProjectID string
	PagePath  string
	Contract  string
	IPHash    string
	Fields    map[string]string
}

// SiteFormSubmitForm 是浏览器表单的显式入口形态（binding.ParseForm 绑定）：
// project、page_path、_form 仅定位当前发布声明，不作为归属或权限事实。
type SiteFormSubmitForm struct {
	Project  string `form:"project"`
	Page     string `form:"page_path"`
	Contract string `form:"_form"`
}

// SiteFormInboxQuery 只选择页面、产物语言和表单；工程身份不接受客户端绑定。
type SiteFormInboxQuery struct {
	PageID   string `form:"pageId" binding:"omitempty,uuid"`
	Locale   string `form:"locale" binding:"max=35"`
	Instance string `form:"instance" binding:"max=500"`
	Page     int    `form:"page"`
	Limit    int    `form:"limit"`
}
