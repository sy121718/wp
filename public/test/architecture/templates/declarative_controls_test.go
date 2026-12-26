package templates

import (
	"io/fs"
	"os"
	"regexp"
	"strings"
	"testing"
)

// 单独检查完整的简单外壳。复合标签、动态行容器和多行表头保留原生结构。
func TestTemplatesUseDeclarativeControls(t *testing.T) {
	rules := map[string]*regexp.Regexp{
		"组件参数请用具名块或原生指令":            regexp.MustCompile(`\{\{\s*include\s+["'][^"']+["']\s+map\s*\(`),
		"选项相等判断请放到 select 的 :value": regexp.MustCompile(`<option\b[^>]*\s:selected\s*=\s*['"]\s*(?:\w+\.)*\w+\s*==\s*["'][^'"]+["']\s*["']`),
		"单个复选字段请用 x-checkbox-field": regexp.MustCompile(`<div class="form-field(?: form-field--wide)?">\s*<label class="checkbox">\s*<input [^>]*type="checkbox"[^>]*>[^<]+</label>\s*(?:<p class="hint"[^>]*>[^<]*</p>\s*)?</div>`),
		"简单表格请用 x-table":            regexp.MustCompile(`<div class="table-wrap(?: table-scroll)?"(?: tabindex="0")?>\s*<table class="data-table(?: data-table-wide)?">\s*<thead>\s*<tr>\s*(?:<th(?: t="[^"]+")?>[^<]+</th>\s*)+</tr>\s*</thead>\s*<tbody>`),
	}
	for _, root := range []string{"admin", "site", "workbench", "../../cmd/ui-showcase/templates", "../../pkg/view/ui/templates", "../../pkg/builder/editor/templates"} {
		files := os.DirFS(root)
		err := fs.WalkDir(files, ".", func(name string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() || (!strings.HasSuffix(name, ".html") && !strings.HasSuffix(name, ".jet")) {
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
