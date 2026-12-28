package membershipdto

type ContentQuery struct {
	ProjectID string `form:"projectId" binding:"omitempty,uuid"`
	SiteID    string `form:"siteId" binding:"omitempty,uuid"`
	Edit      string `form:"edit" binding:"omitempty,uuid"`
	Page      int    `form:"page" binding:"min=0"`
}

type ContentSaveReq struct {
	ProjectID string `form:"projectId" binding:"required,uuid"`
	SiteID    string `form:"siteId" binding:"required,uuid"`
	ID        string `form:"id" binding:"required,uuid"`
	Revision  int64  `form:"revision" binding:"min=0"`
	Title     string `form:"title" binding:"required,max=150"`
	Body      string `form:"body" binding:"required,max=30000"`
	Audience  string `form:"audience" binding:"required,max=60"`
	DelayDays int    `form:"delayDays" binding:"min=0,max=36500"`
	ValidDays int    `form:"validDays" binding:"min=0,max=36500"`
	Enabled   bool   `form:"enabled"`
}

type LibraryQuery struct {
	Page int    `form:"page" binding:"min=0"`
	Read string `form:"read" binding:"omitempty,uuid"`
}
