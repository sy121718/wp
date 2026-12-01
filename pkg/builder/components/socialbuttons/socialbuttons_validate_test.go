package socialbuttons

import (
	"encoding/xml"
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

func TestSocialAllPlatformsHaveValidSVGIcon(t *testing.T) {
	if len(brandOrder) < 32 {
		t.Fatalf("预期至少覆盖 32 个平台（含补齐 14 个及微信/微博/小红书），实际 %d", len(brandOrder))
	}
	for _, platform := range brandOrder {
		node := socialNode(t, Props{Items: []Item{{Platform: platform, URL: "https://example.com"}}})
		if err := (&Component{}).Validate(node, map[string]bool{}); err != nil {
			t.Fatalf("平台 %s 应通过校验: %v", platform, err)
		}
		view := BuildView(&Props{Items: []Item{{Platform: platform, URL: "https://example.com"}}})
		if len(view.Items) != 1 || !view.Items[0].HasIcon || strings.TrimSpace(view.Items[0].SVGContent) == "" {
			t.Fatalf("平台 %s 缺失 SVG 图标，仍退化成首字母: %+v", platform, view.Items)
		}
		if platformLabels[platform] == "" {
			t.Errorf("平台 %s 缺少官方显示名称", platform)
		}
		wrapped := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24">` + view.Items[0].SVGContent + `</svg>`
		var parsed any
		if err := xml.Unmarshal([]byte(wrapped), &parsed); err != nil {
			t.Errorf("平台 %s 的 SVG 路径不是合法 XML: %v\n%s", platform, err, view.Items[0].SVGContent)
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

func TestSocialViewIconsFallbackAndEmptyLink(t *testing.T) {
	view := BuildView(&Props{Items: []Item{
		{Platform: "github", URL: "https://github.com"},
		{Platform: "wechat"},
		{Platform: "customnet", URL: "https://example.com"},
	}})
	if len(view.Items) != 3 {
		t.Fatalf("条目数不对: %d", len(view.Items))
	}
	if !view.Items[0].HasIcon || !view.Items[0].HasURL || view.Items[0].Label != "GitHub" {
		t.Fatalf("GitHub 应具备真实 SVG 图标与官方名称: %+v", view.Items[0])
	}
	if !view.Items[1].HasIcon || view.Items[1].HasURL || view.Items[1].Label != "微信" {
		t.Fatalf("微信空链接应带真实图标且不可点击: %+v", view.Items[1])
	}
	if view.Items[2].HasIcon || view.Items[2].Initial != "C" {
		t.Fatalf("未收录图标的平台应走首字母安全兜底: %+v", view.Items[2])
	}
}

func TestSocialCSSGapOrientationAndVariant(t *testing.T) {
	out := socialCSSFor(&Props{
		Gap:         "16px",
		Orientation: OrientationVertical,
		Variant:     VariantOutline,
		Align:       "center",
	})
	for _, want := range []string{
		"gap: 16px;",
		"flex-direction: column;",
		"align-items: center;",
		"background: transparent;",
		`[data-platform="wechat"]`,
		"border: 1.5px solid #07c160;",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("CSS 缺少 %q:\n%s", want, out)
		}
	}

	ghost := socialCSSFor(&Props{Variant: VariantGhost, Color: ColorBrand})
	if !strings.Contains(ghost, "color: #ff2442;") || !strings.Contains(ghost, "background: transparent;") {
		t.Errorf("ghost 品牌风格缺失:\n%s", ghost)
	}
	if strings.Contains(ghost, "border: 1.5px") {
		t.Errorf("ghost 不应带描边:\n%s", ghost)
	}
}
