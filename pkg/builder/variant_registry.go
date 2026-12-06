package builder

import (
	"html"
	"strings"

	"go_wp/pkg/builder/core"
)

// variantAttrsOf 把联动标记渲染成 data-* 属性串（值已转义，可直接写进元素）。
func variantAttrsOf(bindings []core.VariantBinding) string {
	if len(bindings) == 0 {
		return ""
	}
	// 一个元素的可见文本只有一个，多字段同时绑定时以首个联动字段为准，
	// 其余字段仍按普通绑定渲染静态值。
	var vb core.VariantBinding
	for _, candidate := range bindings {
		if strings.TrimSpace(candidate.Field) != "" {
			vb = candidate
			break
		}
	}
	if vb.Field == "" {
		return ""
	}
	var b strings.Builder
	b.WriteString(" data-sky-variant-field=\"" + html.EscapeString(strings.TrimSpace(vb.Field)) + "\"")
	if vb.Before != "" {
		b.WriteString(" data-sky-variant-before=\"" + html.EscapeString(vb.Before) + "\"")
	}
	if vb.After != "" {
		b.WriteString(" data-sky-variant-after=\"" + html.EscapeString(vb.After) + "\"")
	}
	return b.String()
}
