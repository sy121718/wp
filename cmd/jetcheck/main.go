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
//	go run ./cmd/jetcheck -file internal/templates/admin/dashboard.html
//	go run ./cmd/jetcheck -dir internal/templates
//	go run ./cmd/jetcheck -dir internal/templates -root internal/templates -ext .html
//
// 退出码：0 通过，1 发现问题。单文件模式按「绝对路径:行:列: 说明」报告首个指令错误。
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
	viewjet "go_wp/pkg/view/jet"

	json "go_wp/pkg/jsonx"
)

func main() {
	file := flag.String("file", "", "检查单个模板的指令、属性与 HTML 结构，不加载业务引用、路由或 DTO")
	dir := flag.String("dir", "internal/templates", "模板目录")
	root := flag.String("root", "", "模板根（用于解析以 / 开头的引用；默认等于 -dir）")
	exts := flag.String("ext", ".html", "模板扩展名（逗号分隔）")
	shared := flag.String("shared", "pkg/view/ui/templates,pkg/builder/editor/templates", "其余模板根（逗号分隔，公共 partial 与编辑器源）")
	allow := flag.String("allow", "", "忽略的模板函数名（逗号分隔；用于已知待修缺陷，慎用）")
	langDir := flag.String("lang-dir", "public/lang", "词条默认源目录（空串关闭缺词对账）")
	verbose := flag.Bool("v", false, "打印检查通过的文件数")
	urlOnly := flag.Bool("url-only", false, "检查 Jet 编译、HTML 结构、动态 URL 属性和路由名（跨模板根门禁）")
	routesRoot := flag.String("routes", "internal", "扫描 .Name(...) 路由名的 Go 源码目录（空串关闭 route 名校验）")
	pageFields := flag.Bool("page-fields", true, "校验页面模板字段与控制器 DTO 的对应关系（需要 go/types，较慢）")
	flag.Parse()
	if *file != "" {
		if err := checkNativeFile(*file); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	if *root == "" {
		*root = *dir
	}

	allowed := map[string]struct{}{}
	for _, name := range splitExts(*allow) {
		allowed[name] = struct{}{}
	}
	roots := append([]string{*root}, splitExts(*shared)...)
	if *urlOnly {
		*langDir = ""
		*pageFields = false
	}
	// 词库损坏仍检查模板和页面字段，最后统一报告失败。
	dictionaries, dictErr := loadDictionaries(*langDir)
	if dictErr != nil {
		fmt.Fprintln(os.Stderr, "jetcheck:", dictErr)
	}
	issues, checked, err := run(*dir, roots, *urlOnly, splitExts(*exts), allowed, dictionaries)
	if err != nil {
		fmt.Fprintln(os.Stderr, "jetcheck:", err)
		os.Exit(2)
	}
	routeIssues, err := routeNameIssues(*dir, *routesRoot, splitExts(*exts))
	if err != nil {
		fmt.Fprintln(os.Stderr, "jetcheck:", err)
		os.Exit(2)
	}
	issues = append(issues, routeIssues...)
	if *pageFields {
		fields, fieldErr := reportPageFields(defaultPageCheckOptions(roots, *verbose))
		if fieldErr != nil {
			fmt.Fprintln(os.Stderr, "jetcheck: 页面字段检查失败：", fieldErr)
			os.Exit(2)
		}
		issues = append(issues, fields...)
	}
	for _, issue := range issues {
		fmt.Println(issue)
	}
	if dictErr != nil {
		os.Exit(2)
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

func run(dir string, roots []string, nativeOnly bool, exts []string, allowed map[string]struct{}, dicts map[string]map[string]string) (issues []string, checked int, err error) {
	root := roots[0]
	files, err := collectTemplates(dir, exts, nativeOnly)
	if err != nil {
		return nil, 0, err
	}
	var funcs map[string]struct{}
	if !nativeOnly {
		funcs, err = collectRegisteredFuncs()
		if err != nil {
			return nil, 0, err
		}
	}

	loaders := []jet.Loader{jet.NewOSFileSystemLoader(root)}
	var sharedNames []string
	for _, extra := range roots[1:] {
		if filepath.Clean(extra) == filepath.Clean(root) {
			continue
		}
		if _, statErr := os.Stat(extra); errors.Is(statErr, os.ErrNotExist) {
			continue
		} else if statErr != nil {
			return nil, 0, statErr
		}
		loaders = append(loaders, jet.NewOSFileSystemLoader(extra))
		paths, err := collectTemplates(extra, exts, false)
		if err != nil {
			return nil, 0, err
		}
		for _, path := range paths {
			name, err := filepath.Rel(extra, path)
			if err != nil {
				return nil, 0, err
			}
			sharedNames = append(sharedNames, "/"+filepath.ToSlash(name))
		}
	}
	var loader jet.Loader = loaders[0]
	if len(loaders) > 1 {
		loader = multi.NewLoader(loaders...)
	}
	set := jet.NewSet(loader, jet.WithSafeWriter(nil), jet.InDevelopmentMode(), jet.WithTemplateNameExtensions([]string{"", ".html"}), viewjet.WithAdminSugar())
	templates := make(map[string]*jet.Template, len(files))
	var parsed []*jet.Template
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

		// 目录检查必须使用真实加载器，单文件展开看不到业务 import 中的块。
		tpl, expanded, parseErr := set.ParseWithSource(rel, string(content))
		if parseErr != nil {
			issues = append(issues, formatParseError(rel, parseErr))
			// 展开失败仍查原文中的危险 URL，避免首个错误掩盖其他问题。
			if expanded == "" {
				expanded = string(content)
			}
		} else {
			templates[tpl.Name] = tpl
			parsed = append(parsed, tpl)
		}
		code := stripJetComments(expanded)
		issues = append(issues, checkURLAttributes(rel, code)...)
		if nativeOnly {
			continue
		}
		issues = append(issues, checkReferences(rel, code, roots)...)
		issues = append(issues, checkShortTags(rel, code, funcs, allowed)...)
		issues = append(issues, checkTranslations(rel, code, dicts)...)
		// 组件模板的 props 是强类型（core.Atom[Props]），字段名可静态核对。
		if strings.HasSuffix(filepath.ToSlash(dir), "/builder/components") {
			issues = append(issues, checkComponentDTO(rel, code, filepath.Dir(file))...)
		}
	}
	// 用加载器的优先级解析共享根。只用于补齐 include 的上下文，不重复统计主目录。
	for _, name := range sharedNames {
		if templates[name] != nil {
			continue
		}
		tpl, err := set.GetTemplate(name)
		if err != nil {
			issues = append(issues, formatParseError(name, err))
			continue
		}
		templates[tpl.Name] = tpl
	}
	// 等所有文件编译完再按原文件顺序查静态 include，避免依赖文件名排序。
	for _, tpl := range parsed {
		if err := tpl.CheckHTMLIncludes(templates); err != nil {
			issues = append(issues, formatParseError(strings.TrimPrefix(tpl.Name, "/"), err))
		}
	}
	return issues, checked, nil
}

func collectTemplates(dir string, exts []string, includeFixtures bool) ([]string, error) {
	var files []string
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			// 浏览器 Jet 夹具也检查结构。构建器 testdata 是渲染后的金样，不能再次按模板解析。
			if (!includeFixtures && strings.EqualFold(d.Name(), "testdata")) || strings.HasSuffix("/"+filepath.ToSlash(filepath.Clean(path)), "/pkg/builder/testdata/golden") {
				return filepath.SkipDir
			}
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

// builtinTemplates 是渲染期由 Go 注入、磁盘上没有文件的模板名。
//
// `_nodewrap` 由构建器在内存里注册（组件模板都经它包装渲染），
// 所以按磁盘存在性检查会把每个用它 include 的组件都误报。
var builtinTemplates = map[string]struct{}{
	"_nodewrap": {},
}

func checkReferences(rel, content string, roots []string) []string {
	var issues []string
	for _, m := range refPattern.FindAllStringSubmatchIndex(content, -1) {
		kind := content[m[2]:m[3]]
		name := content[m[4]:m[5]]
		line := 1 + strings.Count(content[:m[0]], "\n")
		if _, ok := builtinTemplates[strings.TrimPrefix(name, "/")]; ok {
			continue
		}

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
		if fileExists(base + ".html") {
			return true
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
	// 引擎内置：这 7 个来自 pkg/view/engine/default.go 的 defaultVariables 注册
	// （多具名插槽、条件 class、尾项判断），不是 pkg/view/jet 里 AddGlobal 挂的。
	"slot": {}, "slotRaw": {}, "slotOpen": {}, "slotClose": {}, "yieldSlot": {}, "hasSlot": {}, "includeFirst": {},
	"classList": {}, "isLast": {}, "filterOpts": {}, "optMatch": {},
	// 请求级注入：取词函数不来自 AddGlobal，而是渲染作用域注入。
	"t": {}, "tf": {}, "tn": {},
	// 模板关键字：{{ if (...) }} / {{ range (...) }} 这类写法不是函数调用。
	"if": {}, "else": {}, "end": {}, "range": {}, "block": {}, "yield": {}, "include": {},
	"import": {}, "extends": {}, "return": {}, "try": {}, "catch": {}, "let": {}, "with": {},
}

// letPattern 收集模板内 let 绑定的局部名（{{ x := … }} 或 {{ x, y := … }}）。
// 模板里 {{ statusLabel(sv) }} 这类调用的是 let 绑定的函数值，不是模板函数。
var letPattern = regexp.MustCompile(`\{\{\s*([A-Za-z_][A-Za-z0-9_]*(?:\s*,\s*[A-Za-z_][A-Za-z0-9_]*)*)\s*:=`)

// collectLetNames 返回本模板内声明的局部名集合。
func collectLetNames(content string) map[string]struct{} {
	out := map[string]struct{}{}
	for _, m := range letPattern.FindAllStringSubmatch(content, -1) {
		for _, name := range strings.Split(m[1], ",") {
			if name = strings.TrimSpace(name); name != "" {
				out[name] = struct{}{}
			}
		}
	}
	return out
}

var callPattern = regexp.MustCompile(`\{\{\s*([A-Za-z_][A-Za-z0-9_]*)\s*\(`)

func checkShortTags(rel, content string, registered map[string]struct{}, allowed map[string]struct{}) []string {
	locals := collectLetNames(content)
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
		if _, ok := locals[name]; ok {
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

// 词条默认源：public/lang/<lang>/<module>.json，entries[].key / value。
type langEntry struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type langDocument struct {
	Module  string      `json:"module"`
	Lang    string      `json:"lang"`
	Entries []langEntry `json:"entries"`
}

// loadDictionaries 收集每个语言的 key → value；目录为空时返回 nil（关闭对账）。
func loadDictionaries(dir string) (map[string]map[string]string, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, nil
	}
	out := map[string]map[string]string{}
	langs, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	for _, langEntryDir := range langs {
		if !langEntryDir.IsDir() {
			continue
		}
		lang := langEntryDir.Name()
		dict := map[string]string{}
		files, err := os.ReadDir(filepath.Join(dir, lang))
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			if f.IsDir() || !strings.HasSuffix(f.Name(), ".json") {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(dir, lang, f.Name()))
			if err != nil {
				return nil, err
			}
			var doc langDocument
			if err := json.Unmarshal(raw, &doc); err != nil {
				return nil, fmt.Errorf("%s/%s: %w", lang, f.Name(), err)
			}
			for _, e := range doc.Entries {
				if e.Key == "" {
					continue
				}
				dict[e.Key] = e.Value
			}
		}
		out[lang] = dict
	}
	return out, nil
}

var translateCallPattern = regexp.MustCompile(`\bt\(\s*"([A-Za-z][A-Za-z0-9_]*)"\s*,\s*"([^"]*)"`)

// checkTranslations 对账模板里的 t(key, fallback) 与词条默认源：
//   - key 在任一语言里都不存在 → 缺词；
//   - fallback 与词条 value 的具名占位符集合不一致 → 占位符漂移（翻译后会缺参）。
func checkTranslations(rel, content string, dicts map[string]map[string]string) []string {
	if len(dicts) == 0 {
		return nil
	}
	var issues []string
	for _, m := range translateCallPattern.FindAllStringSubmatchIndex(content, -1) {
		key := content[m[2]:m[3]]
		fallback := content[m[4]:m[5]]
		line := 1 + strings.Count(content[:m[0]], "\n")

		found := false
		for _, dict := range dicts {
			if _, ok := dict[key]; ok {
				found = true
				break
			}
		}
		if !found {
			issues = append(issues, fmt.Sprintf("%s:%d: 词条 %q 在 public/lang 下不存在（缺词会退回归口文案）", rel, line, key))
			continue
		}
		for lang, dict := range dicts {
			value, ok := dict[key]
			if !ok {
				continue
			}
			if diff := placeholderDiff(fallback, value); diff != "" {
				issues = append(issues, fmt.Sprintf("%s:%d: 词条 %q 的 %s 占位符与模板兜底不一致：%s", rel, line, key, lang, diff))
			}
		}
	}
	return issues
}

// placeholderDiff 比较「模板兜底」与「词条 value」的具名占位符集合：
// 兜底缺少 = 词条 value 需要、但模板兜底没写；兜底多出 = 兜底写了、词条没有。
func placeholderDiff(fallback, value string) string {
	pf, pv := placeholderNames(fallback), placeholderNames(value)
	var missing, extra []string
	for name := range pv {
		if _, ok := pf[name]; !ok {
			missing = append(missing, name)
		}
	}
	for name := range pf {
		if _, ok := pv[name]; !ok {
			extra = append(extra, name)
		}
	}
	if len(missing) == 0 && len(extra) == 0 {
		return ""
	}
	sort.Strings(missing)
	sort.Strings(extra)
	var parts []string
	if len(missing) > 0 {
		parts = append(parts, "兜底缺少 {"+strings.Join(missing, "},{")+"}")
	}
	if len(extra) > 0 {
		parts = append(parts, "兜底多出 {"+strings.Join(extra, "},{")+"}")
	}
	return strings.Join(parts, "；")
}

func placeholderNames(text string) map[string]struct{} {
	out := map[string]struct{}{}
	for i := 0; i < len(text); i++ {
		if text[i] != '{' {
			continue
		}
		end := strings.IndexByte(text[i+1:], '}')
		if end < 0 {
			break
		}
		name := text[i+1 : i+1+end]
		valid := name != ""
		for j := 0; j < len(name); j++ {
			c := name[j]
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_') {
				valid = false
				break
			}
		}
		if valid {
			out[name] = struct{}{}
		}
		i += end
	}
	return out
}
