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
