package productdto

import projectcontract "go_wp/internal/module/project/contract"

import contenttemplatedto "go_wp/internal/module/contenttemplate/dto"

// ProductSettings 是商品设置的业务对象（设置页读写共用一个形状）。
type ProductSettingsResp struct {
	WarnBelowCost       bool
	DefaultBundleLayout string

	// CatalogPageSize 是前台商品目录默认每页条数（1–60）。
	CatalogPageSize int

	// DefaultProductStatus 是新建商品的默认状态：draft / published。
	DefaultProductStatus string

	// AllowComments 为真时允许商品评论；关闭后前台隐藏评论表单且接口拒绝提交。
	AllowComments bool

	// CommentPurchaseRequired 为真时商品评论要求已购买该商品。
	CommentPurchaseRequired bool

	// CatalogMode 为真时前台隐藏加购与价格，整站降级为展示目录。
	CatalogMode bool

	// NewBadgeDays 是新品标天数（0 = 关闭）。
	NewBadgeDays int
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

	CatalogPageSize         string `form:"catalogPageSize"`
	DefaultProductStatus    string `form:"defaultProductStatus"`
	AllowComments           string `form:"allowComments"`
	CommentPurchaseRequired string `form:"commentPurchaseRequired"`
	CatalogMode             string `form:"catalogMode"`
	NewBadgeDays            string `form:"newBadgeDays"`
}

// ProductTemplateBindForm 是「前端模板绑定」切换表单。
type ProductTemplateBindFormReq struct {
	ProjectID  string `form:"projectId" binding:"required"`
	Role       string `form:"role" binding:"required,oneof=detail archive"`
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
