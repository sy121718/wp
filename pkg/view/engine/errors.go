package engine

import (
	"fmt"
	"path/filepath"
)

// TemplateError 是引擎抛出的结构化错误：调用方可以据此取到模板名、行号、
// 出错时的可见变量名（仅执行期错误），不依赖解析错误文本的字符串拼接。
//
// Error() 的输出保持与上游一致的形状，既有错误文本断言无需修改：
//   - 解析期：template: <name>:<line>: <msg>
//   - 执行期：Jet Runtime Error ("<path>":<line>): <msg>
type TemplateError struct {
	// Template 是模板路径（解析期是 ParseName，执行期是 Node 的 TemplatePath）。
	Template string
	// Line 是 1 起算的行号；Column 暂只在可用时填写，0 表示未知。
	Line int
	// Column 是 1 起算的列号，0 表示未知（上游 lexer 不保留列信息）。
	Column int
	// ScopeKeys 是执行期错误发生时作用域内可见的变量名（不含默认全局函数）。
	ScopeKeys []string
	// Err 是原始错误。
	Err error

	parse bool // true 表示解析期错误，只用于保持 Error() 文本形状
}

// Error 实现 error 接口，文本与上游保持一致。
func (e *TemplateError) Error() string {
	if e == nil {
		return "<nil>"
	}
	msg := ""
	if e.Err != nil {
		msg = e.Err.Error()
	}
	if e.parse {
		return fmt.Sprintf("template: %s:%d: %s", e.Template, e.Line, msg)
	}
	return fmt.Sprintf("Jet Runtime Error (%q:%d): %s", filepath.ToSlash(e.Template), e.Line, msg)
}

// Unwrap 让 errors.Is / errors.As 能取到原始错误。
func (e *TemplateError) Unwrap() error { return e.Err }

// newParseError 构造解析期错误。
func newParseError(template string, line int, err error) *TemplateError {
	return &TemplateError{Template: template, Line: line, Err: err, parse: true}
}

// newRuntimeError 构造执行期错误。
func newRuntimeError(template string, line int, err error) *TemplateError {
	return &TemplateError{Template: template, Line: line, Err: err}
}
