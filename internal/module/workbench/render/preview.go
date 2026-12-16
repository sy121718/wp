// Package workbenchrender 承接工作台的模板片段输出：service 只做业务，模板与编译输出归口在这里。
package workbenchrender

import (
	"context"

	"go_wp/internal/templates"
	"go_wp/pkg/builder"
)

// CompileNodePreview 编译单个目标节点片段（HTML + 该节点增量样式），供画布局部替换。
func CompileNodePreview(_ context.Context, nodeJSON []byte, projectID, currentPath, lang string) (html, css string, err error) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		return "", "", err
	}
	return builder.CompileNodeFragment(nodeJSON,
		builder.WithComponentSet(set), builder.WithProjectID(projectID),
		builder.WithCurrentPath(currentPath), builder.WithLanguage(lang))
}
