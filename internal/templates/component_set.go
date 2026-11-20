package templates

import (
	"io/fs"
	"os"

	jetengine "github.com/CloudyKit/jet/v6"

	"go_wp/pkg/view/jet"
)

// NewComponentSet 构造组件模板 Set：磁盘源、公共控件与构建器的自带模板。
func NewComponentSet(dir string) (*jetengine.Set, error) {
	return newComponentSet(os.DirFS(dir))
}

// newComponentSet 是磁盘与嵌入组件源的共同装配入口。
func newComponentSet(fsys fs.FS) (*jetengine.Set, error) {
	loader, err := jet.NewComponentLoader(fsys)
	if err != nil {
		return nil, err
	}
	loader, err = withOwnedTemplates(loader)
	if err != nil {
		return nil, err
	}
	return jet.NewJetSetFromLoader(loader, false, []string{"", ".jet"}), nil
}
