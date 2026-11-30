package core

import (
	"strings"
	"testing"
)

// 一等视觉字段：schema 可见、编译产出精确 CSS、非法值被拒绝、空值零输出。
func TestAdvancedVisualFirstClassFields(t *testing.T) {
	type host struct {
		Advanced AdvancedProps `json:"advanced" ct:"group"`
	}
	controls, err := ParseControls(&host{})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{
		"advanced.fontSize", "advanced.color", "advanced.backgroundColor", "advanced.overlay",
	} {
		found := false
		for _, c := range controls {
			if c.Key == key {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("schema 缺少一等视觉字段 %q", key)
		}
	}

	a := &AdvancedProps{
		FontSize:        ResponsiveString{Desktop: "150px"},
		Color:           ResponsiveString{Desktop: "#1c1a17"},
		BackgroundColor: ResponsiveString{Desktop: "#f7f8f8"},
		Overlay:         ResponsiveString{Desktop: "rgba(0,0,0,0.5)"},
	}
	var b CSSBuckets
	CompileAdvanced("vis", a, &b)
	css := b.String()
	for _, want := range []string{
		"font-size: 150px", "color: #1c1a17", "background-color: #f7f8f8",
		"background: rgba(0,0,0,0.5)", "position: relative",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少 %q:\n%s", want, css)
		}
	}
	if err := ValidateAdvanced(a, "vis", map[string]bool{}); err != nil {
		t.Fatalf("合法视觉字段应通过: %v", err)
	}

	bad := []*AdvancedProps{
		{FontSize: ResponsiveString{Desktop: "calc(1px)"}},
		{Color: ResponsiveString{Desktop: "red; position:fixed"}},
		{BackgroundColor: ResponsiveString{Desktop: "url(https://evil)"}},
		{Overlay: ResponsiveString{Desktop: "javascript:alert(1)"}},
	}
	for _, v := range bad {
		if err := ValidateAdvanced(v, "bad", map[string]bool{}); err == nil {
			t.Errorf("非法视觉字段必须报错: %+v", v)
		}
	}

	var empty CSSBuckets
	CompileAdvanced("empty", &AdvancedProps{}, &empty)
	if out := empty.String(); strings.TrimSpace(out) != "" {
		t.Errorf("空字段应零输出: %s", out)
	}
}
