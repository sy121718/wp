package socialbuttons

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
	"go_wp/pkg/jsonx"
)

func socialNode(t *testing.T, p Props) *core.Node {
	t.Helper()
	raw, err := jsonx.Marshal(p)
	if err != nil {
		t.Fatalf("props 序列化失败: %v", err)
	}
	return &core.Node{ID: "s1", Type: Type, Name: "社交图标", Props: raw}
}

func TestSocialValidateAcceptsPlatformWithoutIcon(t *testing.T) {
	// github 只有品牌色、没有 SVG：它必须是合法平台，渲染成首字母兜底，
	// 而不是构建期 422（此前 23 个平台里有 14 个被挡掉）。
	for _, platform := range []string{"github", "spotify", "discord", "bluesky"} {
		node := socialNode(t, Props{Items: []Item{{Platform: platform, URL: "https://example.com"}}})
		if err := (&Component{}).Validate(node, map[string]bool{}); err != nil {
			t.Fatalf("平台 %s 应可构建: %v", platform, err)
		}
	}
}

func TestSocialValidateRejectsUnknownPlatform(t *testing.T) {
	node := socialNode(t, Props{Items: []Item{{Platform: "myspace", URL: "https://example.com"}}})
	err := (&Component{}).Validate(node, map[string]bool{})
	if err == nil || !strings.Contains(err.Error(), "未知社交平台") {
		t.Fatalf("未知平台应给出可定位的错误，got %v", err)
	}
}

func TestSocialValidateURLProtocols(t *testing.T) {
	bad := socialNode(t, Props{Items: []Item{{Platform: "x", URL: "javascript:alert(1)"}}})
	if err := (&Component{}).Validate(bad, map[string]bool{}); err == nil {
		t.Fatal("危险协议必须被拒")
	}
	empty := socialNode(t, Props{Items: []Item{{Platform: "x"}}})
	if err := (&Component{}).Validate(empty, map[string]bool{}); err != nil {
		t.Fatalf("空链接是合法中间态（渲染成不可点图标）: %v", err)
	}
}

func TestSocialViewFallbackAndEmptyLink(t *testing.T) {
	view := BuildView(&Props{Items: []Item{
		{Platform: "github", URL: "https://github.com"},
		{Platform: "spotify"},
	}})
	if len(view.Items) != 2 {
		t.Fatalf("条目数不对: %d", len(view.Items))
	}
	iconless := view.Items[0]
	if iconless.HasIcon || iconless.Initial != "G" || !iconless.HasURL {
		t.Fatalf("无图标平台应走首字母兜底且保留链接: %+v", iconless)
	}
	if iconless.Label != "GitHub" {
		t.Fatalf("可访问名称应是官方写法，got %q", iconless.Label)
	}
	if view.Items[1].HasURL {
		t.Fatal("空链接不应被当成可点链接")
	}
}
