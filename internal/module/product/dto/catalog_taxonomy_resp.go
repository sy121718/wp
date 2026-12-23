package productdto

import "go_wp/pkg/pagination"

type TaxonomyListResp[T any] struct {
	Pagination pagination.Page `json:"-"`
	Items      []T             `json:"items"`
	Total      int64           `json:"total"`
	Page       int             `json:"page"`
	Size       int             `json:"size"`
}

type CategorySearchResp struct {
	Pagination pagination.Page `json:"-"`
	Items      []*CategoryResp `json:"items"`
	Total      int64           `json:"total"`
	MatchTotal int64           `json:"matchTotal"`
	Page       int             `json:"page"`
	Size       int             `json:"size"`
}
