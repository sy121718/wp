// Command jetcheck 对 Jet 模板做静态检查：
//
//   - 语法：用引擎真实 parser 解析，报出解析期错误的文件与行号；
//   - 引用：{{extends}} / {{import}} / {{include}} 的字面量路径必须能解析到文件，
//     支持以 "/" 开头相对模板根的写法；
//   - 短标签：模板里以 `{{ name(` 形式调用的自定义函数必须已在渲染层注册
//     （注册清单从 pkg/view/jet 与 pkg/view/ui 的 AddGlobal 调用提取，不维护第二份清单）。
//
// 用法：
//
//	go run ./cmd/jetcheck -dir internal/templates
//	go run ./cmd/jetcheck -dir internal/templates -root internal/templates -ext .html,.jet
//
// 退出码：0 通过，1 发现问题。检查结果只打印「文件:行: 说明」，可直接喂给编辑器。
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	jet "go_wp/pkg/view/engine"
	"go_wp/pkg/view/engine/loaders/multi"
)

func main() {
	dir := flag.String("dir", "internal/templates", "模板目录")
	root := flag.String("root", "", "模板根（用于解析以 / 开头的引用；默认等于 -dir）")
	exts := flag.String("ext", ".html,.jet", "模板扩展名（逗号分隔）")
	shared := flag.String("shared", "pkg/view/ui/templates,pkg/builder/editor/templates", "其余模板根（逗号分隔，公共 partial 与编辑器源）")
	allow := flag.String("allow", "", "忽略的模板函数名（逗号分隔；用于已知待修缺陷，慎用）")
	verbose := flag.Bool("v", false, "打印检查通过的文件数")
	flag.Parse()

	if *root == "" {
		*root = *dir
	}

	allowed := map[string]struct{}{}
	for _, name := range splitExts(*allow) {
		allowed[name] = struct{}{}
	}
	roots := append([]string{*root}, splitExts(*shared)...)
	issues, checked, err := run(*dir, roots, splitExts(*shared), splitExts(*exts), allowed)
	if err != nil {
		fmt.Fprintln(os.Stderr, "jetcheck:", err)
		os.Exit(2)
	}
	for _, issue := range issues {
		fmt.Println(issue)
	}
	if len(issues) > 0 {
		fmt.Fprintf(os.Stderr, "jetcheck: %d 个问题（检查 %d 个模板）\n", len(issues), checked)
		os.Exit(1)
	}
	if *verbose {
		fmt.Printf("jetcheck: %d 个模板通过\n", checked)
	}
}

func splitExts(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func run(dir string, roots []string, shared []string, exts []string, allowed map[string]struct{}) (issues []string, checked int, err error) {
	root := roots[0]
	files, err := collectTemplates(dir, exts)
	if err != nil {
		return nil, 0, err
	}
	funcs, err := collectRegisteredFuncs()
	if err != nil {
		return nil, 0, err
	}

	loaders := []jet.Loader{jet.NewOSFileSystemLoader(root)}
	for _, extra := range shared {
		if info, statErr := os.Stat(extra); statErr == nil && info.IsDir() {
			loaders = append(loaders, jet.NewOSFileSystemLoader(extra))
		}
	}
	var loader jet.Loader = loaders[0]
	if len(loaders) > 1 {
		loader = multi.NewLoader(loaders...)
	}
	set := jet.NewSet(loader, jet.WithSafeWriter(nil), jet.InDevelopmentMode())
	for _, file := range files {
		rel, err := filepath.Rel(dir, file)
		if err != nil {
			rel = file
		}
		rel = filepath.ToSlash(rel)
		checked++

		content, readErr := os.ReadFile(file)
		if readErr != nil {
			issues = append(issues, fmt.Sprintf("%s: 读取失败: %v", rel, readErr))
			continue
		}

		if _, parseErr := set.Parse(rel, string(content)); parseErr != nil {
			issues = append(issues, formatParseError(rel, parseErr))
		}
		// 注释里的用法示例不算引用与调用：剥离时保留行号。
		code := stripJetComments(string(content))
		issues = append(issues, checkReferences(rel, code, roots)...)
		issues = append(issues, checkShortTags(rel, code, funcs, allowed)...)
	}
	return issues, checked, nil
}

func collectTemplates(dir string, exts []string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		for _, ext := range exts {
			if strings.HasSuffix(path, ext) {
				files = append(files, path)
				return nil
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}

func formatParseError(rel string, err error) string {
	var te *jet.TemplateError
	if errors.As(err, &te) {
		return fmt.Sprintf("%s:%d: %v", rel, te.Line, te.Err)
	}
	return fmt.Sprintf("%s: %v", rel, err)
}

var jetCommentPattern = regexp.MustCompile(`(?s)\{\*.*?\*\}`)

// stripJetComments 把 {* ... *} 注释换成等量换行，保持后续报错行号不变。
func stripJetComments(src string) string {
	return jetCommentPattern.ReplaceAllStringFunc(src, func(m string) string {
		return strings.Repeat("\n", strings.Count(m, "\n"))
	})
}

var refPattern = regexp.MustCompile(`\{\{\s*(extends|import|include)\s+"([^"]+)"`)

func checkReferences(rel, content string, roots []string) []string {
	var issues []string
	for _, m := range refPattern.FindAllStringSubmatchIndex(content, -1) {
		kind := content[m[2]:m[3]]
		name := content[m[4]:m[5]]
		line := 1 + strings.Count(content[:m[0]], "\n")

		target := name
		if !strings.HasPrefix(target, "/") {
			target = pathJoin(filepath.Dir(rel), target)
		}
		if !existsTemplate(roots, target) {
			issues = append(issues, fmt.Sprintf("%s:%d: %s 引用的模板 %q 不存在", rel, line, kind, name))
		}
	}
	return issues
}

func existsTemplate(roots []string, ref string) bool {
	ref = strings.TrimPrefix(ref, "/")
	for _, root := range roots {
		base := filepath.Join(root, filepath.FromSlash(ref))
		if fileExists(base) {
			return true
		}
		// 引擎 extensions：省略扩展名时按候选后缀补齐。
		for _, suffix := range []string{".jet", ".html.jet", ".jet.html", ".html"} {
			if fileExists(base + suffix) {
				return true
			}
		}
	}
	return false
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func pathJoin(dir, ref string) string {
	return filepath.ToSlash(filepath.Join(filepath.FromSlash(dir), filepath.FromSlash(ref)))
}

// 内置函数与关键字：模板里以 `{{ name(` 出现也不需要注册。
var builtinFuncs = map[string]struct{}{
	"lower": {}, "upper": {}, "hasPrefix": {}, "hasSuffix": {}, "repeat": {}, "replace": {},
	"split": {}, "trimSpace": {}, "html": {}, "url": {}, "safeHtml": {}, "safeJs": {},
	"raw": {}, "unsafe": {}, "writeJson": {}, "json": {}, "map": {}, "slice": {}, "array": {},
	"once": {}, "push": {}, "stack": {}, "attrs": {}, "isset": {}, "len": {}, "ints": {},
	"dump": {}, "exec": {},
	// 请求级注入：取词函数不来自 AddGlobal，而是渲染作用域注入。
	"t": {}, "tf": {}, "tn": {},
	// 模板关键字：{{ if (...) }} / {{ range (...) }} 这类写法不是函数调用。
	"if": {}, "else": {}, "end": {}, "range": {}, "block": {}, "yield": {}, "include": {},
	"import": {}, "extends": {}, "return": {}, "try": {}, "catch": {}, "let": {}, "with": {},
}

var callPattern = regexp.MustCompile(`\{\{\s*([A-Za-z_][A-Za-z0-9_]*)\s*\(`)

func checkShortTags(rel, content string, registered map[string]struct{}, allowed map[string]struct{}) []string {
	var issues []string
	for _, m := range callPattern.FindAllStringSubmatchIndex(content, -1) {
		name := content[m[2]:m[3]]
		if _, ok := builtinFuncs[name]; ok {
			continue
		}
		if _, ok := registered[name]; ok {
			continue
		}
		if _, ok := allowed[name]; ok {
			continue
		}
		line := 1 + strings.Count(content[:m[0]], "\n")
		issues = append(issues, fmt.Sprintf("%s:%d: 模板调用了未注册的模板函数 %q（在 pkg/view/jet 或 pkg/view/ui 里没有 AddGlobal）", rel, line, name))
	}
	return issues
}

// 注册清单来源：渲染层真实的 AddGlobal / AddGlobalFunc 调用。
var addGlobalPattern = regexp.MustCompile(`AddGlobal(?:Func)?\("([A-Za-z_][A-Za-z0-9_]*)"`)

func collectRegisteredFuncs() (map[string]struct{}, error) {
	out := make(map[string]struct{}, 64)
	for _, dir := range []string{"pkg/view/jet", "pkg/view/ui/templates"} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
				continue
			}
			src, err := os.ReadFile(filepath.Join(dir, entry.Name()))
			if err != nil {
				return nil, err
			}
			for _, m := range addGlobalPattern.FindAllStringSubmatch(string(src), -1) {
				out[m[1]] = struct{}{}
			}
		}
	}
	return out, nil
}
