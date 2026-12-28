package projectdto

type FeatureQueryReq struct {
	ProjectID string `form:"projectId" binding:"omitempty,uuid"`
	SiteID    string `form:"siteId" binding:"omitempty,uuid"`
}

type FeatureSaveReq struct {
	ProjectID   string   `form:"projectId" binding:"required,uuid"`
	SiteID      string   `form:"siteId" binding:"omitempty,uuid"`
	Revision    int64    `form:"revision" binding:"required,min=1"`
	ProjectBits []uint64 `form:"projectBits" binding:"max=24,dive,min=1"`
	SiteBits    []uint64 `form:"siteBits" binding:"max=24,dive,min=1"`
}
