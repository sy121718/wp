package contentdto

import contenttemplatedto "go_wp/internal/module/contenttemplate/dto"

// ArticleSettingsPageResp 是文章设置页的业务事实：工程上下文与文章类云模板的绑定状态。
type ArticleSettingsPageResp struct {
	Projects        []OptionResp
	SelectedProject string
	Binding         *ArticleTemplateBindingResp
	Settings        *ContentSettingsResp
}

// ContentSettingsResp 是文章设置页的读写对象（文章列表默认每页条数与评论开关）。
type ContentSettingsResp struct {
	// ArticlePageSize 是文章后台列表默认每页条数（1–100）。
	ArticlePageSize int
	// AllowComments 为真时允许文章评论；关闭后前台隐藏评论表单且接口拒绝提交。
	AllowComments bool
}

// ContentSettingsFormReq 是文章设置（内容默认值）表单。
type ContentSettingsFormReq struct {
	ProjectID       string `form:"projectId"`
	ArticlePageSize string `form:"articlePageSize"`
	AllowComments   string `form:"allowComments"`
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
	ProjectID  string `form:"projectId" binding:"required"`
	Role       string `form:"role" binding:"required,oneof=detail archive"`
	TemplateID string `form:"templateId" binding:"required"`
}
