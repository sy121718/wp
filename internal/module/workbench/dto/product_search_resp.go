package workbenchdto

// ProductSearchItem 是一行商品搜索事实。
type ProductSearchItem struct {
	ID           string `json:"id"`
	SKU          string `json:"sku"`
	Name         string `json:"name"`
	Slug         string `json:"slug"`
	DefaultImage string `json:"defaultImage"`
}
