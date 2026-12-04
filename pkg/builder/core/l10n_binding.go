package core

import "strings"

// BoundPaths 返回节点上声明了动态绑定的属性路径集合。
// 这些属性的值归被绑定实体所有，不生成组件自身的本地化槽位。
func (n *Node) BoundPaths() map[string]bool {
	if n == nil || len(n.Bindings) == 0 {
		return nil
	}
	out := make(map[string]bool, len(n.Bindings))
	for key := range n.Bindings {
		out[key] = true
	}
	return out
}

// BindL10n 用被绑定实体的已审译文替换绑定字段的解析结果。
// 绑定属性的值归实体槽位所有：组件本身不生成该属性的槽位，避免同一文案两处维护。
// 只要存在已审值就输出它：实体源文改动只进入 stale 待复核，不回退解析结果。
func (ctx *RenderContext) BindL10n(entityType, entityID, field, source string) string {
	if ctx == nil || ctx.L10n == nil || strings.TrimSpace(entityType) == "" || strings.TrimSpace(entityID) == "" {
		return source
	}
	field = strings.TrimSpace(field)
	if field == "" {
		return source
	}
	ctx.RecordL10nEntity(entityType, entityID)
	for _, path := range l10nBindingPaths(field) {
		row, ok := ctx.L10n.Row(entityType, entityID, path, ctx.Lang)
		if !ok || strings.TrimSpace(row.Text) == "" {
			continue
		}
		// 已审译文优先；源文改动只标记 stale，不回退。
		return row.Text
	}
	return source
}

// l10nBindingPaths 把绑定字段名映射到实体槽位路径。
// 绑定字段可能带实体类型前缀（product.name），槽位路径取末段。
func l10nBindingPaths(field string) []string {
	if i := strings.LastIndex(field, "."); i >= 0 && i < len(field)-1 {
		field = field[i+1:]
	}
	switch field {
	case "seoTitle":
		return []string{"seo/title", "seoTitle"}
	case "seoDescription":
		return []string{"seo/description", "seoDescription"}
	}
	return []string{field}
}
