package architecture

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// styleAllowance 是控制面内联样式白名单条目。
//
// 白名单默认为空：CSP 收紧后，控制面模板与 Go 不再允许 style="" 属性、<style>
// 标签或 setAttribute('style', ...)。确有无法消除的例外时必须同时写明理由与负责人，
// 并同步报告给任务负责人确认。
type styleAllowance struct {
	Reason string
	Owner  string
}

var (
	styleAttrRe        = regexp.MustCompile(`(?i)(?:^|[\s"'])style\s*=`)
	styleTagRe         = regexp.MustCompile(`(?i)<style\b`)
	setAttributeStyle  = regexp.MustCompile(`(?i)setAttribute\s*\(\s*["']style["']`)
	jetTemplateComment = regexp.MustCompile(`(?s)\{\*.*?\*\}`)
	htmlComment        = regexp.MustCompile(`(?s)<!--.*?-->`)
)

// 仅拦截写入样式字面量，几何撤销仍需读取和还原运行时快照。
var editorStaticCSS = regexp.MustCompile("\\bstyle\\s*(?:\\.\\s*cssText|\\[\\s*['\"]cssText['\"]\\s*\\])\\s*\\+?=\\s*['\"`]")

var styleTemplateRoots = []string{
	"internal/templates/admin",
	"internal/templates/workbench",
	"pkg/view/ui/templates",
	"pkg/builder/editor/templates",
}

// 控制面渲染相关 Go 包；访客内容管线、邮件模板等不在本门禁范围内。
var styleGoRoots = []string{
	"pkg/view",
	"internal/templates",
	"pkg/builder/editor",
	"internal/module/workbench",
}

// 控制面第一方 TS/JS 源目录。
var styleScriptRoots = []string{
	"internal/templates/src",
	"internal/templates/static/js",
	"pkg/view/ui/src",
	"pkg/view/ui/assets/js",
	"pkg/builder/editor/src",
	"pkg/builder/editor/assets/js",
	"internal/module/workbench/http/scripts",
}

func TestControlPlaneHasNoInlineStyle(t *testing.T) {
	root := repoRoot(t)
	offenders, allowanceErrors := scanStyleBoundary(root, nil)
	for _, msg := range allowanceErrors {
		t.Errorf("内联样式白名单校验失败：%s", msg)
	}
	if len(offenders) > 0 {
		sort.Strings(offenders)
		t.Fatalf("控制面发现内联样式（共 %d 处）:\n  %s\n"+
			"修法：静态样式改 CSS 类；动态值改 data-* 属性 + CSS 自定义属性/CSSOM（el.style.setProperty），"+
			"禁止 style=\"\"、<style> 与 setAttribute('style')。",
			len(offenders), strings.Join(offenders, "\n  "))
	}
}

func TestStyleBoundaryDetectsViolations(t *testing.T) {
	root := t.TempDir()
	writeTempGo(t, root, "internal/templates/admin/bad.html", `<div style="color:red"></div>`)
	writeTempGo(t, root, "internal/templates/admin/bad_tags.html", `<style>p{color:red}</style>`)
	writeTempGo(t, root, "internal/templates/admin/bad_set.html", `<script>el.setAttribute('style', 'x')</script>`)
	writeTempGo(t, root, "pkg/view/bad.go", "package view\nvar x = `<div style=\"x\"></div>`\n")
	writeTempGo(t, root, "pkg/view/ui/src/bad.ts", `el.setAttribute("style", "x");`+"\n")

	offenders, allowanceErrors := scanStyleBoundary(root, nil)
	if len(allowanceErrors) != 0 {
		t.Fatalf("无白名单时不应产生白名单校验错误：%v", allowanceErrors)
	}
	for _, kind := range []string{
		"internal/templates/admin/bad.html",
		"internal/templates/admin/bad_tags.html",
		"internal/templates/admin/bad_set.html",
		"pkg/view/bad.go",
		"pkg/view/ui/src/bad.ts",
	} {
		if !containsSubstring(offenders, kind) {
			t.Fatalf("负例 %s 未被门禁拦下，实际：%v", kind, offenders)
		}
	}
}

func TestStyleBoundaryEditorCSSWrites(t *testing.T) {
	root := t.TempDir()
	const dir = "pkg/builder/editor/src/js/editor/"
	writeTempGo(t, root, dir+"geometry-viewport.ts", "tick.style.cssText +=\n `left:${n}px`;")
	writeTempGo(t, root, dir+"methods/controls/table-modal.ts", `dialog.style.cssText = 'width:50%';`)
	writeTempGo(t, root, dir+"geometry-present.ts", `const saved = el.style.cssText; el.style.cssText = saved || ""; el.style.width = width + "px";`)
	bad, errs := scanStyleBoundary(root, nil)
	if len(errs) != 0 || len(bad) != 2 || !containsSubstring(bad, "geometry-viewport.ts:1") || !containsSubstring(bad, "table-modal.ts:1") {
		t.Fatalf("应拦截样式字面量并允许几何快照与动态坐标，实际 %v，错误 %v", bad, errs)
	}
}

func TestStyleAllowanceRequiresReasonAndOwner(t *testing.T) {
	root := t.TempDir()
	writeTempGo(t, root, "internal/templates/admin/bad.html", `<div style="color:red"></div>`)

	_, allowanceErrors := scanStyleBoundary(root, map[string]styleAllowance{
		"internal/templates/admin/bad.html": {Reason: "示例", Owner: ""},
	})
	if !containsSubstring(allowanceErrors, "Owner") {
		t.Fatalf("白名单缺少负责人应报错，实际：%v", allowanceErrors)
	}

	offenders, allowanceErrors := scanStyleBoundary(root, map[string]styleAllowance{
		"internal/templates/admin/clean.html": {Reason: "示例", Owner: "某人"},
	})
	if len(allowanceErrors) == 0 || !containsSubstring(allowanceErrors, "不再命中") {
		t.Fatalf("白名单条目不再命中任何违规时应报错，实际：%v", allowanceErrors)
	}
	if !containsSubstring(offenders, "internal/templates/admin/bad.html") {
		t.Fatalf("实际违规仍应被报出：%v", offenders)
	}
}

// scanStyleBoundary 扫描控制面模板、Go 字符串与 TS/JS 源中的内联样式用法。
// 返回硬性违规与白名单自身校验失败两类信息。
func scanStyleBoundary(root string, allowlist map[string]styleAllowance) (offenders []string, allowanceErrors []string) {
	hitsByFile := map[string][]string{}

	record := func(rel, kind string, line int) {
		hitsByFile[rel] = append(hitsByFile[rel], fmt.Sprintf("%s:%d %s", rel, line, kind))
	}

	// 1) 控制面模板：style=""、<style> 标签、setAttribute('style')。
	for _, dir := range styleTemplateRoots {
		base := filepath.Join(root, filepath.FromSlash(dir))
		_ = filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				return nil
			}
			if !strings.HasSuffix(path, ".html") {
				return nil
			}
			rel := relSlash(root, path)
			raw, readErr := os.ReadFile(path)
			if readErr != nil {
				return nil
			}
			text := jetTemplateComment.ReplaceAllString(string(raw), "")
			text = htmlComment.ReplaceAllString(text, "")
			for _, m := range styleAttrRe.FindAllStringIndex(text, -1) {
				record(rel, "模板 style= 内联样式属性", lineOf(text, m[0]))
			}
			for _, m := range styleTagRe.FindAllStringIndex(text, -1) {
				record(rel, "模板 <style> 内联样式块", lineOf(text, m[0]))
			}
			for _, m := range setAttributeStyle.FindAllStringIndex(text, -1) {
				record(rel, "模板 setAttribute('style')", lineOf(text, m[0]))
			}
			return nil
		})
	}

	// 2) 控制面 Go 源码：只看字符串字面量，注释不算证据。
	fset := token.NewFileSet()
	for _, dir := range styleGoRoots {
		base := filepath.Join(root, filepath.FromSlash(dir))
		_ = filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			rel := relSlash(root, path)
			file, parseErr := parser.ParseFile(fset, path, nil, 0)
			if parseErr != nil {
				return nil
			}
			ast.Inspect(file, func(n ast.Node) bool {
				lit, ok := n.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					return true
				}
				value, unquoteErr := strconv.Unquote(lit.Value)
				if unquoteErr != nil {
					value = lit.Value
				}
				line := fset.Position(lit.Pos()).Line
				if styleAttrRe.MatchString(value) {
					record(rel, "Go 字符串 style= 内联样式属性", line)
				}
				if styleTagRe.MatchString(value) {
					record(rel, "Go 字符串 <style> 内联样式块", line)
				}
				if setAttributeStyle.MatchString(value) {
					record(rel, "Go 字符串 setAttribute('style')", line)
				}
				return true
			})
			return nil
		})
	}

	// 3) 控制面 TS/JS 源：拦截 setAttribute('style', ...)。
	for _, dir := range styleScriptRoots {
		base := filepath.Join(root, filepath.FromSlash(dir))
		_ = filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if strings.Contains(filepath.ToSlash(path), "/vendor/") {
				return nil
			}
			if !strings.HasSuffix(path, ".ts") && !strings.HasSuffix(path, ".js") && !strings.HasSuffix(path, ".cjs") {
				return nil
			}
			rel := relSlash(root, path)
			raw, readErr := os.ReadFile(path)
			if readErr != nil {
				return nil
			}
			text := string(raw)
			const editorDir = "pkg/builder/editor/src/js/editor/"
			if strings.HasPrefix(rel, editorDir+"geometry-") && strings.HasSuffix(rel, ".ts") || rel == editorDir+"methods/controls/table-modal.ts" {
				for _, m := range editorStaticCSS.FindAllStringIndex(text, -1) {
					record(rel, "编辑器 style.cssText 静态样式", lineOf(text, m[0]))
				}
			}
			for _, m := range setAttributeStyle.FindAllStringIndex(text, -1) {
				record(rel, "JS/TS setAttribute('style')", lineOf(text, m[0]))
			}
			return nil
		})
	}

	// 白名单自身校验：每条必须写明 Reason 与 Owner。
	for file, entry := range allowlist {
		if strings.TrimSpace(entry.Reason) == "" {
			allowanceErrors = append(allowanceErrors, fmt.Sprintf("%s 白名单缺少 Reason", file))
		}
		if strings.TrimSpace(entry.Owner) == "" {
			allowanceErrors = append(allowanceErrors, fmt.Sprintf("%s 白名单缺少 Owner（负责人）", file))
		}
	}

	files := make([]string, 0, len(hitsByFile))
	for rel := range hitsByFile {
		files = append(files, rel)
	}
	sort.Strings(files)
	for _, rel := range files {
		if entry, ok := allowlist[rel]; ok && strings.TrimSpace(entry.Reason) != "" && strings.TrimSpace(entry.Owner) != "" {
			continue
		}
		offenders = append(offenders, hitsByFile[rel]...)
	}
	for file := range allowlist {
		if len(hitsByFile[file]) == 0 {
			allowanceErrors = append(allowanceErrors, fmt.Sprintf("%s 白名单条目不再命中任何违规，请删除", file))
		}
	}
	return offenders, allowanceErrors
}

func relSlash(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return filepath.ToSlash(path)
	}
	return filepath.ToSlash(rel)
}

func lineOf(text string, offset int) int {
	return strings.Count(text[:offset], "\n") + 1
}
