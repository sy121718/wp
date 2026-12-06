package pipeline

import (
	jet "go_wp/pkg/view/engine"

	_ "go_wp/internal/builder/extensions"
	"go_wp/internal/templates"
)

// ComponentSet 返回内嵌组件模板集；页面与自动发布共用同一套内置组件。
func ComponentSet() (*jet.Set, error) {
	return templates.NewEmbeddedComponentSet()
}
