package builder

import (
	"reflect"
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
	"go_wp/pkg/publish"
)

// 同一块两次展开的表单必须分开；从真实 HTML 和 Manifest 双向对账，不能从源 AST 推断。
func TestPublishedFormContractMatchesRenderedBlockInstances(t *testing.T) {
	block := frontendPage(t, `[{"id":"contact","type":"core.form","props":{"fields":[{"type":"heading","label":"标题"},{"type":"select","label":"选题","name":"topic","required":true,"options":[{"value":"order","label":"订单"}]}]}}]`)
	page := frontendPage(t, `[{"id":"first","type":"core.globalref","props":{"blockId":"shared"}},{"id":"second","type":"core.globalref","props":{"blockId":"shared"}}]`)
	set := frontendComponentSet(t)
	build := func(mode CompileMode, project, source, lang, path string) (*publish.Manifest, string) {
		t.Helper()
		m := &publish.Manifest{SourceType: publish.SourceTypePage, SourceID: source, Lang: lang, CanonicalPath: path}
		p, err := Compile(page, WithCompileMode(mode), WithProjectID(project), WithLanguage(lang), WithCurrentPath("/navigation"), WithBlockResolver(&mockBlockResolver{roots: map[string][]*core.Node{"shared": block.Root}}), WithComponentSet(set), WithFormRecorder(m.FormRecorder()))
		if err != nil {
			t.Fatal(err)
		}
		return m, p.HTML
	}
	m, html := build(CompileModePublish, "project", "page", "en-US", "/en/contact")
	if len(m.Forms) != 2 || strings.Count(html, `name="_form"`) != 2 || strings.Count(html, `name="page_path" value="/en/contact"`) != 2 {
		t.Fatalf("契约或实际 URL 未随表单输出: %+v %s", m.Forms, html)
	}
	ids := map[string]bool{}
	for key, f := range m.Forms {
		if strings.Count(html, `name="_form" value="`+key+`"`) != 1 || len(f.Fields) != 1 || !reflect.DeepEqual(f.Fields[0], publish.FormField{Name: "topic", Required: true, Options: []string{"order"}}) {
			t.Fatalf("渲染字段与契约不一致: %q %+v", key, f)
		}
		ids[f.Instance] = true
	}
	if !ids["first-b-contact"] || !ids["second-b-contact"] {
		t.Fatalf("未使用展开实例 ID: %+v", ids)
	}
	second, again := build(CompileModePublish, "project", "page", "en-US", "/en/contact")
	if html != again || !reflect.DeepEqual(m.Forms, second.Forms) {
		t.Fatal("同一输入应生成相同 HTML 及契约")
	}
	for _, scope := range [][4]string{{"another", "page", "en-US", "/en/contact"}, {"project", "another", "en-US", "/en/contact"}, {"project", "page", "en-GB", "/en/contact"}, {"project", "page", "en-US", "/contact"}} {
		other, _ := build(CompileModePublish, scope[0], scope[1], scope[2], scope[3])
		for k := range m.Forms {
			if _, ok := other.Forms[k]; ok {
				t.Fatalf("跨作用域复用了契约 %s", k)
			}
		}
	}
	preview, phtml := build(CompileModePreview, "project", "page", "en-US", "/en/contact")
	if len(preview.Forms) != 0 {
		t.Fatal("预览不得签发表单契约")
	}
	for key := range m.Forms {
		if strings.Contains(phtml, key) {
			t.Fatal("预览不得携带线上契约")
		}
	}
}
