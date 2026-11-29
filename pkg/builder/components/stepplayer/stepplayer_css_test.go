package stepplayer

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func cssFor(t *testing.T, p *Props) string {
	t.Helper()
	var b core.CSSBuckets
	compileCSS("t", p, &b)
	return b.String()
}

func TestStepplayerCSSBaseline(t *testing.T) {
	out := cssFor(t, &Props{Steps: "A,B,C", Current: 2, ShowNumbers: true})
	for _, want := range []string{
		".sky-c-t .sky-stepplayer-list {",
		".sky-c-t .sky-stepplayer-item:not(:last-child)::after {",
		".sky-c-t .sky-stepplayer-item.is-done:not(:last-child)::after {",
		".sky-c-t .sky-stepplayer-item.is-done .sky-stepplayer-dot {",
		".sky-c-t .sky-stepplayer-item.is-current .sky-stepplayer-dot {",
		".sky-c-t .sky-stepplayer-label {",
		".sky-c-t .sky-stepplayer-item.is-done .sky-stepplayer-label {",
		".sky-c-t .sky-stepplayer-item.is-current .sky-stepplayer-label {",
		"background: var(--sky-c-primary, #2563eb)",
		"border-color: var(--sky-c-primary, #2563eb)",
		"color: var(--sky-c-surface, #fff)",
		"color: var(--sky-c-primary-deep, #1d4ed8)",
		"overflow-wrap: anywhere",
		"transition: border-color var(--sky-dur-slow, 400ms) ease",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("默认样式缺少 %q\n%s", want, out)
		}
	}
}

func TestStepplayerCSSCurrentAndHover(t *testing.T) {
	out := cssFor(t, &Props{Steps: "A,B", Current: 1})
	// 当前步有独立的“播放中”呼吸帧，且私有名不与共享词汇表撞名。
	for _, want := range []string{
		"animation: sky-stepplayer-pulse var(--sky-dur-slow, 400ms) ease-in-out infinite alternate",
		"@keyframes sky-stepplayer-pulse {",
		"from { box-shadow: 0 0 0 0 var(--sky-c-primary, #2563eb) }",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("当前步动效缺少 %q\n%s", want, out)
		}
	}
	// hover 必须落进 @media (hover: hover)，不能裸写 hover 规则。
	hover := "@media (hover: hover) {\n  .sky-c-t .sky-stepplayer-dot {"
	if !strings.Contains(out, hover) {
		t.Errorf("hover 规则未包在媒体查询里: %s", out)
	}
	if strings.Contains(out, "@media (hover: none)") {
		t.Errorf("本组件不需要 hover:none 兜底规则: %s", out)
	}
}

func TestStepplayerCSSOrientation(t *testing.T) {
	horizontal := cssFor(t, &Props{Steps: "A,B", Current: 1})
	if strings.Contains(horizontal, ".sky-c-t .sky-stepplayer-list {\n  flex-direction: column;") {
		t.Errorf("横向样式不该把列表改为纵向排列: %s", horizontal)
	}

	vertical := cssFor(t, &Props{Steps: "A,B", Current: 1, Orientation: OrientationVertical})
	for _, want := range []string{"flex-direction: column", "height: var(--sky-space-4, 8px)"} {
		if !strings.Contains(vertical, want) {
			t.Errorf("纵向样式缺少 %q\n%s", want, vertical)
		}
	}
	// 无论方向，步骤状态高亮规则都在。
	if !strings.Contains(vertical, ".sky-c-t .sky-stepplayer-item.is-current .sky-stepplayer-dot {") {
		t.Errorf("纵向样式缺少当前步高亮: %s", vertical)
	}
}

func TestStepplayerCSSNoBareColors(t *testing.T) {
	out := cssFor(t, &Props{Steps: "A,B", Current: 1})
	// 除 var(...) 兜底值外不应出现裸十六进制色值。
	var stripped strings.Builder
	rest := out
	for {
		i := strings.Index(rest, "var(")
		if i < 0 {
			stripped.WriteString(rest)
			break
		}
		stripped.WriteString(rest[:i])
		j := strings.Index(rest[i:], ")")
		if j < 0 {
			stripped.WriteString(rest[i:])
			break
		}
		rest = rest[i+j+1:]
	}
	for _, bare := range []string{"#2563eb", "#e5e7eb", "#fff", "#d1d5db"} {
		if strings.Contains(stripped.String(), bare) {
			t.Errorf("出现非兜底裸色值 %q: %s", bare, out)
		}
	}
}
