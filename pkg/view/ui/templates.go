package ui

import (
	"embed"
	"io/fs"
)

//go:embed all:templates
var templatesFS embed.FS

// SelectTemplate 是原生下拉控件在后台及组件模板集中的同一逻辑键。
const SelectTemplate = "ui/select.jet"

// TemplatesFS 返回公共 UI 模板源，逻辑键以 admin/、partials/ 或 ui/ 开头。
//
// 应用装配时把它与业务模板合并进同一复合 FS，逻辑键不变。
func TemplatesFS() fs.FS {
	sub, err := fs.Sub(templatesFS, "templates")
	if err != nil {
		panic("pkg/view/ui: 公共模板 embed 子目录失败: " + err.Error())
	}
	return sub
}
