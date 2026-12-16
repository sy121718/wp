package builder

import (
	"strings"
	"testing"

	"go_wp/internal/templates"
	"go_wp/pkg/builder/core"
)

func TestApplyScrollReveal(t *testing.T) {
	ctx := &core.RenderContext{RevealInherit: "on", RevealDefaultEntrance: "fade-in-up"}

	empty := &core.InteractionProps{}
	ctx.ApplyScrollReveal(empty)
	if empty.Entrance != "fade-in-up" || empty.ScrollReveal != "reveal" {
		t.Errorf("空配置应注入: %+v", empty)
	}

	explicit := &core.InteractionProps{Entrance: "bounce-in"}
	ctx.ApplyScrollReveal(explicit)
	if explicit.Entrance != "bounce-in" || explicit.ScrollReveal != "" {
		t.Errorf("显式 entrance 不应被覆盖: %+v", explicit)
	}

	story := &core.InteractionProps{ScrollStory: "zoom"}
	ctx.ApplyScrollReveal(story)
	if story.Entrance != "" {
		t.Errorf("scrollStory 存在时不应注入: %+v", story)
	}

	other := &core.InteractionProps{HoverEffect: "lift"}
	ctx.ApplyScrollReveal(other)
	if other.HoverEffect != "lift" || other.Entrance != "fade-in-up" {
		t.Errorf("应保留既有字段并注入: %+v", other)
	}
}

const revealDoc = `{"settings":{"layout":{"mode":"full"},"base":{}},"root":[	{"id":"sec","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"16px"}},"styleEx":{"reveal":"off"}},"children":[		{"id":"inner","type":"core.divider","props":{}}	]},	{"id":"out","type":"core.divider","props":{}}]}`

func TestScrollRevealLayered(t *testing.T) {
	theme := &ThemeSettings{Motion: ThemeMotion{ScrollRevealDefault: boolPtr(true), DefaultEntrance: "fade-in-up"}}
	page, err := ParsePage([]byte(revealDoc))
	if err != nil {
		t.Fatalf("ParsePage: %v", err)
	}
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatalf("组件模板 Set: %v", err)
	}
	compiled, err := Compile(page, WithComponentSet(set), WithThemeSettings(theme))
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}

	for _, want := range []string{"animation-timeline: view()", "animation: sky-fade-in-up 0.6s ease backwards", "@keyframes sky-fade-in-up"} {
		if !strings.Contains(compiled.CSS, want) {
			t.Errorf("CSS 缺少 %q\n%s", want, compiled.CSS)
		}
	}

	// 两个实例的显现声明完全相同，合并后再折叠成一个共享类；覆盖范围改由
	// 「共享类出现在两个节点根上」来证明，实例数量不再等于规则条数。
	scopes := revealInjectedScopes(compiled.CSS)
	if len(scopes) != 1 {
		t.Fatalf("滚动显现应折叠成一条共享规则，实际覆盖=%v\n%s", scopes, compiled.CSS)
	}
	scope := scopes[0]
	if !strings.HasPrefix(scope, ".sky-s-") {
		t.Fatalf("滚动显现规则应使用共享类，实际=%q", scope)
	}
	name := strings.TrimPrefix(scope, ".")
	for _, id := range []string{"sec", "out"} {
		if !nodeHasClass(compiled.HTML, id, name) {
			t.Errorf("滚动显现未覆盖节点 %s（HTML 缺少共享类 %s）\n%s", id, name, compiled.HTML)
		}
	}
}

func revealInjectedScopes(css string) []string {
	var scopes []string
	lines := strings.Split(css, "\n")
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if !strings.HasSuffix(line, "{") || strings.HasPrefix(line, "@") {
			continue
		}
		sel := strings.TrimSpace(strings.TrimSuffix(line, "{"))
		hasView := false
		j := i + 1
		for j < len(lines) && strings.TrimSpace(lines[j]) != "}" {
			if strings.Contains(lines[j], "animation-timeline: view()") {
				hasView = true
			}
			j++
		}
		if hasView {
			for _, s := range strings.Split(sel, ",") {
				scopes = append(scopes, strings.TrimSpace(s))
			}
		}
		i = j
	}
	return scopes
}

// nodeHasClass 判断节点根（class 以 sky-c-<id> 开头）是否带某个类。
func nodeHasClass(html, id, class string) bool {
	prefix := `class="sky-c-` + id
	for i := 0; ; {
		i = strings.Index(html[i:], prefix)
		if i < 0 {
			return false
		}
		start := i + len(`class="`)
		end := strings.IndexByte(html[start:], '"')
		if end < 0 {
			return false
		}
		for _, tok := range strings.Fields(html[start : start+end]) {
			if tok == class {
				return true
			}
		}
		i = start + end
	}
}

func countScope(scopes []string, want string) int {
	n := 0
	for _, s := range scopes {
		if s == want {
			n++
		}
	}
	return n
}

func TestScrollRevealOffByDefault(t *testing.T) {
	doc := `{"settings":{"layout":{"mode":"full"},"base":{}},"root":[{"id":"h","type":"core.heading","props":{"text":"标题"}}]}`
	page, err := ParsePage([]byte(doc))
	if err != nil {
		t.Fatalf("ParsePage: %v", err)
	}
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatalf("组件模板 Set: %v", err)
	}
	compiled, err := Compile(page, WithComponentSet(set), WithThemeSettings(&ThemeSettings{}))
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if strings.Contains(compiled.CSS, "animation-timeline") {
		t.Errorf("未开启滚动显现时不应注入 view()\n%s", compiled.CSS)
	}
}
