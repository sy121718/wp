package templates

import (
	"go_wp/pkg/builder/core"
	"go_wp/pkg/view/jet"
)

// withOwnedTemplates 把构建器自带模板按 <name>.jet 登记到渲染器，同名即拒绝装配。
func withOwnedTemplates(loader *jet.FSLoader) (*jet.FSLoader, error) {
	for _, name := range core.OwnedTemplateNames() {
		src, _ := core.OwnedTemplate(name)
		if err := loader.AddInline(name+".jet", []byte(src)); err != nil {
			return nil, err
		}
	}
	return loader, nil
}
