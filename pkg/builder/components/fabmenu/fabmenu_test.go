package fabmenu

import (
	"strings"
	"testing"
	"testing/fstest"

	jet "go_wp/pkg/view/engine"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
	jetpkg "go_wp/pkg/view/jet"
)

func parseProps(t *testing.T, raw string) *Props {
	t.Helper()
	var p Props
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	return &p
}

func TestValidateEmpty(t *testing.T) {
	c := &Component{}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{}`)}, map[string]bool{}); err == nil {
		t.Fatal("缺内容应报未完成")
	}
}

func TestCompileCSS(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("x", parseProps(t, `{"position":"tl"}`), &b)
	css := b.String()
	for _, want := range []string{".sky-c-x", "left: 24px;", "top: 24px;", "top: calc(100% + 10px);", "align-items: flex-start;", ".sky-fab-qr::backdrop", "width: min(calc(100vw - 32px), 276px);", "transform: scale(.96);"} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少 %q: %s", want, css)
		}
	}
}

func TestValidateUnsafeLink(t *testing.T) {
	c := &Component{}
	node := &core.Node{ID: "n1", Type: Type, Props: []byte(`{"actions":[{"label":"x","url":"javascript:1"}]}`)}
	if err := c.Validate(node, map[string]bool{}); err == nil {
		t.Fatal("危险链接应报错")
	}
}

func TestBuildViewPosition(t *testing.T) {
	v := BuildView(parseProps(t, `{"actions":[{"label":"a"}]}`))
	if v.MainLabel != "快捷入口" {
		t.Errorf("缺主标签应兜底，实际 %q", v.MainLabel)
	}
}

func TestBuildViewActionKinds(t *testing.T) {
	v := BuildView(parseProps(t, `{"actions":[
		{"label":"a","kind":"link","url":"/x"},
		{"label":"b","kind":"call","phone":"400-000-0000"},
		{"label":"c","kind":"email","email":"hi@example.com"},
		{"label":"d","kind":"qr","image":"/static/img/qr.png"},
		{"label":"e","kind":"top"}]}`))
	if len(v.Actions) != 5 {
		t.Fatalf("动作数 = %d", len(v.Actions))
	}
	if !v.Actions[0].IsLink || v.Actions[0].Href != "/x" {
		t.Errorf("link 动作: %+v", v.Actions[0])
	}
	if !v.Actions[1].IsCall || v.Actions[1].Href != "tel:4000000000" {
		t.Errorf("call 动作: %+v", v.Actions[1])
	}
	if !v.Actions[2].IsEmail || v.Actions[2].Href != "mailto:hi@example.com" {
		t.Errorf("email 动作: %+v", v.Actions[2])
	}
	if !v.Actions[3].IsQR || v.Actions[3].Image != "/static/img/qr.png" {
		t.Errorf("qr 动作: %+v", v.Actions[3])
	}
	if !v.Actions[4].IsTop {
		t.Errorf("top 动作: %+v", v.Actions[4])
	}
	attrs, _ := v.DeclareFeatures()
	if len(attrs) != 1 || attrs[0] != "data-fab-menu" {
		t.Errorf("应登记 data-fab-menu 特征: %v", attrs)
	}
}

func TestValidateActionTargets(t *testing.T) {
	c := &Component{}
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{"链接缺目标", `{"actions":[{"label":"a","kind":"link"}]}`, "没填链接"},
		{"链接协议非法", `{"actions":[{"label":"a","kind":"link","url":"javascript:1"}]}`, "危险协议"},
		{"电话缺目标", `{"actions":[{"label":"a","kind":"call"}]}`, "没填电话"},
		{"电话格式非法", `{"actions":[{"label":"a","kind":"call","phone":"abc"}]}`, "电话格式"},
		{"邮箱缺目标", `{"actions":[{"label":"a","kind":"email"}]}`, "没填邮箱"},
		{"邮箱格式非法", `{"actions":[{"label":"a","kind":"email","email":"not-mail"}]}`, "邮箱格式"},
		{"二维码缺图片", `{"actions":[{"label":"a","kind":"qr"}]}`, "没选图片"},
		{"未知行为", `{"actions":[{"label":"a","kind":"fly"}]}`, "无效"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(tc.raw)}, map[string]bool{})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("应报 %q，实际 %v", tc.want, err)
			}
		})
	}
	// 回到顶部不需要任何目标。
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{"actions":[{"label":"a","kind":"top"}]}`)}, map[string]bool{}); err != nil {
		t.Fatalf("回顶部动作应通过: %v", err)
	}
}

func renderFabTemplate(t *testing.T, v View, translate func(key, fallback string) string) string {
	t.Helper()
	src, ok := core.OwnedTemplate("fabmenu")
	if !ok {
		t.Fatal("fabmenu 模板未注册")
	}
	loader, err := jetpkg.NewComponentLoader(fstest.MapFS{"fabmenu.html": {Data: []byte(src)}})
	if err != nil {
		t.Fatalf("装配组件加载器失败: %v", err)
	}
	tpl, err := jetpkg.NewJetSetFromLoader(loader).GetTemplate("fabmenu.html")
	if err != nil {
		t.Fatalf("解析 fabmenu 模板失败: %v", err)
	}
	vars := jet.VarMap{}
	vars.Set("t", func(key, fallback string) string {
		if translate != nil {
			if got := translate(key, fallback); got != "" {
				return got
			}
		}
		return fallback
	})
	var buf strings.Builder
	data := struct {
		Classes string
		NodeID  string
		V       View
	}{Classes: "sky-c-f1", NodeID: "f1", V: v}
	if err := tpl.Execute(&buf, vars, data); err != nil {
		t.Fatalf("渲染 fabmenu 模板失败: %v", err)
	}
	return buf.String()
}

func TestRenderActionKindsAndI18n(t *testing.T) {
	v := BuildView(parseProps(t, `{"actions":[
		{"label":"咨询","kind":"link","url":"/contact"},
		{"label":"致电","kind":"call","phone":"400-000-0000"},
		{"label":"邮件","kind":"email","email":"hi@example.com"},
		{"label":"关注","kind":"qr","image":"/static/img/qr-sample.svg"},
		{"label":"回顶","kind":"top"}]}`))

	var keys []string
	html := renderFabTemplate(t, v, func(key, _ string) string {
		keys = append(keys, key)
		return ""
	})
	for _, want := range []string{
		`<a class="sky-fab-act" href="/contact"`,
		`<a class="sky-fab-act" href="tel:4000000000"`,
		`<a class="sky-fab-act" href="mailto:hi@example.com"`,
		`<button type="button" class="sky-fab-act" style="--i:3" data-fab-qr="3" aria-haspopup="dialog">`,
		`<button type="button" class="sky-fab-act" style="--i:4" data-fab-top>`,
		`<dialog class="sky-fab-qr" data-fab-qr-panel="3" aria-label="关注">`,
		`alt="二维码"`,
		`aria-label="关闭二维码"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("渲染结果缺少 %q:\n%s", want, html)
		}
	}
	joinedKeys := strings.Join(keys, ",")
	if !strings.Contains(joinedKeys, "fabqrimage") || !strings.Contains(joinedKeys, "fabqrclose") {
		t.Errorf("模板应请求 fabqrimage 与 fabqrclose 取词 key，实际 %v", keys)
	}

	matched := false
	for _, block := range core.OwnedEnhanceBlocks() {
		if strings.TrimSpace(block.Source) == strings.TrimSpace(enhanceJS) {
			matched = true
		}
	}
	if !matched {
		t.Fatal("fabmenu 增强产物未注册为增强块")
	}
}
