package button

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

// 按钮图标的字段契约：图标是组（ct:"group"），字段必须真的进检查器 schema，
// 且两种来源各自的字段按 showif 条件显示。
//
// 回归背景：Icon 结构体曾漏了 ct:"group"，导致整个图标结构一个字段都进不了面板 ——
// 作者只能看到「图片加载 / 加载优先级」两个纯媒体字段，却找不到选图标的地方。
func TestIconFieldsReachInspectorSchema(t *testing.T) {
	items, err := core.ParseControls(&Props{})
	if err != nil {
		t.Fatalf("解析控件失败: %v", err)
	}
	byKey := map[string]core.Control{}
	for _, c := range items {
		byKey[c.Key] = c
	}

	want := map[string]core.ControlKind{
		"icon.source":   core.ControlSelect,
		"icon.name":     core.ControlIcon,
		"icon.url":      core.ControlMedia,
		"icon.position": core.ControlSelect,
	}
	for key, kind := range want {
		c, ok := byKey[key]
		if !ok {
			t.Fatalf("图标字段 %q 没有进入检查器 schema", key)
		}
		if c.Kind != kind {
			t.Errorf("%s 的控件类型 = %s，期望 %s", key, c.Kind, kind)
		}
	}

	// 两种来源各自的字段按 source 显示，不能同时出现。
	showIf := func(key string) string {
		c, ok := byKey[key]
		if !ok {
			return "<缺字段>"
		}
		return core.ShowIfExpr(c.ShowIf)
	}
	if got := showIf("icon.name"); got != "icon.source:builtin" {
		t.Errorf("icon.name 的条件 = %q，期望 icon.source:builtin", got)
	}
	if got := showIf("icon.url"); got != "icon.source:media" {
		t.Errorf("icon.url 的条件 = %q，期望 icon.source:media", got)
	}
	// 来源本身无条件，否则切换入口会被自己隐藏。
	if got := showIf("icon.source"); got != "" {
		t.Errorf("icon.source 不该有条件，实际 %q", got)
	}
	// 加载相关只对媒体图片有意义，内置 SVG 不该看到。
	for _, key := range []string{"loading", "fetchPriority"} {
		if got := showIf(key); got != "icon.source:media" {
			t.Errorf("%s 的条件 = %q，期望 icon.source:media", key, got)
		}
	}
}

// 图标名对唯一图标源校验，不再受组件内白名单限制。
func TestIconNameValidatedAgainstIconSource(t *testing.T) {
	iconProps := func(name string) *Props {
		return &Props{
			Text:   "按钮",
			Action: ActionInternal,
			Value:  "/",
			Icon:   &Icon{Source: "builtin", Name: name},
		}
	}
	if err := validateExtra(iconProps("star"), "n1"); err != nil {
		t.Errorf("图标库里的图标应通过校验，实际报错: %v", err)
	}
	err := validateExtra(iconProps("no-such-icon-xyz"), "n1")
	if err == nil {
		t.Fatal("图标库里不存在的图标名应报错")
	}
	if !strings.Contains(err.Error(), "no-such-icon-xyz") {
		t.Errorf("错误信息应指出具体图标名: %v", err)
	}
}

// 四向位置都合法：图标不只有前后，还能上下。
func TestIconPositionAcceptsFourDirections(t *testing.T) {
	for _, pos := range []string{"", "prefix", "suffix", "top", "bottom"} {
		p := &Props{
			Text:   "按钮",
			Action: ActionInternal,
			Value:  "/",
			Icon:   &Icon{Source: "builtin", Name: "star", Position: pos},
		}
		if err := validateExtra(p, "n1"); err != nil {
			t.Errorf("位置 %q 应合法: %v", pos, err)
		}
	}
	p := &Props{
		Text:   "按钮",
		Action: ActionInternal,
		Value:  "/",
		Icon:   &Icon{Source: "builtin", Name: "star", Position: "diagonal"},
	}
	if err := validateExtra(p, "n1"); err == nil {
		t.Error("非法位置应报错")
	}
}

func TestButtonBlockAndBindingControlsReachSchema(t *testing.T) {
	items, err := core.ParseControls(&Props{})
	if err != nil {
		t.Fatalf("解析控件失败: %v", err)
	}
	byKey := map[string]core.Control{}
	for _, c := range items {
		byKey[c.Key] = c
	}
	for _, key := range []string{
		"text", "value", "advanced.fontSize", "advanced.letterSpacing", "variant",
		"block.desktop", "block.tablet", "block.mobile", "binding.field",
	} {
		ctl, ok := byKey[key]
		if !ok || ctl.Label == "" {
			t.Fatalf("按钮控件 %q 缺失或无中文标签: %+v", key, ctl)
		}
	}
	for _, key := range []string{"fontSize", "fontWeight", "letterSpacing", "fontFamily", "shadow", "bg", "textColor", "radiusTL", "borderWidth", "normal.background", "hover.background"} {
		if _, ok := byKey[key]; ok {
			t.Errorf("按钮不应再重复提供 %s", key)
		}
	}
	if got := core.ShowIfExpr(byKey["binding.field"].ShowIf); got != "action:link" {
		t.Errorf("binding.field 的 showif = %q，期望 action:link", got)
	}
	for _, opt := range byKey["variant"].Options {
		if opt.Label == "" {
			t.Errorf("variant 选项 %q 缺少中文标签", opt.Value)
		}
	}
}
