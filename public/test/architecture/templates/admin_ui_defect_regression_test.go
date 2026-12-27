package templates

import (
	"fmt"
	"go_wp/pkg/view/jet"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
)

// 查询串只能由 route 的成对参数生成。模板表达式后手拼 "&k=v"（{{ ... }}&k=v）
// 在 route 省掉空值参数时会把 & 粘到路径上（/new&drawer=1 → 404），是系统性写法缺陷。
// 属性值里已经有 "?" 的追加（?project={{x}}&amp;id={{y}}）合法，不在此列。
func TestTemplatesDoNotConcatRawQuery(t *testing.T) {
	var bad []string
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".html" {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(raw), "\n") {
			for at := 0; ; {
				idx := strings.Index(line[at:], "}}&")
				if idx < 0 {
					break
				}
				pos := at + idx
				at = pos + 1
				// 属性值起点：该 & 之前最近的一个引号；中间已出现 "?" 说明查询串早已开始。
				start := strings.LastIndexAny(line[:pos], `"'`)
				if start >= 0 && strings.Contains(line[start:pos], "?") {
					continue
				}
				// 非 &amp; 的 HTML 命名实体（如 }}&nbsp;）是正文分隔符，不是查询串拼接。
				if isNonAmpHTMLEntity(line[pos+2:]) {
					continue
				}
				bad = append(bad, fmt.Sprintf("%s:%d: %s", path, i+1, strings.TrimSpace(line)))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("遍历模板目录失败: %v", err)
	}
	if len(bad) > 0 {
		t.Errorf("发现 %d 处模板表达式后手拼查询串（route 已返回 safeURL(href)，查询串要作为 route 参数传）：\n%s",
			len(bad), strings.Join(bad, "\n"))
	}
}

func isNonAmpHTMLEntity(s string) bool {
	if !strings.HasPrefix(s, "&") {
		return false
	}
	semi := strings.IndexByte(s[1:], ';')
	if semi <= 0 || semi > 12 {
		return false
	}
	name := s[1 : 1+semi]
	if name == "amp" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '#') {
			return false
		}
	}
	return true
}

// route() 出口已经是 safeURL(href)（pkg/view/jet/route_port.go:66），外面再包一层
// 是重复包裹：语义上无害但会让人误以为 route 可能返回未转义地址，进而手拼查询串。
func TestTemplatesDoNotDoubleWrapRouteWithSafeURL(t *testing.T) {
	var bad []string
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".html" {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(raw), "\n") {
			if strings.Contains(line, "safeURL(route(") {
				bad = append(bad, fmt.Sprintf("%s:%d: %s", path, i+1, strings.TrimSpace(line)))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("遍历模板目录失败: %v", err)
	}
	if len(bad) > 0 {
		t.Errorf("发现 %d 处对 route() 重复包裹 safeURL（route 已返回 safeURL(href)，直接取用即可）：\n%s",
			len(bad), strings.Join(bad, "\n"))
	}
}

// 模板侧的 sprintf 把每个实参都 stringify 后再交给 fmt，所以 %d / %f 永远拿不到数字，
// 页面上会直接印出 %!d(string=3)。数字格式统一由 fixed() 或 %s 承担。
func TestTemplatesDoNotUseNumericVerbsInSprintf(t *testing.T) {
	verb := regexp.MustCompile(`sprintf\([^)]*%[-+ 0-9.#]*[dfxeEgG]`)
	var bad []string
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".html" {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(raw), "\n") {
			if verb.MatchString(line) {
				bad = append(bad, fmt.Sprintf("%s:%d: %s", path, i+1, strings.TrimSpace(line)))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("遍历模板目录失败: %v", err)
	}
	if len(bad) > 0 {
		t.Errorf("发现 %d 处 sprintf 使用数字占位符（实参已被 stringify，数字占位拿不到数字；请改用字符串占位或 fixed()）：\n%s",
			len(bad), strings.Join(bad, "\n"))
	}
}

// 按生产模板源展开 Jet 指令，检查所有分支以及显式和自动引入的公共模板。
func TestDrawerFragmentsCarryNoForbiddenTags(t *testing.T) {
	var files []string
	err := filepath.WalkDir("admin", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".html" {
			return err
		}
		if filepath.Base(filepath.Dir(path)) == "drawers" {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("遍历抽屉目录失败: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("没有找到任何抽屉模板，遍历口径已失效")
	}

	source, err := newUICompositeFS(appTemplatesFS)
	if err != nil {
		t.Fatal(err)
	}
	if bad := drawerViolations(source, files); len(bad) > 0 {
		t.Errorf("抽屉片段（含引用闭包）发现 %d 处问题：\n%s", len(bad), strings.Join(bad, "\n"))
	}
}

func drawerViolations(source fs.FS, files []string) []string {
	// 与 request.ts 的 drawerFragmentOf 保持一致，静态检查禁用标签和属性。
	forbidden := regexp.MustCompile(`(?i)<\s*(script|style|link|meta|base|iframe|object|embed|svg|math|template|noscript|hx-[a-z-]+)\b`)
	inlineHandler := regexp.MustCompile(`(?i)(?:^|\s)on[a-z]+\s*=`)
	specialAttr := regexp.MustCompile(`(?i)(?:^|\s)(srcdoc|formaction|data-write-oob|data-write-auto|is)(?:\s|=|/?>|$)`)
	includeRe := regexp.MustCompile(`\{\{-?\s*(?:include|includeIf|includeFirst|import)\s+"([^"]+)"`)
	commentRe := regexp.MustCompile(`\{\*[\s\S]*?\*\}`)

	var bad []string
	seen := map[string]bool{}
	var walk func(path string)
	walk = func(path string) {
		if seen[path] {
			return
		}
		seen[path] = true
		raw, err := fs.ReadFile(source, path)
		if err != nil {
			bad = append(bad, fmt.Sprintf("%s: 读取失败：%v", path, err))
			return
		}
		// 保留运行时 <template> 的禁令。只有实际展开后消失的标签才不参与检查。
		text, err := jet.ExpandAdminSugar(path, string(raw))
		if err != nil {
			bad = append(bad, fmt.Sprintf("%s: Jet 展开失败：%v", path, err))
			return
		}
		text = commentRe.ReplaceAllStringFunc(text, func(comment string) string {
			return strings.Repeat("\n", strings.Count(comment, "\n"))
		})
		for i, line := range strings.Split(text, "\n") {
			if m := forbidden.FindString(line); m != "" {
				bad = append(bad, fmt.Sprintf("%s:%d: 禁止标签 %s（抽屉片段里有它，整份片段会被判无效）", path, i+1, m))
			}
			if m := inlineHandler.FindString(line); m != "" {
				bad = append(bad, fmt.Sprintf("%s:%d: 内联事件属性 %s（抽屉片段禁止 on* 属性）", path, i+1, strings.TrimSpace(m)))
			}
			if m := specialAttr.FindString(line); m != "" {
				bad = append(bad, fmt.Sprintf("%s:%d: 受限属性 %s（抽屉片段禁止该属性）", path, i+1, strings.TrimSpace(m)))
			}
		}
		for _, m := range includeRe.FindAllStringSubmatch(text, -1) {
			target := m[1]
			if !filepath.IsAbs(target) {
				target = filepath.Join("/", filepath.Dir(path), target)
			}
			walk(strings.TrimPrefix(filepath.Clean(target), "/"))
		}
	}
	for _, f := range files {
		walk(f)
	}
	return bad
}

func TestDrawerFragmentsAfterJetExpansion(t *testing.T) {
	const root = "admin/example/drawers/new.html"
	const part = "admin/example/components/part.html"
	source := fstest.MapFS{
		root: {Data: []byte(`{{import "../components/part.html"}}`)},
		part: {Data: []byte(`<template x-switch=".Kind"><template x-case="a">安全</template></template>`)},
	}
	if bad := drawerViolations(source, []string{root}); len(bad) != 0 {
		t.Fatalf("编译时分支被误判：%v", bad)
	}
	for _, forbidden := range []string{
		`<template>原生模板</template>`, `<script></script>`, `<button onclick="run()"></button>`,
		`<button :formaction=".Action"></button>`, `<div data-write-auto></div>`,
	} {
		source[part].Data = []byte(`<template x-switch=".Kind"><template x-case="a">` + forbidden + `</template></template>`)
		bad := drawerViolations(source, []string{root})
		if len(bad) != 1 || !strings.HasPrefix(bad[0], part+":1:") {
			t.Errorf("未准确定位分支内的 %s：%v", forbidden, bad)
		}
	}
}

// 抽屉片段必须声明 data-drawer-fragment（直接写或在 drawer_shell 的 drawerOpen 内），
// 否则 request.ts 的 drawerFragmentOf 会把 200 HTML 静默拒收并让抽屉一直空白。
func TestDrawerFragmentsHaveRootMarker(t *testing.T) {
	var files []string
	err := filepath.WalkDir("admin", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".html" {
			return err
		}
		if filepath.Base(filepath.Dir(path)) == "drawers" {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("遍历抽屉目录失败: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("没有找到任何抽屉模板")
	}
	var bad []string
	for _, f := range files {
		raw, rerr := os.ReadFile(f)
		if rerr != nil {
			t.Fatalf("读取 %s 失败: %v", f, rerr)
		}
		txt := string(raw)
		if !strings.Contains(txt, "data-drawer-fragment") && !strings.Contains(txt, "drawerOpen(") && !strings.Contains(txt, "<form x-drawer") {
			bad = append(bad, f)
		}
	}
	if len(bad) > 0 {
		t.Errorf("以下抽屉模板缺少 data-drawer-fragment（或 drawerOpen），点击后抽屉将为空白：\n%s", strings.Join(bad, "\n"))
	}
}

// 表格与悬浮预览使用各自的隐式依赖。只有实际导入缩略图才会引入运行时模板。
func TestDrawerTableDependencies(t *testing.T) {
	const root = "admin/example/drawers/table.html"
	const src = `<table x-table><template x-slot="head"><th>商品</th></template>
	<tr><td>名称</td></tr></table>`
	violations := func(body string) []string {
		t.Helper()
		source, err := newUICompositeFS(fstest.MapFS{root: {Data: []byte(body)}})
		if err != nil {
			t.Fatal(err)
		}
		return drawerViolations(source, []string{root})
	}
	if bad := violations(src); len(bad) != 0 {
		t.Fatalf("普通表格不能引入缩略图预览：%v", bad)
	}
	withThumb := "{{import \"/admin/partials/table_thumb.html\"}}\n" + strings.Replace(src, "名称", `{{yield tableThumb(src=.Image)}}`, 1)
	if bad := violations(withThumb); len(bad) != 1 || !strings.Contains(bad[0], "禁止标签 <template") {
		t.Fatalf("漏检缩略图依赖中的运行时模板：%v", bad)
	}
}
