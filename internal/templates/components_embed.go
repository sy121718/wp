package templates

import (
	"embed"
	"fmt"
	"io/fs"
	"sync"

	"github.com/CloudyKit/jet/v6"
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
	return newComponentSet(sub)
}
