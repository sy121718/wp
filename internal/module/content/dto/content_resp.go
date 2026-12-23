package contentdto

import "go_wp/pkg/pagination"

type ContentResp struct {
	ID         string         `json:"id"`
	EntityType string         `json:"entityType"`
	Slug       string         `json:"slug"`
	Revision   int64          `json:"revision"`
	Data       map[string]any `json:"data"`
	UpdatedAt  string         `json:"updatedAt"`
}

// ListPageResp 是分页内容查询结果（Page 已按 Total 与 Limit 夹页收敛）。
type ListPageResp struct {
	Pagination pagination.Page `json:"-"`
	Items      []*ContentResp
	Total      int64
	Page       int
	Limit      int
}
