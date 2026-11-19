package presentationdto

// SiteFormSubmitReq 站点表单提交（core.form 的访客收件入口）。
//
// 字段来源是浏览器表单的标准 form 编码；Fields 是「字段名 → 值」的原始形态，
// 服务端按发布文档里的表单节点声明做键白名单与约束校验，不信任客户端多余键。
type SiteFormSubmitReq struct {
	ProjectID string
	PagePath  string
	Locale    string
	IPHash    string
	Fields    map[string]string
}

// SiteFormSubmitForm 是浏览器表单的显式入口形态（binding.ParseForm 绑定）：
// project 与 page_path 是模板注入的隐藏字段（page_path 由构建器渲染期写入表单）。
type SiteFormSubmitForm struct {
	Project string `form:"project"`
	Page    string `form:"page_path"`
}
