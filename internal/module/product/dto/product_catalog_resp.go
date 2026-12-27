package productdto

import "go_wp/pkg/pagination"

type PublicCatalogReq struct {
	ProjectID string `form:"-"`
	SiteID    string `form:"-" json:"siteId"`
	Query     string `form:"q" binding:"max=64"`
	Lang      string `form:"lang" binding:"max=35"`
	Filter    string `form:"filter" binding:"max=4000"`
	Sort      string `form:"sort" binding:"omitempty,oneof=default newest oldest priceAsc priceDesc ratingDesc"`
	Page      int    `form:"page" binding:"min=0,max=100"`
	PageSize  int    `form:"pageSize" binding:"min=0,max=60"`
}

// PreviewCatalogReq 仅供已授权的工作台使用。访客目录的归属仍只从 Host 取得。
type PreviewCatalogReq struct {
	ScopeID string `form:"projectId" binding:"required,uuid"`
	PublicCatalogReq
}

type PublicCatalogItemResp struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Subtitle     string   `json:"subtitle"`
	URL          string   `json:"url"`
	Images       []string `json:"images"`
	ImageAlt     string   `json:"imageAlt"`
	Price        *int64   `json:"price"`
	ComparePrice *int64   `json:"comparePrice"`
	MaxPrice     *int64   `json:"maxPrice"`
	Tags         []string `json:"tags"`
	Slug         string   `json:"slug"`
	Unit         string   `json:"unit"`

	// IsNew 是新品标命中事实（按工程设置的新品标天数计算），前端据此渲染徽标。
	IsNew bool `json:"isNew"`
}

type PublicCatalogResp struct {
	Pagination pagination.Page         `json:"pagination"`
	Items      []PublicCatalogItemResp `json:"items"`
	Total      int64                   `json:"total"`
	Page       int                     `json:"page"`
	PageSize   int                     `json:"pageSize"`
}
