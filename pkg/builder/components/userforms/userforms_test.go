package userforms

import (
	"strings"
	"testing"

	"go_wp/internal/templates"
	"go_wp/pkg/builder/core"
	jet "go_wp/pkg/view/engine"
)

func TestEffectiveMode(t *testing.T) {
	for _, tt := range []struct{ in, want string }{
		{"", ModeLogin},
		{"weird", ModeLogin},
		{ModeLogin, ModeLogin},
		{ModeRegister, ModeRegister},
		{ModeForgot, ModeForgot},
		{ModeReset, ModeReset},
		{ModeAccount, ModeAccount},
		{ModeProfile, ModeProfile},
		{ModePreference, ModePreference},
		{ModePassword, ModePassword},
		{ModeSessions, ModeSessions},
	} {
		if got := effectiveMode(&Props{Mode: tt.in}); got != tt.want {
			t.Errorf("effectiveMode(%q)=%q, want=%q", tt.in, got, tt.want)
		}
	}
}

func TestBuildViewIsStatic(t *testing.T) {
	for mode := range formModes {
		v := BuildView(&Props{Mode: mode}, "", "en-US")
		if v.Mode != mode || v.Title != "" || !v.AutoTitle {
			t.Fatalf("模式%s视图应由模板兜底标题与文案: %+v", mode, v)
		}
	}
	v := BuildView(&Props{Title: "加入我们"}, "", "en-US")
	if v.Title != "加入我们" || v.AutoTitle {
		t.Fatalf("作者标题应原样保留: %+v", v)
	}
}

func TestTemplateLabelsComeFromT(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	tpl, err := set.GetTemplate("user_forms_widget")
	if err != nil {
		t.Fatal(err)
	}
	var buf strings.Builder
	vars := jet.VarMap{}
	vars.Set("t", func(_, fallback string) string { return fallback })
	view := &core.NodeView{Classes: "sky-c-u1", NodeID: "u1", V: BuildView(&Props{Mode: ModeLogin}, "", "zh-CN")}
	if err := tpl.Execute(&buf, vars, view); err != nil {
		t.Fatalf("执行模板失败: %v", err)
	}
	html := buf.String()
	for _, want := range []string{"邮箱或用户名", "记住我（7 天）", "登录", "去注册", "忘记密码？", `data-user-mode-title="login"`, "正在加载账号信息…"} {
		if !strings.Contains(html, want) {
			t.Errorf("模板取词产物缺少 %q", want)
		}
	}
}

func TestEffectiveTitle(t *testing.T) {
	if got := effectiveTitle(&Props{Mode: ModeRegister}); got != "" {
		t.Fatalf("未填标题应交给模板兜底，不应在 Go 侧给默认标题: %q", got)
	}
	if got := effectiveTitle(&Props{Mode: ModeRegister, Title: "加入我们"}); got != "加入我们" {
		t.Fatalf("作者自定义标题应原样使用: %q", got)
	}
}

func TestCompileCSSIncludesFragmentStyles(t *testing.T) {
	var b core.CSSBuckets
	CompileCSS("t", &Props{Color: "#c00"}, &b)
	css := b.String()

	for _, want := range []string{
		".sky-user-form", ".sky-user-textarea", ".sky-user-submit", "#c00",
		".sky-user-meta", ".sky-user-grid", ".sky-user-device", ".sky-user-tag",
	} {
		if !strings.Contains(css, want) {
			t.Fatalf("样式缺少 %q；实际样式：\n%s", want, css)
		}
	}
}

func TestUserFormsControlsReachSchema(t *testing.T) {
	controls, err := core.ParseControls(&Props{})
	if err != nil {
		t.Fatalf("ParseControls 失败: %v", err)
	}
	byKey := map[string]core.Control{}
	for _, c := range controls {
		byKey[c.Key] = c
	}
	mode, ok := byKey["mode"]
	if !ok || mode.Kind != core.ControlSelect || mode.Default != ModeAccount || len(mode.Options) != 9 || mode.Label != "功能视图" {
		t.Fatalf("mode 控件声明不符: %+v", mode)
	}
	next, ok := byKey["next"]
	if !ok || next.Kind != core.ControlString || next.MaxLen != 200 || next.Label != "登录后跳转地址" {
		t.Fatalf("next 控件声明不符: %+v", next)
	}
}
