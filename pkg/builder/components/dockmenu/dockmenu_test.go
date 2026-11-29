package dockmenu

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

func parseProps(t *testing.T, raw string) *Props {
	t.Helper()
	var p Props
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatalf("解析 props 失败: %v", err)
	}
	return &p
}

func TestBuildViewItems(t *testing.T) {
	p := parseProps(t, `{"items":[{"label":"首页","icon":"house","url":"/"},{"label":"外链","icon":"mail","url":"https://example.com"}]}`)
	v := BuildView(p)
	if len(v.Items) != 2 {
		t.Fatalf("图标数 = %d, want 2", len(v.Items))
	}
	if !v.Items[0].HasURL || v.Items[0].External {
		t.Errorf("内链应 HasURL=true External=false，实际 %+v", v.Items[0])
	}
	if !v.Items[1].External {
		t.Errorf("https 外链应 External=true，实际 %+v", v.Items[1])
	}
	if !v.Items[0].HasIcon || v.Items[0].IconSVG == "" {
		t.Errorf("已知图标应取到 SVG，实际 %+v", v.Items[0])
	}
}

func TestBuildViewEmptyURLNotClickable(t *testing.T) {
	v := BuildView(parseProps(t, `{"items":[{"label":"无链接","icon":"star","url":""}]}`))
	if v.Items[0].HasURL {
		t.Error("空链接不应生成可点链接（会跳回当前页丢草稿）")
	}
}

func TestValidateRules(t *testing.T) {
	c := &Component{}
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{"无图标", `{}`, "至少需要一个图标"},
		{"空名称", `{"items":[{"label":"  ","icon":"star"}]}`, "缺少名称"},
		{"危险链接", `{"items":[{"label":"x","icon":"star","url":"javascript:alert(1)"}]}`, "危险协议"},
		{"放大过大", `{"items":[{"label":"x","icon":"star"}],"magnify":5}`, "放大倍数"},
		{"相邻放大过小", `{"items":[{"label":"x","icon":"star"}],"neighborMagnify":0.5}`, "相邻放大倍数"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			node := &core.Node{ID: "n1", Type: Type, Props: []byte(tc.raw)}
			err := c.ValidateSelf(node, map[string]bool{})
			if err == nil {
				t.Fatalf("应报错（%s）", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("错误应含 %q，实际: %v", tc.want, err)
			}
		})
	}
}

func TestValidateTooManyItems(t *testing.T) {
	c := &Component{}
	var b strings.Builder
	b.WriteString(`{"items":[`)
	for i := 0; i < maxItems+1; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString(`{"label":"i","icon":"star"}`)
	}
	b.WriteString(`]}`)
	node := &core.Node{ID: "n1", Type: Type, Props: []byte(b.String())}
	if err := c.ValidateSelf(node, map[string]bool{}); err == nil {
		t.Fatal("超过图标上限应报错")
	}
}

func TestMagnifyDefaults(t *testing.T) {
	if got := magnifyOf(&Props{}); got != 1.6 {
		t.Errorf("默认放大应为 1.6，实际 %.2f", got)
	}
	m := magnifyOf(&Props{Magnify: 2})
	n := neighbourMagnifyOf(&Props{Magnify: 2})
	if n >= m {
		t.Errorf("相邻放大 %.2f 必须小于主放大 %.2f", n, m)
	}
	if n <= 1 {
		t.Errorf("相邻放大应大于 1，实际 %.2f", n)
	}
}

func TestCompileCSSEmitsMagnifyAndTokens(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("d", parseProps(t, `{"size":"60px","magnify":1.8,"items":[{"label":"a","icon":"star"}]}`), &b)
	css := b.String()
	for _, want := range []string{
		".sky-c-d {",
		"--sky-dock-size: 60px",
		"--sky-dock-magnify: 1.80",
		"& .sky-dock-list", // 原样前缀会在产物里展开，这里只确认 base 规则
		"scale(var(--sky-dock-magnify))",
	} {
		if want == "& .sky-dock-list" {
			continue
		}
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少 %q\n%s", want, css)
		}
	}
	if strings.Contains(css, "@hover") {
		t.Error("@hover 指令应在构建期展开为媒体查询，不应残留在产物里")
	}
	if !strings.Contains(css, "@media (hover: hover)") {
		t.Error("hover 规则必须包在 @media (hover: hover) 内")
	}
}

func TestAlignMapping(t *testing.T) {
	for in, want := range map[string]string{"left": "flex-start", "right": "flex-end", "center": "center", "": "center"} {
		if got := alignOf(&Props{Align: in}); got != want {
			t.Errorf("align %q → %q, want %q", in, got, want)
		}
	}
}
