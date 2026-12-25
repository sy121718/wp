package announcementbar

import (
	"errors"
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

func parseProps(t *testing.T, raw string) *Props {
	t.Helper()
	var p Props
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	return &p
}

func TestValidate(t *testing.T) {
	c := &Component{}
	node := func(raw string) *core.Node {
		return &core.Node{ID: "n1", Type: Type, Props: []byte(raw)}
	}
	if err := c.Validate(node(`{}`), map[string]bool{}); !errors.Is(err, core.ErrIncompleteNode) {
		t.Fatalf("缺文案应报未完成，实际 %v", err)
	}
	if err := c.Validate(node(`{"text":"x","height":200}`), map[string]bool{}); err == nil {
		t.Fatal("高度越界应报错")
	}
	if err := c.Validate(node(`{"text":"x","speed":1}`), map[string]bool{}); err == nil {
		t.Fatal("滚动秒数越界应报错")
	}
	if err := c.Validate(node(`{"text":"x","bgColor":"#0d1738","height":36,"marquee":true,"speed":12}`), map[string]bool{}); err != nil {
		t.Fatalf("合法配置应通过: %v", err)
	}
}

func TestBuildView(t *testing.T) {
	v := BuildView(parseProps(t, `{"text":"  限时优惠  ","marquee":true}`))
	if v.Text != "限时优惠" || !v.Marquee {
		t.Errorf("视图未透出 props: %+v", v)
	}
	if BuildView(parseProps(t, `{}`)).Text != "" {
		t.Fatal("空文案应保持为空，由校验拦阻")
	}
}

func TestCompileCSS(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("n1", parseProps(t, `{"text":"x","bgColor":"#123456","height":48,"fontSize":16,"marquee":true,"speed":9}`), &b)
	css := b.String()
	for _, want := range []string{".sky-c-n1", "height: 48px", "font-size: 16px", "background: #123456", "sky-ab-n1", "9 linear"} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少 %q: %s", want, css)
		}
	}
	var still core.CSSBuckets
	compileCSS("n1", parseProps(t, `{"text":"x"}`), &still)
	if !strings.Contains(still.String(), "overflow-wrap: anywhere") || strings.Contains(still.String(), "white-space: nowrap") || !strings.Contains(still.String(), "min-height: 36px") {
		t.Fatal("静态公告应允许按内容换行增高")
	}
	if strings.Contains(still.String(), "sky-ab-n1") || !strings.Contains(still.String(), "text-align: center") {
		t.Fatal("静态模式不应输出滚动帧，应居中")
	}
}

func TestOwnedTemplate(t *testing.T) {
	tpl, ok := core.OwnedTemplate("announcementbar")
	if !ok || !strings.Contains(tpl, "sky-ab-track") || !strings.Contains(tpl, ".V.Text") {
		t.Fatal("公告条模板未注册或缺少文案/轨道绑定")
	}
}

func TestAnnouncementBarSpeedShowIfTrueAndDefault(t *testing.T) {
	controls, err := core.ParseControls(&Props{})
	if err != nil {
		t.Fatalf("ParseControls 失败: %v", err)
	}
	var speed *core.Control
	for i := range controls {
		if controls[i].Key == "speed" {
			speed = &controls[i]
			break
		}
	}
	if speed == nil {
		t.Fatal("缺少 speed 控件")
	}
	if got := core.ShowIfExpr(speed.ShowIf); got != "marquee:true" {
		t.Fatalf("speed showif = %q，期望 marquee:true", got)
	}
	if !core.ShowIfVisible(speed.ShowIf, map[string]string{"marquee": "true"}) {
		t.Fatal("marquee=true 时 speed 应显示")
	}
	if core.ShowIfVisible(speed.ShowIf, map[string]string{"marquee": "false"}) {
		t.Fatal("marquee=false 时 speed 应隐藏")
	}
	meta := (&Component{}).Palette()
	if got, ok := meta.DefaultProps["speed"].(int); !ok || got != 20 {
		t.Fatalf("DefaultProps.speed = %v，期望 20", meta.DefaultProps["speed"])
	}
}
