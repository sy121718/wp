package templates

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"go_wp/pkg/view/jet"
)

// 单独检查完整的简单外壳。复合标签、动态行容器和多行表头保留原生结构。
func TestTemplatesUseDeclarativeControls(t *testing.T) {
	rules := map[string]*regexp.Regexp{
		"分组折叠请用原生 details 和 summary":     regexp.MustCompile(`(?i)\sdata-toggle-target\s*=`),
		"组件参数请用具名块或原生指令":                 regexp.MustCompile(`\{\{\s*include\s+["'][^"']+["']\s+map\s*\(`),
		"选项相等判断请放到 select 的 :value":      regexp.MustCompile(`<option\b[^>]*\s:selected\s*=\s*['"]\s*(?:\w+\.)*\w+\s*==\s*["'][^'"]+["']\s*["']`),
		"单个复选字段请用 x-field type=checkbox": regexp.MustCompile(`<div class="form-field(?: form-field--wide)?">\s*<label class="checkbox">\s*<input [^>]*type="checkbox"[^>]*>[^<]+</label>\s*(?:<p class="hint"[^>]*>[^<]*</p>\s*)?</div>`),
		"简单表格请用 x-table":                 regexp.MustCompile(`<div class="table-wrap(?: table-scroll)?"(?: tabindex="0")?>\s*<table class="data-table(?: data-table-wide)?">\s*<thead>\s*<tr>\s*(?:<th(?: t="[^"]+")?>[^<]+</th>\s*)+</tr>\s*</thead>\s*<tbody>`),
	}
	for _, root := range []string{"admin", "site", "workbench", "../../cmd/ui-showcase/templates", "../../pkg/view/ui/templates", "../../pkg/builder/editor/templates"} {
		files := os.DirFS(root)
		err := fs.WalkDir(files, ".", func(name string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() || !strings.HasSuffix(name, ".html") {
				return nil
			}
			raw, err := fs.ReadFile(files, name)
			if err != nil {
				return err
			}
			src := optionalComment.ReplaceAllString(string(raw), "")
			for advice, rule := range rules {
				if found := rule.FindString(src); found != "" {
					t.Errorf("%s/%s %s，发现 %s", root, name, advice, found)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

var (
	controlMarker = regexp.MustCompile(`(?i)\bdata-(?:first-url|customer-pick|panel-preview|user-menu(?:-toggle|-pop)?|view-input|default-price-(?:input|switch)|sku-candidates|sku-input|counter-(?:out|template)|product-preview(?:-form|-frame)?)\b`)
	inlineHandler = regexp.MustCompile(`(?i)\son(?:click|submit|input|change|keydown|load|error)\s*=`)
	formOpenTag   = regexp.MustCompile(`(?is)<form\b(?:[^"'>]|"[^"]*"|'[^']*')*>`)
	defaultTarget = regexp.MustCompile(`\sdata-write-target\s*=\s*(?:"result"|'result')`)
	defaultSwap   = regexp.MustCompile(`\sdata-write-swap\s*=\s*(?:"innerHTML"|'innerHTML')`)
	writesMarkup  = regexp.MustCompile(`(?:setAttribute\(\s*['"]data-write-(?:target|swap)['"]|\.dataset\.write(?:Target|Swap)\s*=[^=]|\.innerHTML\s*=\s*['"]\s*<form\b[^>]*\sdata-write\b)`)
)

func TestDeclarativeControlsStayInTemplates(t *testing.T) {
	for _, dir := range []string{".", "../builder", "../../pkg/view/ui", "../../pkg/builder", "../../cmd/ui-showcase/templates", "../../cmd/builder"} {
		err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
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
			if (ext != ".html" && ext != ".ts") || strings.HasSuffix(path, ".d.ts") {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			src := string(data)
			if ext == ".html" {
				src = stripJetComments(src)
			}
			if match := controlMarker.FindString(src); match != "" {
				t.Errorf("%s 仍引用已退役控件 %s", path, match)
			}
			if ext == ".ts" {
				if match := writesMarkup.FindString(src); match != "" {
					t.Errorf("%s 请由 Jet 声明原生写表单和目标 %s", path, match)
				}
				return nil
			}
			if match := inlineHandler.FindString(src); match != "" {
				t.Errorf("%s 使用内联事件 %s，请复用原生控件或共享交互", path, match)
			}
			if strings.HasPrefix(path, "admin/") || strings.HasPrefix(path, "workbench/") || strings.HasPrefix(path, "../../pkg/view/ui/templates/admin/") {
				for _, tag := range formOpenTag.FindAllString(src, -1) {
					if defaultTarget.MatchString(tag) && defaultSwap.MatchString(tag) {
						t.Errorf("%s 默认表单目标和交换方式由 Jet 补齐 %s", path, tag)
					}
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	// 即使没有模板引用，退役资产也不能再进入懒加载表或回到源目录。
	lazy := sourceTextOf(t, "js/ui/admin-lazy.js")
	for _, name := range []string{"product-create-form", "ui/analytics-view", "ui/menu-parent", "ui/workbench_lang", "ui/product-preview", "ui/navigation-preview", "ui/customer_pick"} {
		if _, err := os.Stat("src/js/" + name + ".ts"); !os.IsNotExist(err) || strings.Contains(lazy, "/js/"+name+".js") {
			t.Errorf("%s 请改用公共控件或原生链接", name)
		}
	}
}

func TestDeclarativeControlProbes(t *testing.T) {
	if !inlineHandler.MatchString(`<form onsubmit="return false">`) || !controlMarker.MatchString(`[data-view-input]`) || !writesMarkup.MatchString(`form.setAttribute("data-write-target", "result")`) {
		t.Fatal("没有识别旧交互接线")
	}
	src := `<form x-if="len(.Rows) > 1" data-write action="/save" method="post"><div data-write-result></div></form>`
	if len(formOpenTag.FindAllString(src, -1)) != 1 || !strings.Contains(formOpenTag.FindString(src), "data-write") {
		t.Fatal("表单检查被条件内的大于号截断")
	}
	out, err := jet.ExpandAdminSugar("defaults.html", src)
	if err != nil || !defaultTarget.MatchString(out) || !defaultSwap.MatchString(out) {
		t.Fatalf("编译后缺少默认目标 %s %v", out, err)
	}
}
