package contentdto

import contenttemplatedto "go_wp/internal/module/contenttemplate/dto"

// ArticleSettingsPageResp 是文章设置页的业务事实：工程上下文与文章类云模板的绑定状态。
type ArticleSettingsPageResp struct {
	Projects        []OptionResp
	SelectedProject string
	Binding         *ArticleTemplateBindingResp
}

// ArticleTemplateBindingResp 按模板角色拆分文章类云模板，并标出各角色当前默认项。
type ArticleTemplateBindingResp struct {
	DetailOptions  []*contenttemplatedto.TemplateResp
	DetailDefault  *contenttemplatedto.TemplateResp
	ArchiveOptions []*contenttemplatedto.TemplateResp
	ArchiveDefault *contenttemplatedto.TemplateResp
}

// ArticleSettingsQuery 是文章设置页的查询串（当前只需工程）。
type ArticleSettingsQuery struct {
	ProjectID string `form:"projectId"`
}

// ArticleTemplateBindFormReq 是把某个文章类云模板设为角色默认值的表单。
type ArticleTemplateBindFormReq struct {
	ProjectID  string `form:"projectId"`
	Role       string `form:"role"`
	TemplateID string `form:"templateId" binding:"required"`
}
