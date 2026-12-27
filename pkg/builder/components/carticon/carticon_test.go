package carticon

import (
	"errors"
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func baseProps() *Props { return &Props{} }

func TestEffectiveMode(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"", ModeDropdown},
		{"weird", ModeDropdown},
		{ModeDropdown, ModeDropdown},
		{ModeDrawer, ModeDrawer},
		{ModeModal, ModeModal},
		{ModeHover, ModeHover},
	}
	for _, tt := range tests {
		if got := effectiveMode(&Props{Mode: tt.in}); got != tt.want {
			t.Errorf("effectiveMode(%q)=%q, want=%q", tt.in, got, tt.want)
		}
	}
}

func TestBuildViewUsesDetailsExceptHover(t *testing.T) {
	for _, mode := range []string{ModeDropdown, ModeDrawer, ModeModal} {
		v := BuildView(&Props{Mode: mode}, "proj-1", "zh-CN")
		if !v.UseDetails {
			t.Errorf("形态 %s 应使用 <details>（原生可展开、键盘可达、无 JS 也能开）", mode)
		}
	}
	if v := BuildView(&Props{Mode: ModeHover}, "proj-1", "zh-CN"); v.UseDetails {
		t.Error("hover 形态不该用 details：桌面靠 CSS 悬停，触屏靠 checkbox 点击展开")
	}
}

func TestBuildViewCarriesProjectFact(t *testing.T) {
	v := BuildView(baseProps(), "proj-9", "en-US")
	if v.ProjectID != "proj-9" {
		t.Fatalf("工程事实丢失: %+v", v)
	}
}

func TestBuildViewWithoutProjectRendersNotice(t *testing.T) {
	for _, pid := range []string{"", "   "} {
		v := BuildView(baseProps(), pid, "zh-CN")
		if !v.Unavailable {
			t.Fatal("缺工程 id 时应给可见提示，而不是渲染一个点开永远空着的图标")
		}
	}
}

func TestBuildViewDoesNotInferCheckoutTarget(t *testing.T) {
	v := BuildView(baseProps(), "proj-1", "zh-CN")
	if v.HasCheckoutAction || v.CheckoutAction.URL != "" {
		t.Fatal("不能推断结算目标")
	}
	inline := BuildView(&Props{Mode: ModeInline}, "proj-1", "zh-CN")
	if !inline.Inline || inline.UseDetails {
		t.Fatal("完整购物车应直接可见")
	}
}

func TestCheckoutActionConsumesOnlyResolvedTarget(t *testing.T) {
	node := &core.Node{ID: "cart-a", Actions: map[string]core.ActionTarget{"checkout": {Kind: core.ActionInstance, NodeID: "checkout-b", PartKey: "checkout"}}}
	v := BuildView(baseProps(), "project", "zh")
	if err := v.ResolveActions(node, &core.RenderContext{}); !errors.Is(err, core.ErrIncompleteNode) {
		t.Fatalf("未注入解析器应保留明确缺配置错误: %v", err)
	}
	ctx := &core.RenderContext{}
	want := core.ResolvedAction{Kind: core.ActionInstance, InstanceID: "frozen-checkout-b", PartKey: "checkout"}
	ctx.SetActionResolver(func(got *core.Node, key string) (core.ResolvedAction, error) {
		if got != node || key != "checkout" {
			t.Fatal("组件改写了动作解析输入")
		}
		return want, nil
	})
	if err := v.ResolveActions(node, ctx); err != nil || !v.HasCheckoutAction || v.CheckoutAction != want {
		t.Fatalf("组件应原样消费受控目标: %v %+v", err, v.CheckoutAction)
	}
}

func TestBuildViewIconFallback(t *testing.T) {
	v := BuildView(&Props{Icon: "not-a-real-icon-name"}, "proj-1", "zh-CN")
	if strings.TrimSpace(v.IconSVG) == "" {
		t.Fatal("未知图标名应回退默认购物车图标，而不是输出空")
	}
}

func TestEffectiveLabel(t *testing.T) {
	if got := effectiveLabel(&Props{}); got != "" {
		t.Fatalf("空标签应留空，让模板用界面词条兜底，实际 %q", got)
	}
	if got := effectiveLabel(&Props{Label: "  "}); got != "" {
		t.Fatalf("纯空白应留空，实际 %q", got)
	}
	if got := effectiveLabel(&Props{Label: "购物袋"}); got != "购物袋" {
		t.Fatalf("自定义标签应原样使用，实际 %q", got)
	}
}
