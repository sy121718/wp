package pagedto

type RedirectListReq struct {
	ProjectID string `form:"project" json:"projectId"`
	SiteID    string `form:"siteId" json:"siteId"`
	Keyword   string `form:"keyword" json:"keyword"`
	Status    string `form:"status" json:"status"`
	Enabled   string `form:"enabled" json:"enabled"`
}

type RedirectFormQueryReq struct {
	ProjectID string `form:"project"`
	SiteID    string `form:"siteId"`
	Path      string `form:"path"`
}

type RedirectCreateReq struct {
	ProjectID string `form:"project" json:"projectId" binding:"required"`

	SiteID string `form:"siteId" json:"siteId" binding:"omitempty,uuid"`

	SourcePath string `form:"sourcePath" json:"sourcePath" binding:"required"`

	TargetPath string `form:"targetPath" json:"targetPath" binding:"required"`

	StatusCode int `form:"statusCode" json:"statusCode"`

	Enabled string `form:"enabled" json:"enabled"`
}

type RedirectUpdateReq struct {
	ProjectID     string `form:"project" json:"projectId" binding:"required"`
	SiteID        string `form:"siteId" json:"siteId" binding:"omitempty,uuid"`
	OldSourcePath string `form:"oldSourcePath" json:"oldSourcePath" binding:"required"`
	SourcePath    string `form:"sourcePath" json:"sourcePath" binding:"required"`
	TargetPath    string `form:"targetPath" json:"targetPath" binding:"required"`
	StatusCode    int    `form:"statusCode" json:"statusCode"`
	Enabled       string `form:"enabled" json:"enabled"`
}

type RedirectToggleReq struct {
	ProjectID string `form:"project" json:"projectId" binding:"required"`
	SiteID    string `form:"siteId" json:"siteId" binding:"omitempty,uuid"`
	Path      string `form:"path" json:"path" binding:"required"`
	Enabled   string `form:"enabled" json:"enabled"`
}

type RedirectDeleteReq struct {
	ProjectID string `form:"project" json:"projectId" binding:"required"`
	SiteID    string `form:"siteId" json:"siteId" binding:"omitempty,uuid"`
	Path      string `form:"path" json:"path" binding:"required"`
}

type RedirectMergeReq struct {
	ProjectID string `form:"project" json:"projectId" binding:"required"`
	SiteID    string `form:"siteId" json:"siteId" binding:"omitempty,uuid"`
	Path      string `form:"path" json:"path" binding:"required"`
}
