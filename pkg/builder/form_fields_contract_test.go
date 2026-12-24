package builder

import (
	"maps"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"go_wp/pkg/publish"
)

// TestPublishedFormFieldNames 按 HTML 中的 _form 找到本实例的声明，双向核对控件名。
func TestPublishedFormFieldNames(t *testing.T) {
	page := frontendPage(t, `[
		{"id":"contact","type":"core.form","props":{"fields":[
			{"type":"heading","label":"联系信息","name":"intro"},
			{"type":"text","label":"称呼","name":"nickname"},
			{"type":"checkbox","label":"回访","name":"reply","value":"yes"},
			{"type":"radio","label":"时段","name":"period","options":[{"value":"am","label":"上午"},{"value":"pm","label":"下午"}]},
			{"type":"select","label":"选题","name":"topic","options":[{"value":"order","label":"订单"}],"showIfField":"reply","showIfValue":"yes"},
			{"type":"textarea","label":"回访备注","name":"note","showIfField":"reply","showIfValue":"yes"},
			{"type":"hidden","label":"来源","name":"source","value":"contact"}]}},
		{"id":"subscribe","type":"core.form","props":{"fields":[{"type":"text","label":"订阅人","name":"subscriber"}]}}
	]`)
	m := publish.Manifest{SourceType: publish.SourceTypePage, SourceID: "contact-page", CanonicalPath: "/contact", Lang: "zh-CN"}
	p, err := Compile(page, WithComponentSet(frontendComponentSet(t)), WithCompileMode(CompileModePublish), WithProjectID("studio"), WithFormRecorder(m.FormRecorder()))
	if err != nil {
		t.Fatal(err)
	}
	tree, err := html.Parse(strings.NewReader(p.HTML))
	if err != nil {
		t.Fatal(err)
	}
	remaining := map[string]int{"contact": 6, "subscribe": 1}
	if len(m.Forms) != len(remaining) {
		t.Fatalf("应发布两张独立表单，实际声明：%v", m.Forms)
	}
	for form := range tree.Descendants() {
		if form.DataAtom != atom.Form {
			continue
		}
		a := formFieldAttrs(form)
		if a["method"] != "post" || a["action"] != "/api/site/form/submit" || a["data-write-target"] != "this" || a["data-write-swap"] != "outerHTML" {
			t.Fatalf("实际表单未提交到站点收件端点：%v", a)
		}
		head := map[string]string{}
		got := map[string][2]string{}
	controls:
		for n := range form.Descendants() {
			switch n.DataAtom {
			case atom.Input, atom.Select, atom.Textarea, atom.Button:
			default:
				continue
			}
			a := formFieldAttrs(n)
			name := a["name"]
			_, external := a["form"]
			if _, disabled := a["disabled"]; disabled || external || name == "" {
				continue
			}
			switch a["type"] {
			case "button", "reset", "image", "submit":
				continue
			}
			var condition [2]string
			for parent := range n.Ancestors() {
				if parent == form {
					break
				}
				attrs := formFieldAttrs(parent)
				if _, disabled := attrs["disabled"]; parent.DataAtom == atom.Template || (parent.DataAtom == atom.Fieldset && disabled) {
					continue controls
				}
				if field := attrs["data-show-if-field"]; field != "" {
					condition = [2]string{field, attrs["data-show-if-value"]}
				}
			}
			switch name {
			case "project", "page_path", "_form", "_hp":
				if _, duplicate := head[name]; duplicate {
					t.Fatalf("协议字段 %q 重复", name)
				}
				head[name] = a["value"]
			default:
				got[name] = condition // 同一组 radio 的多个选项只占一个提交名。
			}
		}
		decl, ok := m.Forms[head["_form"]]
		if !ok || remaining[decl.Instance] == 0 || head["project"] != "studio" || head["page_path"] != m.CanonicalPath {
			t.Fatalf("渲染表单未定位到独立的发布实例：%v", head)
		}
		t.Run(decl.Instance, func(t *testing.T) {
			want := map[string][2]string{}
			for _, f := range decl.Fields {
				want[f.Name] = [2]string{f.ShowIfField, f.ShowIfValue}
			}
			if len(decl.Fields) != remaining[decl.Instance] || len(want) != len(decl.Fields) || !maps.Equal(got, want) {
				t.Fatalf("控件名/条件与非标题声明不符：HTML %v；声明 %v", got, decl.Fields)
			}
			delete(remaining, decl.Instance)
		})
	}
	if len(remaining) != 0 {
		t.Fatalf("实例未实际对账：%v", remaining)
	}
}

func formFieldAttrs(n *html.Node) map[string]string {
	attrs := make(map[string]string, len(n.Attr))
	for _, a := range n.Attr {
		attrs[a.Key] = a.Val
	}
	return attrs
}
