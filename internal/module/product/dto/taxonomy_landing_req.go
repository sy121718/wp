package productdto

import "strings"

// TaxonomyLandingQueryReq 定位某分类/品牌/标签的落地页预览或配置请求。
type TaxonomyLandingQueryReq struct {
	ProjectID string `form:"project"`
	SiteID    string `form:"siteId"`
	Kind      string `form:"kind" binding:"required"`
	ID        string `form:"id" binding:"required"`
}

func (r *TaxonomyLandingQueryReq) Normalize() {
	if r == nil {
		return
	}
	r.ProjectID = strings.TrimSpace(r.ProjectID)
	r.SiteID = strings.TrimSpace(r.SiteID)
	r.Kind = strings.TrimSpace(r.Kind)
	r.ID = strings.TrimSpace(r.ID)
}

// TaxonomyLandingActionReq 切换模板、发布静态页或进入可视化画布的表单请求。
type TaxonomyLandingActionReq struct {
	ProjectID  string `form:"projectId"`
	SiteID     string `form:"siteId"`
	Kind       string `form:"kind" binding:"required"`
	ID         string `form:"id" binding:"required"`
	TemplateID string `form:"templateId"`
}

func (r *TaxonomyLandingActionReq) Normalize() {
	if r == nil {
		return
	}
	r.ProjectID = strings.TrimSpace(r.ProjectID)
	r.SiteID = strings.TrimSpace(r.SiteID)
	r.Kind = strings.TrimSpace(r.Kind)
	r.ID = strings.TrimSpace(r.ID)
	r.TemplateID = strings.TrimSpace(r.TemplateID)
}
