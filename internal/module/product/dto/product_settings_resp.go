package productdto

import projectcontract "go_wp/internal/module/project/contract"

import contenttemplatedto "go_wp/internal/module/contenttemplate/dto"

// ProductSettings 是商品设置的业务对象（设置页读写共用一个形状）。
type ProductSettingsResp struct {
	WarnBelowCost       bool
	DefaultBundleLayout string
}

// ProductSettingsQuery 是商品设置页的查询参数。
type ProductSettingsQueryReq struct {
	Project string `form:"project"`
}

// ProductSettingsForm 是商品设置页表单。
type ProductSettingsFormReq struct {
	ProjectID           string `form:"projectId"`
	WarnBelowCost       string `form:"warnBelowCost"`
	DefaultBundleLayout string `form:"defaultBundleLayout"`
}

// ProductTemplateBindForm 是「前端模板绑定」切换表单。
type ProductTemplateBindFormReq struct {
	ProjectID  string `form:"projectId"`
	Role       string `form:"role"`
	TemplateID string `form:"templateId" binding:"required"`
}

// FrontTemplateBindingResp 是「前端模板绑定」卡片的渲染数据。
type FrontTemplateBindingResp struct {
	DetailOptions  []*contenttemplatedto.TemplateResp
	ArchiveOptions []*contenttemplatedto.TemplateResp
	DetailDefault  *contenttemplatedto.TemplateResp
	ArchiveDefault *contenttemplatedto.TemplateResp
}

// ProductSettingsPageResp 是商品设置页的渲染数据（强类型视图）。
type ProductSettingsPageResp struct {
	Projects        []projectcontract.ProjectResp
	SelectedProject string
	Settings        *ProductSettingsResp
	Binding         *FrontTemplateBindingResp
}
