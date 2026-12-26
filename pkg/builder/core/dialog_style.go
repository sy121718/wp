package core

import (
	_ "embed"
	"strings"
)

//go:embed dialog.css
var dialogBaseCSS string

// 两种原生对话框共用遮罩和关闭按钮，保留各自类名和节点作用域。
// 只在包初始化时传入组件固定的类名前缀。
func DialogBaseCSS(prefix string) string {
	return strings.ReplaceAll(dialogBaseCSS, ".sky-dialog", prefix)
}
