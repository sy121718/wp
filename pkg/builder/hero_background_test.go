package builder

import (
	"fmt"
	"strings"
	"testing"

	"go_wp/internal/templates"
)

func TestPublishedHeroBackground(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	const single = `"bgType":{"desktop":"image"},"bgImage":{"desktop":"/storage/a.jpg"}`
	const video = `"bgType":{"desktop":"video"},"bgVideo":{"desktop":"/storage/a.mp4"},"bgVideoPoster":{"desktop":"/storage/a.jpg"}`
	const multiple = `"bgType":{"desktop":"image"},"bgImage":{"desktop":"/storage/a.jpg","mobile":"/storage/b.jpg"}`
	const first = `{"id":"lead","type":"core.heading","props":{"text":"首段"}},`
	const header = `{"id":"hd","type":"core.container","props":{"tag":"header"}},`
	for _, tc := range []struct {
		name, prev, media, adv string
		priority               bool
	}{
		{"首屏大图", "", single, `"minHeight":{"desktop":"460px"}`, true},
		{"首屏视频封面", header, video, `"height":{"desktop":"60vh"}`, true},
		{"正文下方", first, single, `"height":{"desktop":"420px"}`, false},
		{"小装饰图", "", single, `"height":{"desktop":"60px"}`, false},
		{"按设备隐藏", "", single, `"height":{"desktop":"450px"},"hideOn":{"mobile":true}`, false},
		{"多端不同图片", "", multiple, `"height":{"desktop":"450px"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := fmt.Sprintf(`{"settings":{"layout":{"mode":"full"}},"root":[%s{"id":"hero","type":"core.container","props":{"tag":"section","advanced":{%s},"visual":{%s}}},{"id":"second","type":"core.container","props":{"advanced":{"height":{"desktop":"500px"}},"visual":{%s}}}]}`, tc.prev, tc.adv, tc.media, single)
			page, err := ParsePage([]byte(raw))
			if err != nil {
				t.Fatal(err)
			}
			c, err := Compile(page, WithComponentSet(set), WithCompileMode(CompileModePublish))
			if err != nil {
				t.Fatal(err)
			}
			expected := 0
			if tc.priority {
				expected = 1
			}
			if strings.Count(c.HTML, `loading="eager" fetchpriority="high"`) != expected || !strings.Contains(c.HTML, `loading="lazy"`) {
				t.Fatalf("首图提名不符 %s", c.HTML)
			}
		})
	}
}
