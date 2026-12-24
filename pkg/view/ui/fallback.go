package ui

import (
	_ "embed"
	"html/template"
	"io"
)

// 仅在错误页自身不可用时使用。独立于 Jet、全局函数、布局和应用模板源。
//
//go:embed fallback.tmpl
var fallbackSource string

var fallback = template.Must(template.New("fallback").Parse(fallbackSource))

// WriteFallback 将已经解析的公开消息按 HTML 上下文转义。
func WriteFallback(w io.Writer, data map[string]any) error {
	return fallback.Execute(w, data)
}
