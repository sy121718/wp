package architecture

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	reRichEditorAsset       = regexp.MustCompile(`trix\.umd(?:\.min)?\.js|trix\.css|rich-editor\.css|rich-editor-boot\.js|rich-editor/[\w.-]+\.js`)
	reJetComment            = regexp.MustCompile(`(?s)\{\*.*?\*\}`)
	reLegacyPagerBar        = regexp.MustCompile(`\bpagerBar\s*\(`)
	reRetiredTemplateFuncs  = regexp.MustCompile(`\b(?:formValue|formChecked|percentChangeDir|navOpen|amountDash|formatTime)\s*\(`)
	reLegacyFieldOpen       = regexp.MustCompile(`\{\{\s*yield\s+fieldOpen\s*\(`)
	reLegacyEmptyRowArgs    = regexp.MustCompile(`<tr[^>]*\bx-empty-row\b[^>]*\b(?::?(?:cols|selectable))\s*=`)
	reLegacyImportDirective = regexp.MustCompile(`\{\{\s*import\s+"([^"]+)"\s*\}\}`)
	reLegacyBlockDecl       = regexp.MustCompile(`\{\{\s*block\s+([a-zA-Z_]\w*)\s*\(`)
	reLegacyCSRFInput       = regexp.MustCompile(`name\s*=\s*["']csrf_token["']`)
	reLegacyTableOpen       = regexp.MustCompile(`<table[^>]*\bx-table\b`)
	reLegacyTableClose      = regexp.MustCompile(`</table>`)
	reHandwrittenDataItem   = regexp.MustCompile(`\sclass\s*=\s*(?:"[^"]*\bkv-item\b|'[^']*\bkv-item\b)`)
	// 只检查整项静态取词。含参数、条件表达式或拼接的属性无法直接换成 t:attr。
	translationStart = `\s*t\s*\(\s*"[A-Za-z][A-Za-z0-9]*"\s*,\s*`
	// 含换行等转义序列的兜底保留 :attr='t(...)'，由 Jet 表达式解码。
	plainTranslation = translationStart + `"[^"\\]+"\s*\)\s*`
	rawTranslation   = translationStart + `"(?:[^"\\]|\\.)+"\s*\)\s*`
	rePlainTAttr     = regexp.MustCompile(`(?:\s|\}\})(?:[a-zA-Z][\w-]*\s*=\s*["']\{\{` + rawTranslation + `\}\}["']|:[a-zA-Z][\w-]*\s*=\s*'` + plainTranslation + `')`)
)

func scanTemplateLegacyViolations(relPath, content string, resolveBlocks func(importTarget string) []string) []string {
	var errs []string
	slash := filepath.ToSlash(relPath)
	content = reJetComment.ReplaceAllString(content, "")

	if reLegacyPagerBar.MatchString(content) {
		errs = append(errs, slash+": 已退役的 pagerBar(...) 调用，请改用 <nav x-pagination>")
	}
	if m := reRetiredTemplateFuncs.FindString(content); m != "" {
		errs = append(errs, slash+": 已退役的 Jet 全局函数调用 "+strings.TrimSpace(m)+"，请改用当前原语（如 dateTime / textOr(amount(...), \"—\")）")
	}
	if reLegacyFieldOpen.MatchString(content) {
		errs = append(errs, slash+": 已退役的 {{yield fieldOpen(...)}}，请改用原生 <input/select x-field>")
	}
	if (strings.HasPrefix(slash, "internal/templates/admin/") || strings.HasPrefix(slash, "pkg/view/ui/templates/admin/")) && reRichEditorAsset.MatchString(content) {
		errs = append(errs, slash+": 后台模板禁止手工引入 Trix 和富文本扩展资源，已由 lazy-controls.ts 按 [data-rich-editor] 按需加载")
	}
	if strings.HasPrefix(slash, "internal/templates/admin/") && reHandwrittenDataItem.MatchString(content) {
		errs = append(errs, slash+": 后台模板禁止手写 .kv-item，请在原生 dl.kv 内使用 <div x-data-item>（传 value 或写正文）")
	}
	for _, m := range rePlainTAttr.FindAllStringIndex(content, -1) {
		line := 1 + strings.Count(content[:m[0]+1], "\n")
		errs = append(errs, fmt.Sprintf("%s:%d: 静态属性取词请使用 t:attr=\"key|兜底\"，含转义序列时使用 :attr='t(...)'", slash, line))
	}
	if strings.Contains(content, "list_tools.html") || strings.Contains(content, "select_field.html") {
		errs = append(errs, slash+": 引用了已删除的废弃公共部件 list_tools.html / select_field.html")
	}
	if strings.HasPrefix(slash, "pkg/view/ui/templates/") && !strings.HasSuffix(slash, "/csrf_field.html") {
		if reLegacyCSRFInput.MatchString(content) {
			errs = append(errs, slash+": 公共 UI 模板禁止手写 name=\"csrf_token\"，请使用 {{csrfField()}} 或 <input x-csrf type=\"hidden\">")
		}
	}
	// 检查 x-table 作用域内的 x-empty-row 不得传无效 cols/selectable。
	if reLegacyEmptyRowArgs.MatchString(content) {
		depth := 0
		lines := strings.Split(content, "\n")
		for _, line := range lines {
			if reLegacyTableOpen.MatchString(line) {
				depth++
			}
			if depth > 0 && reLegacyEmptyRowArgs.MatchString(line) {
				errs = append(errs, slash+": x-table 内 x-empty-row 自动继承列跨度，禁止传 cols/selectable")
			}
			if depth > 0 && reLegacyTableClose.MatchString(line) {
				depth--
			}
		}
	}
	// 检查 internal/templates 下未使用的 {{import "..."}}（导入的 block 名在当前文件未出现）。
	if strings.HasPrefix(slash, "internal/templates/") && resolveBlocks != nil {
		for _, m := range reLegacyImportDirective.FindAllStringSubmatch(content, -1) {
			target := m[1]
			blocks := resolveBlocks(target)
			if len(blocks) == 0 {
				continue
			}
			used := false
			for _, b := range blocks {
				if strings.Contains(content, b+"(") {
					used = true
					break
				}
			}
			if !used {
				errs = append(errs, slash+": 未使用的 {{import \""+target+"\"}}")
			}
		}
	}
	return errs
}

func TestTemplateLegacyMigrationGate(t *testing.T) {
	root := repoRoot(t)
	for _, retired := range []string{
		"pkg/view/ui/templates/admin/partials/list_tools.html",
		"pkg/view/ui/templates/admin/partials/select_field.html",
	} {
		if _, err := os.Stat(filepath.Join(root, retired)); err == nil {
			t.Errorf("已退役公共部件复活：%s", retired)
		}
	}

	blockCache := map[string][]string{}
	loadBlocks := func(abs string) []string {
		if cached, ok := blockCache[abs]; ok {
			return cached
		}
		raw, err := os.ReadFile(abs)
		if err != nil {
			blockCache[abs] = nil
			return nil
		}
		var names []string
		for _, m := range reLegacyBlockDecl.FindAllStringSubmatch(string(raw), -1) {
			names = append(names, m[1])
		}
		blockCache[abs] = names
		return names
	}

	for _, base := range []string{"internal/templates", "pkg/view/ui/templates", "pkg/builder", "internal/builder", "cmd/ui-showcase/templates"} {
		err := filepath.WalkDir(filepath.Join(root, base), func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == "testdata" {
					return filepath.SkipDir
				}
				return nil
			}
			ext := filepath.Ext(path)
			if ext != ".html" {
				return nil
			}
			raw, rerr := os.ReadFile(path)
			if rerr != nil {
				return rerr
			}
			rel, _ := filepath.Rel(root, path)
			dir := filepath.Dir(path)
			resolve := func(target string) []string {
				candidates := []string{
					filepath.Join(dir, target),
					filepath.Join(root, "pkg/view/ui/templates/admin/partials", filepath.Base(target)),
				}
				for _, c := range candidates {
					if names := loadBlocks(c); len(names) > 0 {
						return names
					}
				}
				return nil
			}
			for _, msg := range scanTemplateLegacyViolations(rel, string(raw), resolve) {
				t.Error(msg)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("扫描 %s 失败: %v", base, err)
		}
	}
}

func TestTemplateLegacyMigrationGateSamples(t *testing.T) {
	resolve := func(target string) []string {
		if target == "../partials/media_field.html" {
			return []string{"mediaField"}
		}
		return nil
	}
	cases := []struct {
		name    string
		path    string
		src     string
		wantHit bool
	}{
		{"pagerBar 拦截", "internal/templates/admin/demo.html", `{{pagerBar(.Pagination, "/admin/x")}}`, true},
		{"退役全局函数拦截", "internal/templates/admin/demo.html", `{{formatTime(.CreatedAt)}}`, true},
		{"退役 amountDash 拦截", "internal/templates/admin/demo.html", `{{amountDash(.Price)}}`, true},
		{"fieldOpen 拦截", "internal/templates/admin/demo.html", `{{yield fieldOpen(id="a", label="b")}}`, true},
		{"后台手工引入 trix 拦截", "internal/templates/admin/demo.html", `<script src="/static/vendor/trix/trix.umd.min.js"></script>`, true},
		{"后台提前启动扩展拦截", "internal/templates/admin/demo.html", `<script :src='assetURL("/static/js/rich-editor/index.js")' defer></script>`, true},
		{"公共部件提前加载扩展拦截", "pkg/view/ui/templates/admin/demo.html", `<script src="/static/js/ui/rich-editor-boot.js"></script>`, true},
		{"后台直引扩展样式拦截", "internal/templates/admin/demo.html", `<link rel="stylesheet" href="/static/css/rich-editor.css">`, true},
		{"后台声明富文本字段放行", "internal/templates/admin/demo.html", `<div data-rich-editor="body"><trix-editor input="content"></trix-editor></div>`, false},
		{"后台 Jet 注释提及 trix 放行", "internal/templates/admin/demo.html", `{* 文档说明 trix.umd.min.js 由 boot 加载 *}`, false},
		{"后台手写 kv-item 拦截", "internal/templates/admin/demo.html", `<dl class="kv"><div class="kv-item"><dt>a</dt><dd>b</dd></div></dl>`, true},
		{"后台原生 dl.kv 搭配 x-data-item 放行", "internal/templates/admin/demo.html", `<dl class="kv kv--compact kv--bordered"><div x-data-item label="a" value="b"></div></dl>`, false},
		{"后台纯单键 placeholder t() 拦截", "internal/templates/admin/demo.html", `<input placeholder="{{ t("k", "兜底") }}">`, true},
		{"工作台纯单键 aria-label t() 拦截", "internal/templates/workbench/demo.html", `<button aria-label="{{t("k", "兜底")}}"></button>`, true},
		{"后台 t:placeholder 放行", "internal/templates/admin/demo.html", `<input t:placeholder="k|兜底">`, false},
		{"条件内静态属性", "internal/templates/admin/demo.html", `<li{{if x}} title="{{t("k", "兜底")}}"{{end}}></li>`, true},
		{"跨行 data 属性", "pkg/builder/components/demo/demo.html", `<div
			data-label-other = '{{ t("k", "文案") }}'></div>`, true},
		{"静态绑定", "cmd/ui-showcase/templates/demo.html", `<input :label='t("k", "文案")'>`, true},
		{"动态取词", "internal/templates/admin/demo.html", `<input :title='t(item.Key, item.Fallback)'>`, false},
		{"换行兜底使用表达式", "internal/templates/admin/demo.html", `<input :data-example='t("k", "一\n二")'>`, false},
		{"换行兜底旧写法", "internal/templates/admin/demo.html", `<input data-example="{{ t("k", "一\n二") }}">`, true},
		{"参数插值", "internal/templates/admin/demo.html", `<input title="{{t("k", "{name}", map("name", name))}}">`, false},
		{"注释中的旧例", "internal/templates/admin/demo.html", `{* <input title="{{t("k", "文案")}}"> *}`, false},
		{"workbench 引入 trix 放行", "internal/templates/workbench/layout.html", `<script src="/static/vendor/trix/trix.umd.min.js"></script>`, false},
		{"x-pagination 放行", "internal/templates/admin/demo.html", `<nav x-pagination :page=".Pagination" path="/admin/x"></nav>`, false},
		{"废弃部件引用拦截", "internal/templates/admin/demo.html", `{{import "../partials/list_tools.html"}}`, true},
		{"x-table 内 empty-row 冗余参数拦截", "internal/templates/admin/demo.html", "<table x-table>\n<tr x-empty-row :cols='3'></tr>\n</table>", true},
		{"普通 table empty-row cols 放行", "internal/templates/admin/demo.html", "<table>\n<tr x-empty-row :cols='3'></tr>\n</table>", false},
		{"未使用 import 拦截", "internal/templates/admin/demo.html", `{{import "../partials/media_field.html"}}<div>ok</div>`, true},
		{"已使用 import 放行", "internal/templates/admin/demo.html", `{{import "../partials/media_field.html"}}{{yield mediaField(field="a")}}`, false},
		{"公共 UI 手写 csrf 拦截", "pkg/view/ui/templates/admin/partials/foo.html", `<input type="hidden" name="csrf_token" value="x">`, true},
		{"csrf_field 自身放行", "pkg/view/ui/templates/admin/partials/csrf_field.html", `<input type="hidden" name="csrf_token" value="x">`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := scanTemplateLegacyViolations(tc.path, tc.src, resolve)
			if tc.wantHit && len(got) == 0 {
				t.Fatalf("期望拦截 %q，但未命中", tc.src)
			}
			if !tc.wantHit && len(got) > 0 {
				t.Fatalf("期望放行 %q，但误报：%v", tc.src, got)
			}
		})
	}
}
