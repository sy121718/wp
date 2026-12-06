package productselector

import "go_wp/pkg/builder/core"

// 商品实体字段与前端联动字段的映射。
//
// 绑定 priceRange/comparePrice/sku/defaultImage 的任意通用组件（文本、标题、徽章、图片…）
// 会在渲染出的元素上带 data-sky-variant-*；访客端收到本组件派发的 sky:variant-change 后原地更新。
func init() {
	core.RegisterVariantFields(func(entityType, field string) string {
		if entityType != "product" {
			return ""
		}
		switch field {
		case "priceRange":
			return core.VariantFieldPrice
		case "comparePrice":
			return core.VariantFieldComparePrice
		case "sku":
			return core.VariantFieldSKU
		case "defaultImage":
			return core.VariantFieldImage
		}
		return ""
	})
}
