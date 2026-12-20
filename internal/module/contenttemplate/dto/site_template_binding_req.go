package contenttemplatedto

// BindSiteTemplateReq 绑定某站点在指定实体类型与角色下的默认内容模板。
type BindSiteTemplateReq struct {
	ProjectID    string `json:"projectId" binding:"required"`
	SiteID       string `json:"siteId" binding:"required"`
	EntityType   string `json:"entityType" binding:"required"`
	TemplateRole string `json:"templateRole" binding:"required"`
	TemplateID   string `json:"templateId" binding:"required"`
}

// ListSiteTemplatesReq 查询某站点默认内容模板绑定列表的入参。
type ListSiteTemplatesReq struct {
	ProjectID string `form:"projectId" binding:"required"`
	SiteID    string `form:"siteId" binding:"required"`
}
