// Package sync 装载多组件索引联动组的浏览器协调运行时。
//
// 它不是组件：没有 Palette、没有 CSS，只有一段按需注入的增强脚本。
// 仅当页面产物中实际出现 data-sync-group 时才随增强脚本注入。
package sync

import (
	_ "embed"

	"go_wp/pkg/builder/core"
)

//go:embed assets/enhance.js
var enhanceJS string

func init() {
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:    []string{"initSyncGroups"},
		Feats:  []string{"data-sync-group"},
		Source: enhanceJS,
	})
}
