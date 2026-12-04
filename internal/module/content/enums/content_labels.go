package contentenums

func EntityTypeLabel(entityType string) (key, fallback string) {
	switch entityType {
	case "article":
		return "admCollArticle", "文章列表"
	case "product":
		return "admCollProduct", "商品列表"
	case "category":
		return "admCollCategory", "分类列表"
	default:
		return "", entityType
	}
}
