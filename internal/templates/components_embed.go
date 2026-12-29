package templates

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"sync"

	"go_wp/pkg/builder/core"
	jet "go_wp/pkg/view/engine"
	jetpkg "go_wp/pkg/view/jet"
)

//go:embed all:components
var componentsFS embed.FS

var (
	embeddedComponentSetOnce sync.Once
	embeddedComponentSet     *jet.Set
	embeddedComponentSetErr  error
)

func NewEmbeddedComponentSet() (*jet.Set, error) {
	embeddedComponentSetOnce.Do(func() {
		embeddedComponentSet, embeddedComponentSetErr = buildEmbeddedComponentSet()
	})
	return embeddedComponentSet, embeddedComponentSetErr
}

func buildEmbeddedComponentSet() (*jet.Set, error) {
	sub, err := fs.Sub(componentsFS, "components")
	if err != nil {
		return nil, fmt.Errorf("组件模板 embed 子目录失败: %w", err)
	}
	set, err := newComponentSet(sub)
	if err != nil {
		return nil, err
	}
	return set.AddGlobal(core.EmbeddedComponentSetKey, true), nil
}

// NewComponentSet 构造组件模板 Set：磁盘源、公共控件与构建器的自带模板。
func NewComponentSet(dir string) (*jet.Set, error) {
	return newComponentSet(os.DirFS(dir))
}

// newComponentSet 是磁盘与嵌入组件源的共同装配入口。
func newComponentSet(fsys fs.FS) (*jet.Set, error) {
	loader, err := jetpkg.NewComponentLoader(fsys)
	if err != nil {
		return nil, err
	}
	loader, err = withOwnedTemplates(loader)
	if err != nil {
		return nil, err
	}
	return jetpkg.NewJetSetFromLoader(loader), nil
}
