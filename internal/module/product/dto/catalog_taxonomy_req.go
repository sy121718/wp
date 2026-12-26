package productdto

type CatalogTaxonomyReq struct {
	ProjectIDParam string `form:"projectId"`
	ProjectID      string `form:"project"`
	Keyword        string `form:"keyword"`
	Variation      string `form:"variation"`
	EditID         string `form:"edit"`
	Page           int    `form:"page"`
	Size           int    `form:"size"`
}
