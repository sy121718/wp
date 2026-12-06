package core

// 商品规格联动字段：绑定这些字段的通用组件在买家切换规格时原地更新。
const (
	VariantFieldPrice        = "price"
	VariantFieldComparePrice = "comparePrice"
	VariantFieldSKU          = "sku"
	VariantFieldImage        = "image"
)

// VariantBinding 描述一个节点属性与商品规格的联动关系。
//
// Field 是联动字段（price/comparePrice/sku/image），Before/After 是绑定面板里
// 用户写的前后缀装饰。组件模板把三者渲染成 data-sky-variant-* 属性，
// 访客端增强脚本收到 sky:variant-change 后按字段原地替换。
type VariantBinding struct {
	Field  string
	Before string
	After  string
}

// VariantFieldResolver 把业务实体的字段名映射到联动字段；返回空串表示不参与联动。
// 映射表由应用层在装载期注册，引擎本身不认识具体业务实体。
type VariantFieldResolver func(entityType, field string) string

var variantFieldResolvers []VariantFieldResolver

// RegisterVariantFields 登记一个实体字段映射源；可重复调用（扩展按初始化顺序追加）。
func RegisterVariantFields(r VariantFieldResolver) {
	if r == nil {
		return
	}
	variantFieldResolvers = append(variantFieldResolvers, r)
}

// VariantFieldOf 命中第一个非空映射即返回；未登记任何映射时恒为空。
func VariantFieldOf(entityType, field string) string {
	for _, r := range variantFieldResolvers {
		if v := r(entityType, field); v != "" {
			return v
		}
	}
	return ""
}
