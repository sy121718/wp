package form

import (
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	jet "go_wp/pkg/view/engine"
	"go_wp/pkg/view/engine/loaders/multi"
	"golang.org/x/net/html"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
	jetpkg "go_wp/pkg/view/jet"
	"go_wp/pkg/view/ui"
)

func textField(name string) FormField {
	return FormField{Type: FieldText, Label: "文本", Name: name}
}

func opts(pairs ...string) []FormOption {
	out := make([]FormOption, 0, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, FormOption{Value: pairs[i], Label: pairs[i+1]})
	}
	return out
}

func TestValidateExtra(t *testing.T) {
	tests := []struct {
		name    string
		props   *Props
		wantErr bool
	}{
		{"单 text 字段合法", &Props{Fields: []FormField{textField("username")}}, false},
		{"email 字段合法", &Props{Fields: []FormField{{Type: FieldEmail, Label: "邮箱", Name: "email", Placeholder: "you@example.com"}}}, false},
		{"textarea 字段合法", &Props{Fields: []FormField{{Type: FieldTextarea, Label: "留言", Name: "message"}}}, false},
		{"checkbox 字段合法", &Props{Fields: []FormField{{Type: FieldCheckbox, Label: "同意条款", Name: "agree", Required: true}}}, false},
		{"radio 带选项合法", &Props{Fields: []FormField{{Type: FieldRadio, Label: "尺寸", Name: "size", Options: opts("s", "小", "l", "大")}}}, false},
		{"number 带 min/max 合法", &Props{Fields: []FormField{{Type: FieldNumber, Label: "数量", Name: "qty", Min: "1", Max: "9"}}}, false},
		{"date 带区间合法", &Props{Fields: []FormField{{Type: FieldDate, Label: "日期", Name: "day", Min: "2026-01-01", Max: "2026-12-31"}}}, false},
		{"tel 带 pattern 合法", &Props{Fields: []FormField{{Type: FieldTel, Label: "电话", Name: "tel", Pattern: "[0-9]{3,11}"}}}, false},
		{"url 字段合法", &Props{Fields: []FormField{{Type: FieldURL, Label: "主页", Name: "site"}}}, false},
		{"range 字段合法", &Props{Fields: []FormField{{Type: FieldRange, Label: "预算", Name: "budget"}}}, false},
		{"hidden 带默认值合法", &Props{Fields: []FormField{{Type: FieldHidden, Label: "来源", Name: "from", Value: "landing"}}}, false},
		{"heading 分组标题合法", &Props{Fields: []FormField{{Type: FieldHeading, Label: "选填内容"}, textField("a")}}, false},
		{"select 带选项合法", &Props{Fields: []FormField{{Type: FieldSelect, Label: "城市", Name: "city", Options: opts("bj", "北京", "sh", "上海")}}}, false},
		{"show-if 引用兄弟字段合法", &Props{Fields: []FormField{
			{Type: FieldSelect, Label: "方式", Name: "channel", Options: opts("phone", "电话")},
			{Type: FieldTel, Label: "电话", Name: "phone", ShowIfField: "channel", ShowIfValue: "phone"},
		}}, false},
		{"空字段列表拒绝", &Props{}, true},
		{"非法字段类型拒绝", &Props{Fields: []FormField{{Type: "file", Label: "上传", Name: "up"}}}, true},
		{"空标签拒绝", &Props{Fields: []FormField{{Type: FieldText, Label: "", Name: "a"}}}, true},
		{"标签超长拒绝", &Props{Fields: []FormField{{Type: FieldText, Label: strings.Repeat("字", 101), Name: "a"}}}, true},
		{"空 name 拒绝", &Props{Fields: []FormField{{Type: FieldText, Label: "文本", Name: ""}}}, true},
		{"数字开头 name 拒绝", &Props{Fields: []FormField{{Type: FieldText, Label: "文本", Name: "1abc"}}}, true},
		{"特殊字符 name 拒绝", &Props{Fields: []FormField{{Type: FieldText, Label: "文本", Name: "a-b"}}}, true},
		{"name 超长拒绝", &Props{Fields: []FormField{{Type: FieldText, Label: "文本", Name: "a" + strings.Repeat("b", 50)}}}, true},
		{"name 重复拒绝", &Props{Fields: []FormField{textField("dup"), textField("dup")}}, true},
		{"工程定位键不能做字段", &Props{Fields: []FormField{textField("project")}}, true},
		{"页面定位键不能做字段", &Props{Fields: []FormField{textField("page_path")}}, true},
		{"实例契约键不能做字段", &Props{Fields: []FormField{textField("_form")}}, true},
		{"占位提示超长拒绝", &Props{Fields: []FormField{{Type: FieldText, Label: "文本", Name: "a", Placeholder: strings.Repeat("字", 201)}}}, true},
		{"select 无选项拒绝", &Props{Fields: []FormField{{Type: FieldSelect, Label: "城市", Name: "city"}}}, true},
		{"radio 无选项拒绝", &Props{Fields: []FormField{{Type: FieldRadio, Label: "尺寸", Name: "size"}}}, true},
		{"select 选项超量拒绝", &Props{Fields: []FormField{{Type: FieldSelect, Label: "城市", Name: "city", Options: repeatOptions("选", 21)}}}, true},
		{"select 选项超长拒绝", &Props{Fields: []FormField{{Type: FieldSelect, Label: "城市", Name: "city", Options: []FormOption{{Value: strings.Repeat("字", 101), Label: "x"}}}}}, true},
		{"select 选项缺提交值拒绝", &Props{Fields: []FormField{{Type: FieldSelect, Label: "城市", Name: "city", Options: []FormOption{{Value: "", Label: "北京"}}}}}, true},
		{"字段数量超上限拒绝", &Props{Fields: repeatFields(21)}, true},
		{"number min 大于 max 拒绝", &Props{Fields: []FormField{{Type: FieldNumber, Label: "数量", Name: "qty", Min: "9", Max: "1"}}}, true},
		{"minLength 大于 maxLength 拒绝", &Props{Fields: []FormField{{Type: FieldText, Label: "文本", Name: "a", MinLength: 10, MaxLength: 5}}}, true},
		{"maxLength 超上限拒绝", &Props{Fields: []FormField{{Type: FieldText, Label: "文本", Name: "a", MaxLength: 2001}}}, true},
		{"非法 pattern 拒绝", &Props{Fields: []FormField{{Type: FieldText, Label: "文本", Name: "a", Pattern: "("}}}, true},
		{"hidden 无默认值拒绝", &Props{Fields: []FormField{{Type: FieldHidden, Label: "来源", Name: "from"}}}, true},
		{"show-if 引用不存在字段拒绝", &Props{Fields: []FormField{textField("a"), {Type: FieldTel, Label: "电话", Name: "tel", ShowIfField: "missing", ShowIfValue: "x"}}}, true},
		{"show-if 自引用拒绝", &Props{Fields: []FormField{{Type: FieldTel, Label: "电话", Name: "tel", ShowIfField: "tel", ShowIfValue: "x"}}}, true},
		{"show-if 成环拒绝", &Props{Fields: []FormField{
			{Type: FieldText, Label: "A", Name: "fa", ShowIfField: "fb", ShowIfValue: "x"},
			{Type: FieldText, Label: "B", Name: "fb", ShowIfField: "fa", ShowIfValue: "x"},
		}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateExtra(tt.props, "f1")
			if (err != nil) != tt.wantErr {
				t.Fatalf("validateExtra(%+v) err=%v, wantErr=%v", tt.props, err, tt.wantErr)
			}
		})
	}
}

func repeatOptions(value string, n int) []FormOption {
	out := make([]FormOption, n)
	for i := range out {
		out[i] = FormOption{Value: value, Label: value}
	}
	return out
}

func repeatFields(n int) []FormField {
	out := make([]FormField, n)
	for i := range out {
		out[i] = FormField{Type: FieldText, Label: "文本", Name: "f" + strings.Repeat("a", 1)}
	}
	return out
}

func TestBuildView(t *testing.T) {
	p := &Props{
		Fields: []FormField{
			{Type: FieldText, Label: "姓名", Name: "name", Placeholder: "请输入", Required: true},
			{Type: FieldSelect, Label: "城市", Name: "city", Options: opts("bj", "北京", "sh", "上海")},
		},
	}
	v := BuildView(p, "f1", "/contact", "pj-1")
	if v.FormID != "f1" || v.PagePath != "/contact" || v.ProjectID != "pj-1" {
		t.Fatalf("表单身份与来源透传失败: %+v", v)
	}
	if v.SubmitLabel != "" || !v.SubmitDefault {
		t.Fatalf("缺省提交文案应走模板词条，got label=%q default=%v", v.SubmitLabel, v.SubmitDefault)
	}
	if len(v.Fields) != 2 {
		t.Fatalf("字段数量 = %d, 期望 2", len(v.Fields))
	}
	if v.Fields[0].Name != "name" || !v.Fields[0].Required || v.Fields[0].Placeholder != "请输入" {
		t.Fatalf("字段 0 映射错误: %+v", v.Fields[0])
	}
	if len(v.Fields[1].Options) != 2 || v.Fields[1].Options[0].Value != "bj" || v.Fields[1].Options[0].Label != "北京" {
		t.Fatalf("字段 1 选项映射错误: %+v", v.Fields[1])
	}

	// 显式提交文案原样透传（ApplyI18n 不覆盖用户值）。
	p2 := &Props{Fields: []FormField{textField("a")}, SubmitLabel: "发送"}
	v2 := BuildView(p2, "f1", "", "")
	if v2.SubmitLabel != "发送" || v2.SubmitDefault {
		t.Fatalf("显式 submitLabel 透传失败: %+v", v2)
	}
}

func TestPreDecodeLegacyOptions(t *testing.T) {
	// 旧文档纯字符串 options → {value,label} 对象数组，发生在 Unmarshal 之前。
	raw := json.RawMessage(`{"fields":[{"type":"select","label":"城市","name":"city","options":["北京","上海"]}]}`)
	p, err := core.DecodeProps[Props](raw)
	if err != nil {
		t.Fatalf("旧 options 归一应成功: %v", err)
	}
	if len(p.Fields) != 1 || len(p.Fields[0].Options) != 2 {
		t.Fatalf("旧 options 归一后字段/选项数量错误: %+v", p)
	}
	if p.Fields[0].Options[0].Value != "北京" || p.Fields[0].Options[0].Label != "北京" {
		t.Fatalf("旧纯字符串应转为 value=label: %+v", p.Fields[0].Options[0])
	}
	if err := validateExtra(&p, "f1"); err != nil {
		t.Fatalf("归一后的 props 应通过校验: %v", err)
	}

	// 新对象形态不被改写。
	rawNew := json.RawMessage(`{"fields":[{"type":"select","label":"城市","name":"city","options":[{"value":"bj","label":"北京"}]}]}`)
	p2, err := core.DecodeProps[Props](rawNew)
	if err != nil {
		t.Fatalf("新形态解码失败: %v", err)
	}
	if p2.Fields[0].Options[0].Value != "bj" {
		t.Fatalf("新形态应原样保留: %+v", p2.Fields[0].Options[0])
	}

	// 旧 action/method 键静默忽略（已退役字段不报错）。
	rawOld := json.RawMessage(`{"method":"get","action":"/x","fields":[{"type":"text","label":"词","name":"q"}]}`)
	p3, err := core.DecodeProps[Props](rawOld)
	if err != nil {
		t.Fatalf("退役键应静默忽略: %v", err)
	}
	if err := validateExtra(&p3, "f1"); err != nil {
		t.Fatalf("退役键不影响校验: %v", err)
	}
}

func TestDeclareFeatures(t *testing.T) {
	plain := textField("name")
	choice := FormField{Type: FieldSelect}
	conditional := FormField{Type: FieldText, ShowIfField: "name"}
	both := FormField{Type: FieldSelect, ShowIfField: "name"}
	base := []string{"data-write", "data-write-session", "data-site-read", "data-site-view", "data-requires-js", "data-write-status", "data-write-target", "data-write-swap"}
	for _, tc := range []struct {
		name   string
		fields []FormField
		want   []string
	}{
		{"无增强", []FormField{plain}, nil},
		{"仅选择", []FormField{choice}, []string{"data-ui-select"}},
		{"仅条件", []FormField{conditional}, []string{"data-show-if-field"}},
		{"选择在前", []FormField{choice, conditional}, []string{"data-ui-select", "data-show-if-field"}},
		{"条件在前", []FormField{conditional, choice}, []string{"data-ui-select", "data-show-if-field"}},
		{"同字段及重复能力", []FormField{both, choice, both}, []string{"data-ui-select", "data-show-if-field"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			attrs, _ := (View{Fields: tc.fields}).DeclareFeatures()
			if want := slices.Concat(base, tc.want); !slices.Equal(attrs, want) {
				t.Fatalf("登记属性 = %v，期望 %v", attrs, want)
			}
		})
	}
}

func TestCompileCSS(t *testing.T) {
	p := &Props{Fields: []FormField{textField("a")}}
	b1 := &core.CSSBuckets{}
	compileCSS("f1", p, b1)
	css1 := b1.String()

	b2 := &core.CSSBuckets{}
	compileCSS("f1", p, b2)
	if b2.String() != css1 {
		t.Fatalf("compileCSS 非确定性输出:\n--- 首次 ---\n%s\n--- 二次 ---\n%s", css1, b2.String())
	}

	wants := []string{
		"flex-direction: column",
		"gap: var(--sky-space-7, 16px)",
		".sky-form-field",
		"border: var(--sky-border-width, 1px) solid var(--sky-c-border-strong, #d1d5db)",
		"border-radius: var(--sky-radius-md, 6px)",
		".sky-form-submit",
		"background: var(--sky-btn-bg, var(--sky-c-primary, #2563eb))",
		"textarea",
		"select",
		"resize: vertical",
		".sky-form-check",
	}
	for _, want := range wants {
		if !strings.Contains(css1, want) {
			t.Errorf("CSS 缺少 %q\n%s", want, css1)
		}
	}
}

type renderCtx struct {
	Classes string
	NodeID  string
	V       View
}

func TestFormTemplateRender(t *testing.T) {
	const content = `咨询 "甲" & <乙>`
	const checkboxValue = "phone \"甲\" &amp;\n<乙>"
	p := &Props{
		SubmitLabel: "提交表单",
		Fields: []FormField{
			{Type: FieldHeading, Label: "联系信息"},
			{Type: FieldText, Label: "姓名 & <称呼>", Name: "name", Placeholder: "请输入姓名", Required: true, MaxLength: 50},
			{Type: FieldEmail, Label: "邮箱", Name: "email", Placeholder: "you@example.com"},
			{Type: FieldTextarea, Label: "留言", Name: "message", Placeholder: content, Value: content, MinLength: 2, MaxLength: 80},
			{Type: FieldSelect, Label: "城市", Name: "city", Value: content, Options: opts("bj", "北京", "sh", "上海 & 广州", content, content)},
			{Type: FieldRadio, Label: "尺寸", Name: "size", Value: "s", Required: true, Options: opts("s", "小", "l", "大")},
			{Type: FieldCheckbox, Label: "同意 <条款> & 隐私", Name: "agree", Required: true},
			{Type: FieldCheckbox, Label: content, Name: "callback", Value: checkboxValue},
			{Type: FieldHidden, Label: "来源", Name: "from", Value: "landing"},
			{Type: FieldTel, Label: "电话", Name: "phone", Pattern: "[0-9]+", ShowIfField: "size", ShowIfValue: "l"},
			{Type: FieldNumber, Label: "数量", Name: "qty", Value: "3", Min: "1", Max: "9"},
		},
	}
	view := BuildView(p, "f1", "/contact", "pj-1")

	src, ok := core.OwnedTemplate("form")
	if !ok {
		t.Fatal("form 模板未注册")
	}
	// 组件的控件结构必须能由原生 Jet 渲染，不依赖应用专用全局函数。
	loader, err := jetpkg.NewComponentLoader(fstest.MapFS{"form.html": {Data: []byte(src)}})
	if err != nil {
		t.Fatal(err)
	}
	// 仅标记公共 checkbox 的标签，避免宿主退回手写同形 HTML 后测试仍通过。
	const checkboxTemplate = "ui/checkbox.html"
	checkbox, err := fs.ReadFile(ui.TemplatesFS(), checkboxTemplate)
	if err != nil {
		t.Fatal(err)
	}
	probe := jet.NewInMemLoader()
	probe.Set(checkboxTemplate, strings.Replace(string(checkbox), "<label ", "<label data-shared-checkbox ", 1))
	tpl, err := jet.NewSet(multi.NewLoader(probe, loader)).GetTemplate("form.html")
	if err != nil {
		t.Fatalf("GetTemplate(form): %v", err)
	}
	var buf strings.Builder
	vars := jet.VarMap{}
	vars.Set("t", func(_, fallback string) string { return fallback })
	if err := tpl.Execute(&buf, vars, renderCtx{Classes: "sky-c-f1", NodeID: "f1", V: view}); err != nil {
		t.Fatalf("渲染 form 模板失败: %v", err)
	}
	got := buf.String()

	wants := []string{
		`<form class="sky-c-f1" method="post" action="/api/site/form/submit" data-write data-write-session="visitor" data-site-read="/api/site/user/session" data-site-view="visitorSession" data-write-target="this" data-write-swap="outerHTML">`,
		`<input type="hidden" name="page_path" value="/contact">`,
		`<input type="hidden" name="project" value="pj-1">`,
		`<div class="sky-form-field sky-form-heading" role="heading" aria-level="3">联系信息</div>`,

		`<label for="sky-form-f1-name">姓名 &amp; &lt;称呼&gt;</label>`,
		`<input id="sky-form-f1-name" class="form-input" type="text" name="name" placeholder="请输入姓名" maxlength="50" required>`,
		`<input id="sky-form-f1-email" class="form-input" type="email" name="email" placeholder="you@example.com">`,
		`minlength="2" maxlength="80">`,

		`<select data-ui-select id="sky-form-f1-city" name="city" class="form-select">`,
		`<option value="bj">北京</option>`,
		`<option value="sh">上海 &amp; 广州</option>`,

		`<span class="sky-form-group-label">尺寸</span>`,
		`<span class="sky-form-radios" role="radiogroup" aria-label="尺寸">`,
		`<input type="radio" name="size" value="s" checked required>`,
		`<input type="radio" name="size" value="l" required>`,

		`<input type="hidden" name="from" value="landing">`,

		`<div class="sky-form-field" data-show-if-field="size" data-show-if-value="l">`,
		`<input id="sky-form-f1-phone" class="form-input" type="tel" name="phone" pattern="[0-9]+">`,
		`<input id="sky-form-f1-qty" class="form-input" type="number" name="qty" value="3" min="1" max="9">`,

		`<p data-write-status role="status" aria-live="polite" hidden></p>`,
		`<button type="submit" class="sky-form-submit btn btn-primary" data-requires-js disabled>提交表单</button>`,
		`</form>`,
	}
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("渲染输出缺少 %q\n%s", want, got)
		}
	}

	tree, err := html.Parse(strings.NewReader(got))
	if err != nil {
		t.Fatal(err)
	}
	// 以 HTML 解析后的父子关系为准，不能靠标签的文本顺序判断字段边界。
	var textareaOK, optionOK, defaultCheckboxOK, customCheckboxOK bool
	for n := range tree.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if n.Data == "textarea" && n.FirstChild != nil {
			textareaOK = n.FirstChild.Data == content && slices.Contains(n.Attr, html.Attribute{Key: "placeholder", Val: content})
		}
		if n.Data == "option" && slices.Contains(n.Attr, html.Attribute{Key: "selected"}) && n.FirstChild != nil {
			optionOK = n.FirstChild.Data == content && slices.Contains(n.Attr, html.Attribute{Key: "value", Val: content})
		}
		if n.Data == "input" && slices.Contains(n.Attr, html.Attribute{Key: "type", Val: "checkbox"}) {
			if n.Parent.Data != "label" || !slices.Contains(n.Parent.Attr, html.Attribute{Key: "data-shared-checkbox"}) ||
				!slices.Contains(n.Parent.Attr, html.Attribute{Key: "class", Val: "sky-form-check checkbox"}) {
				t.Error("checkbox 应由公共模板生成，并由站点原有样式的 label 包裹")
			}
			switch {
			case slices.Contains(n.Attr, html.Attribute{Key: "name", Val: "agree"}):
				defaultCheckboxOK = slices.Contains(n.Attr, html.Attribute{Key: "required"}) &&
					!slices.ContainsFunc(n.Attr, func(a html.Attribute) bool { return a.Key == "value" })
			case slices.Contains(n.Attr, html.Attribute{Key: "name", Val: "callback"}):
				customCheckboxOK = slices.Contains(n.Attr, html.Attribute{Key: "value", Val: checkboxValue}) &&
					n.NextSibling != nil && n.NextSibling.Type == html.TextNode && strings.TrimSpace(n.NextSibling.Data) == content
			}
		}
		if n.Data == "div" || n.Data == "p" || n.Data == "button" || n.Data == "noscript" {
			if n.Parent.Data != "form" {
				t.Errorf("%s 应直接属于表单，却位于 %s 内", n.Data, n.Parent.Data)
			}
		}
		if n.Data == "label" {
			for _, a := range n.Attr {
				if a.Key != "for" {
					continue
				}
				found := false
				for sibling := range n.Parent.ChildNodes() {
					found = found || slices.Contains(sibling.Attr, html.Attribute{Key: "id", Val: a.Val})
				}
				if !found {
					t.Errorf("label for=%q 在本字段内找不到控件", a.Val)
				}
			}
		}
	}

	if !defaultCheckboxOK || !customCheckboxOK {
		t.Errorf("checkbox 应区分省略值与作者原值，并保留必填和标签：缺省=%t 自定义=%t", defaultCheckboxOK, customCheckboxOK)
	}
	if !textareaOK || !optionOK {
		t.Fatalf("文本、属性与选项默认值应在解析后还原创作内容：textarea=%t option=%t", textareaOK, optionOK)
	}
	for _, bad := range []string{`<称呼>`, `<条款>`, "上海 & 广州", `<乙>`} {
		if strings.Contains(got, bad) {
			t.Errorf("渲染输出含未转义内容 %q\n%s", bad, got)
		}
	}
}
