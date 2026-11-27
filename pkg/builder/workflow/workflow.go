// Package workflow 装载节点级条件工作流的浏览器运行时。
//
// 它不是组件：没有 Palette、没有 CSS，只有一段按需注入的增强脚本。
// 注册特征 data-wb-wf 只出现在「真的有工作流规则」的页面上，所以普通页面
// 一个字节都不会多拿。
package workflow

import (
	_ "embed"

	"go_wp/pkg/builder/core"
)

//go:embed assets/enhance.js
var enhanceJS string

func init() {
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:    []string{"initWorkflows"},
		Feats:  []string{"data-wb-wf"},
		Source: enhanceJS,
	})
}
