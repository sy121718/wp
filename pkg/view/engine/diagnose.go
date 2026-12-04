package engine

import (
	"errors"
	"fmt"
	"io"
	"strings"
)

// diagnosticContextLines 是错误行上下各取的行数。
const diagnosticContextLines = 5

// Diagnostic 是给开发期错误页用的结构化诊断信息。
//
// 引擎只负责「事实」：模板名、行号、可见变量、出错行前后源码。
// 高亮样式、HTML 结构与是否展示给用户，全部归前端层（pkg/view/jet 的错误出口），
// 引擎不拼 HTML。
type Diagnostic struct {
	Template  string
	Line      int
	Column    int
	ScopeKeys []string
	// Snippet 只有开发模式才填充（Release 不读源码、不泄漏路径内容）。
	Snippet string
}

// Diagnose 从错误里取出结构化诊断；错误不是 *TemplateError 时返回 false。
//
// 只有开发模式（DevelopmentMode(true) / InDevelopmentMode）会填充 Snippet，
// 因为读取模板源码本身在生产环境既无意义也泄漏内容。
func (s *Set) Diagnose(err error) (Diagnostic, bool) {
	var te *TemplateError
	if !errors.As(err, &te) {
		return Diagnostic{}, false
	}
	d := Diagnostic{
		Template:  te.Template,
		Line:      te.Line,
		Column:    te.Column,
		ScopeKeys: te.ScopeKeys,
	}
	if s != nil && s.developmentMode {
		d.Snippet = s.SourceSnippet(te.Template, te.Line)
	}
	return d, true
}

// SourceSnippet 返回 line 前后各 diagnosticContextLines 行的源码，错误行以 `>` 标记。
// 读不到源码（路径不存在、loader 不可读）时返回空串，不返回错误。
func (s *Set) SourceSnippet(templatePath string, line int) string {
	if s == nil || s.loader == nil || line <= 0 {
		return ""
	}
	rc, err := s.loader.Open(templatePath)
	if err != nil {
		return ""
	}
	defer rc.Close()
	raw, err := io.ReadAll(rc)
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	from := line - diagnosticContextLines
	if from < 1 {
		from = 1
	}
	to := line + diagnosticContextLines
	if to > len(lines) {
		to = len(lines)
	}

	var b strings.Builder
	for n := from; n <= to; n++ {
		marker := "  "
		if n == line {
			marker = "> "
		}
		fmt.Fprintf(&b, "%s%4d | %s\n", marker, n, lines[n-1])
	}
	return b.String()
}

// DevelopmentMode 报告当前 Set 是否处于开发模式。
func (s *Set) DevelopmentMode() bool { return s != nil && s.developmentMode }
