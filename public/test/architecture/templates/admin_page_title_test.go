package templates

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestAdminPagesDoNotRepeatHeadingInBody(t *testing.T) {
	commentRe := regexp.MustCompile(`(?s)\{\*.*?\*\}`)
	extendsRe := regexp.MustCompile(`extends\s+"[^"]*layout\.html"`)
	h1Re := regexp.MustCompile(`<h1[\s>]`)
	checked := 0
	err := filepath.WalkDir("admin", func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".html") {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		src := commentRe.ReplaceAllString(string(raw), "")
		if !extendsRe.MatchString(src) {
			return nil
		}
		checked++
		for _, forbidden := range []string{"page_title.html", "page-head-main", "page-title-row"} {
			if strings.Contains(src, forbidden) {
				t.Errorf("%s 正文不得再包含重复页头标记 %q（标题统一由顶栏 .topbar-title 提供）", path, forbidden)
			}
		}
		if h1Re.MatchString(src) {
			t.Errorf("%s 正文不得再出现 <h1>（全页唯一 <h1> 归 layout.html 的 .topbar-title）", path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("扫描 admin 模板失败: %v", err)
	}
	if checked == 0 {
		t.Fatal("未扫描到任何继承 layout.html 的后台整页模板")
	}
}

// readTemplateSource 读模板原文。标题顺序这类约束必须看源文件，
// 渲染后的 HTML 看不出 block 摆在哪个 import 前面。
func readTemplateSource(name string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(".", name))
	if err != nil {
		return "", err
	}
	return string(raw), nil
}
