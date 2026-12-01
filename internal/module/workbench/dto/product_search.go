package workbenchdto

// ProductSearchReq 是检查器与预览切换器搜索商品的入参。
type ProductSearchReq struct {
	ProjectID string   `json:"projectId"`
	Q         string   `json:"q"`
	Limit     int      `json:"limit"`
	IDs       []string `json:"ids"`
}

// ProductSearchItem 是一行商品搜索事实。
type ProductSearchItem struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Slug         string `json:"slug"`
	DefaultImage string `json:"defaultImage"`
}
