package workbenchdto

import "go_wp/pkg/utils"

// ArticleSearchItem 是一行文章事实：id 是 uuid，顺序由选择器自己决定。
type ArticleSearchItem struct {
	ID        string         `json:"id"`
	Title     string         `json:"title"`
	Slug      string         `json:"slug"`
	UpdatedAt utils.JSONTime `json:"updatedAt"`
}
