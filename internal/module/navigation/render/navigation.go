// Package navigationrender 承接导航片段模板渲染：service 只交展示事实，模板输出归口在这里。
package navigationrender

import (
	navigationdto "go_wp/internal/module/navigation/dto"
	"go_wp/internal/templates"
)

// Navigation 渲染主导航片段。
func Navigation(view navigationdto.NavigationFragmentView) (string, error) {
	return templates.RenderFragment("navigation", view)
}
