package productdto

type DetailTemplateModeReapplyReq struct {
	InstanceID string `json:"instanceId" form:"instanceId" binding:"required"`
	ProjectID  string `json:"projectId" form:"projectId"`

	TemplateID string `json:"templateId" form:"templateId"`
}

type DetailTemplateModeRollbackReq struct {
	InstanceID string `json:"instanceId" form:"instanceId" binding:"required"`
	ProjectID  string `json:"projectId" form:"projectId"`
	SnapshotID string `json:"snapshotId" form:"snapshotId" binding:"required"`
}

// DetailTemplateCreateReq 是命名模板新建表单：商品不是必填上下文，
// 独立新建页只要求工程与模板名（ProductID 保留给商品侧调用方显式带上）。
type DetailTemplateCreateReq struct {
	ProjectID string `json:"projectId" form:"projectId"`
	ProductID string `json:"productId" form:"productId"`
	Name      string `json:"name" form:"name" binding:"required"`

	CopyFrom string `json:"copyFrom" form:"copyFrom"`
}

type DetailTemplatePublishReq struct {
	ProjectID  string `json:"projectId" form:"projectId"`
	SiteID     string `json:"siteId" form:"siteId" binding:"required,uuid"`
	ProductID  string `json:"productId" form:"productId" binding:"required"`
	TemplateID string `json:"templateId" form:"templateId"`
	URLPath    string `json:"urlPath" form:"urlPath"`
}

type DetailTemplateApplyReq struct {
	ProjectID  string `json:"projectId" form:"projectId"`
	SiteID     string `json:"siteId" form:"siteId" binding:"required,uuid"`
	ProductID  string `json:"productId" form:"productId" binding:"required"`
	TemplateID string `json:"templateId" form:"templateId"`
}

type DetailTemplateUpdateURLReq struct {
	ProjectID string `json:"projectId" form:"projectId"`
	SiteID    string `json:"siteId" form:"siteId" binding:"required,uuid"`
	ProductID string `json:"productId" form:"productId" binding:"required"`
	NewPath   string `json:"newPath" form:"newPath" binding:"required"`

	WithRedirect bool `json:"withRedirect" form:"withRedirect"`
}
