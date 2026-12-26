package templates

import (
	"strings"
	"testing"
)

func TestStatDeltaFormatsAndMissingValues(t *testing.T) {
	for _, tc := range []struct {
		name, call, class, text string
		change                  map[string]any
	}{
		{"零值仍有上期", `statDelta(change=., title="比较")`, "is-up", "↑ 0.0%", map[string]any{"HasPrev": true, "Pct": 0.0}},
		{"百分点", `statDelta(change=., title="比较", unit="pp")`, "is-down", "↓ -2.5pp", map[string]any{"HasPrev": true, "Pct": -2.5}},
		{"流量", `metricDelta(change=.)`, "is-up", "+5.0%", map[string]any{"Valid": true, "Value": 5.0}},
		{"排名", `metricDelta(change=., rank=true)`, "is-up", "+3.0", map[string]any{"Valid": true, "Value": 3.0}},
		{"缺少上期", `statDelta(change=., title="比较")`, "", "", map[string]any{"HasPrev": false}},
		{"缺少流量", `metricDelta(change=.)`, "", "", map[string]any{"Valid": false}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := strings.TrimSpace(renderShellFiles(t, "admin/partials/stat_delta.html", `{{import "shell.html"}}{{yield `+tc.call+`}}`, tc.change, nil))
			if tc.class == "" {
				if out != "" {
					t.Fatalf("缺失数据输出了变化值 %s", out)
				}
				return
			}
			start, body, _ := strings.Cut(out, ">")
			if !strings.Contains(start, `class="stat-delta `+tc.class+`"`) || strings.TrimSpace(strings.TrimSuffix(body, "</span>")) != tc.text {
				t.Fatalf("变化值输出错误 %s", out)
			}
			if strings.HasPrefix(tc.call, "statDelta") != strings.Contains(start, `title="比较"`) {
				t.Fatalf("变化值标题错误 %s", out)
			}
		})
	}
}
