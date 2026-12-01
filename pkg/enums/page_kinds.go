package enums

// 页面类型常量：同时被 page 与 blueprint 使用，沉淀到 pkg/enums 消除跨模块 model 依赖。
const (
	PageKindHome     = "home"
	PageKindPage     = "page"
	PageKindArticle  = "article"
	PageKindTag      = "tag"
	PageKindArchive  = "archive"
	PageKindSearch   = "search"
	PageKindNotFound = "notFound"
)

// PageKinds 返回所有合法的页面类型（按字典序）。
func PageKinds() []string {
	return []string{
		PageKindArchive,
		PageKindArticle,
		PageKindHome,
		PageKindNotFound,
		PageKindPage,
		PageKindSearch,
		PageKindTag,
	}
}

// IsValidPageKind 判断页面类型是否合法。
func IsValidPageKind(kind string) bool {
	for _, k := range PageKinds() {
		if k == kind {
			return true
		}
	}
	return false
}
