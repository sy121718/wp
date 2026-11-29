package contextmeter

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

func TestContextmeterCSSRules(t *testing.T) {
	out := cssFor(t, &Props{Segments: "Chat:42,Files:20", Max: 100})
	for _, want := range []string{
		".sky-c-t {",
		".sky-c-t .sky-cm-label {",
		".sky-c-t .sky-cm-track {",
		".sky-c-t .sky-cm-seg[data-index=\"1\"] {",
		".sky-c-t .sky-cm-seg[data-index=\"2\"] {",
		".sky-c-t .sky-cm-legend {",
		"display: flex",
		"background: var(--sky-c-surface-alt, rgba(0,0,0,0.05))",
		"border-radius: var(--sky-radius-pill, 9999px)",
		"width: 42%",
		"width: 20%",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("产物缺少 %q\n%s", want, out)
		}
	}
}

func TestContextmeterCSSHoverOnlyUnderMedia(t *testing.T) {
	out := cssFor(t, &Props{Segments: "Chat:42"})
	// hover 桶由 core 统一包 @media (hover: hover)，源码里不写裸 :hover 规则。
	if !strings.Contains(out, "@media (hover: hover)") {
		t.Fatalf("hover 规则未包在 @media (hover: hover) 中\n%s", out)
	}
	hoverAt := strings.Index(out, "@media (hover: hover)")
	selectorAt := strings.Index(out, ".sky-c-t .sky-cm-track:hover")
	if selectorAt < 0 || selectorAt < hoverAt {
		t.Fatalf("悬停选择器不在 hover 媒体查询内\n%s", out)
	}
	if strings.Count(out, ":hover") != 1 {
		t.Fatalf(":hover 规则应只有一条且在媒体查询内\n%s", out)
	}
}

func TestContextmeterCSSColorsAreTokens(t *testing.T) {
	out := cssFor(t, &Props{Segments: "A:10,B:10,C:10,D:10,E:10,F:10"})
	// 所有色值都在 var(--sky-*, 兜底) 里，不出现裸 hex 或裸 rgb。
	checks := []string{
		"var(--sky-c-primary, #2563eb)",
		"var(--sky-c-success, #059669)",
		"var(--sky-c-warning, #f59e0b)",
		"var(--sky-c-danger, #dc2626)",
		"var(--sky-c-info, #2563eb)",
		"var(--sky-c-text-mute, #6b7280)",
	}
	for _, want := range checks {
		if !strings.Contains(out, want) {
			t.Errorf("产物缺少令牌 %q\n%s", want, out)
		}
	}
	if idx := strings.Index(out, "#2563eb"); idx < 0 || !strings.Contains(out[:idx], "var(--sky-c-primary, ") {
		t.Fatalf("出现裸色值或首个色值不在兜底位置\n%s", out)
	}
}

func TestContextmeterCSSAnimation(t *testing.T) {
	out := cssFor(t, &Props{Segments: "A:10"})
	if !strings.Contains(out, "@keyframes sky-cm-enter {") {
		t.Fatalf("缺少私有关键帧\n%s", out)
	}
	if !strings.Contains(out, "animation: sky-cm-enter var(--sky-dur-slow, 400ms) ease-out both") {
		t.Fatalf("动效未走 token 时长\n%s", out)
	}
	// 关键帧名不与全局词汇表撞名（全局入场名都是 <效果>-in 形态）。
	if strings.Contains(out, "@keyframes sky-fade-in") || strings.Contains(out, "@keyframes sky-loop-") {
		t.Fatalf("动效名撞上全局词汇表\n%s", out)
	}
}

func TestContextmeterCSSCompact(t *testing.T) {
	dense := cssFor(t, &Props{Segments: "A:10", Compact: true})
	if strings.Count(dense, "display: none") != 2 {
		t.Fatalf("紧凑模式应隐藏标题与标签行各一次\n%s", dense)
	}
	full := cssFor(t, &Props{Segments: "A:10"})
	if strings.Contains(full, "display: none") {
		t.Fatalf("非紧凑模式不应隐藏标签\n%s", full)
	}
}

func TestContextmeterCSSEmptySegments(t *testing.T) {
	out := cssFor(t, &Props{Segments: "", Label: "空"})
	if strings.Contains(out, "sky-cm-seg[data-index=") {
		t.Fatalf("空分段不应产出分段规则\n%s", out)
	}
	if !strings.Contains(out, ".sky-c-t .sky-cm-track {") {
		t.Fatalf("空分段仍应产出容器规则\n%s", out)
	}
}
