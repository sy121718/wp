package productdto

import "go_wp/pkg/pagination"

type ProductListResp struct {
	Pagination pagination.Page `json:"-"`
	Items      []*ProductResp  `json:"items"`
	Total      int64           `json:"total"`
	Page       int             `json:"page"`
	Size       int             `json:"size"`
}

type EntityTemplateCatalogResp struct {
	Available bool
	Items     []EntityTemplateOptionResp
	DefaultID string
}

// ProductTagRefResp 是概览「标签维度」一行需要的标签事实（ID 供跳商品列表带 tagId 筛选）。
type ProductTagRefResp struct {
	ID   string
	Name string
}
