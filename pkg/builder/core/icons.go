package core

import (
	"fmt"
	"strings"

	"go_wp/pkg/view/ui/icons"
)

type IconMeta = icons.IconMeta

func IconSVG(name string) (string, bool) { return icons.IconSVG(name) }

func IconSVGClass(name, class string) (string, bool) { return icons.IconSVGClass(name, class) }

func IconInner(name string) (string, bool) { return icons.IconInner(name) }

func IconNames() []string { return icons.IconNames() }

// RequireIconNames 校验交替给出的「字段名, 图标名」对（field1, name1, field2, name2, …）：
// 空图标名表示作者没换图标，跳过；非空但不在内置图标库里就报错，错误里带字段名，
// 让作者知道是哪一处填错，而不是只看到「图标不存在」。
// 组件侧只做校验，渲染时仍用 IconSVGClass 的 ok 做兜底（校验漏网也不输出坏 svg）。
func RequireIconNames(nodeID string, pairs ...string) error {
	for i := 0; i+1 < len(pairs); i += 2 {
		field, name := pairs[i], strings.TrimSpace(pairs[i+1])
		if name == "" {
			continue
		}
		if _, ok := icons.IconSVGClass(name, ""); !ok {
			return fmt.Errorf("节点 %s: 字段 %s 的图标 %q 不在内置图标库", nodeID, field, name)
		}
	}
	return nil
}

func IconCategories() []string { return icons.IconCategories() }

func IconCategory(name string) (string, bool) { return icons.IconCategory(name) }

func IconLabel(name string) string { return icons.IconLabel(name) }

func IconStyle(name string) (string, bool) { return icons.IconStyle(name) }

func FilterIcons(category, style, keyword string) []string {
	return icons.FilterIcons(category, style, keyword)
}
