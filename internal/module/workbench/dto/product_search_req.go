package workbenchdto

// ProductSearchReq 是检查器与预览切换器搜索商品的入参。
type ProductSearchReq struct {
	ProjectID string   `json:"projectId" binding:"required,uuid"`
	Q         string   `json:"q"`
	Limit     int      `json:"limit"`
	IDs       []string `json:"ids" binding:"max=50,dive,uuid"`
}
