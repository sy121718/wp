package reactions

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/CloudyKit/jet/v6"

	"go_wp/pkg/builder/core"
	jetpkg "go_wp/pkg/view/jet"
)

func TestParseItems(t *testing.T) {
	tests := []struct {
		name      string
		raw       string
		wantEmoji []string
		wantCount []string
	}{
		{"三项带空格", " 👍:12, 🔥:5, 😊:3 ", []string{"👍", "🔥", "😊"}, []string{"12", "5", "3"}},
		{"计数为零合法", "🎉:0", []string{"🎉"}, []string{"0"}},
		{"空项跳过", "👍:1,,🔥:2,", []string{"👍", "🔥"}, []string{"1", "2"}},
		{"空串为空集合", "", nil, nil},
		{"全空白为空集合", "  , , ", nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseItems(tt.raw)
			if err != nil {
				t.Fatalf("parseItems(%q) 出错: %v", tt.raw, err)
			}
			if len(got) != len(tt.wantEmoji) {
				t.Fatalf("条目数 = %d, want %d", len(got), len(tt.wantEmoji))
			}
			for i, item := range got {
				if item.Emoji != tt.wantEmoji[i] || item.CountText != tt.wantCount[i] {
					t.Errorf("第 %d 项 = %+v, want emoji=%s count=%s", i, item, tt.wantEmoji[i], tt.wantCount[i])
				}
			}
		})
	}
}

func TestParseItemsRejectsBadCounts(t *testing.T) {
	for _, raw := range []string{
		"👍:xyz",     // 非整数
		"👍:-1",      // 负计数
		"👍:1.5",     // 小数
		"👍:1000000", // 超过上限
		"👍:12:3",    // 多余冒号
		"👍:",        // 缺计数
		"👍",         // 缺冒号
		":5",         // 缺 emoji
		"<script>:1", // 非法字符
		strings.Repeat("👍", 4) + ":1", // emoji 过长
	} {
		t.Run(raw, func(t *testing.T) {
			if got, err := parseItems(raw); err == nil {
				t.Fatalf("parseItems(%q) 应拒绝，得到 %+v", raw, got)
			}
		})
	}
}

func TestValidateActiveIndex(t *testing.T) {
	tests := []struct {
		name    string
		props   *Props
		wantErr bool
	}{
		{"无选中合法", &Props{Items: "👍:1,🔥:2", ActiveIndex: -1}, false},
		{"选中首项合法", &Props{Items: "👍:1,🔥:2", ActiveIndex: 0}, false},
		{"选中末项合法", &Props{Items: "👍:1,🔥:2", ActiveIndex: 1}, false},
		{"越界拒绝", &Props{Items: "👍:1,🔥:2", ActiveIndex: 2}, true},
		{"无条目选中拒绝", &Props{ActiveIndex: 0}, true},
		{"小于 -1 拒绝", &Props{Items: "👍:1", ActiveIndex: -2}, true},
		{"非法尺寸拒绝", &Props{Items: "👍:1", Size: "xl"}, true},
		{"空 items 无选中合法", &Props{ActiveIndex: -1}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateExtra(tt.props, "n1")
			if (err != nil) != tt.wantErr {
				t.Fatalf("validateExtra(%+v) err=%v, wantErr=%v", tt.props, err, tt.wantErr)
			}
		})
	}
}

func TestNodeValidateRejectsLongItems(t *testing.T) {
	raw := []byte(`{"items":"` + strings.Repeat("👍:1,", 51) + `"}`)
	node := &core.Node{ID: "rx", Type: Type, Props: raw}
	if err := Widget.Validate(node, map[string]bool{}); err == nil || !strings.Contains(err.Error(), "超长") {
		t.Fatalf("items 超 200 字符应被 ct tag 拦住，got %v", err)
	}
}

func TestBuildView(t *testing.T) {
	v := BuildView(&Props{Items: "👍:12,🔥:5,😊:3", ActiveIndex: 1})
	if len(v.Items) != 3 || v.ActiveIndex != 1 {
		t.Fatalf("视图不正确: %+v", v)
	}
	if v.Items[1].Emoji != "🔥" || v.Items[1].Count != 5 {
		t.Fatalf("第二项应记录原始计数，got %+v", v.Items[1])
	}
	// 渲染期的越界索引只关闭选中态，不 panic。
	bad := BuildView(&Props{Items: "👍:1", ActiveIndex: 9})
	if bad.ActiveIndex != -1 {
		t.Fatalf("越界索引应归一为 -1，got %d", bad.ActiveIndex)
	}
}

func TestBuildViewNoItems(t *testing.T) {
	for _, raw := range []string{"", "  ", ",,"} {
		v := BuildView(&Props{Items: raw, ActiveIndex: -1})
		if len(v.Items) != 0 || v.ActiveIndex != -1 {
			t.Fatalf("空 items 应给空集合与 -1，got %+v", v)
		}
	}
	// 非法串在渲染期退化为不渲染，绝不输出半成品。
	v := BuildView(&Props{Items: "👍", ActiveIndex: 0})
	if len(v.Items) != 0 || v.ActiveIndex != -1 {
		t.Fatalf("非法 items 应退化为空集合，got %+v", v)
	}
}

func renderReactions(t *testing.T, v View) string {
	t.Helper()
	src, ok := core.OwnedTemplate("reactions")
	if !ok {
		t.Fatal("reactions 模板未注册")
	}
	loader, err := jetpkg.NewComponentLoader(fstest.MapFS{"reactions.jet": {Data: []byte(src)}})
	if err != nil {
		t.Fatalf("装配组件加载器失败: %v", err)
	}
	tpl, err := jet.NewSet(loader).GetTemplate("reactions.jet")
	if err != nil {
		t.Fatalf("解析 reactions 模板失败: %v", err)
	}
	vars := jet.VarMap{}
	vars.Set("t", func(key, fallback string) string { return fallback })
	var buf strings.Builder
	root := struct {
		Classes string
		V       View
	}{Classes: "sky-c-r1", V: v}
	if err := tpl.Execute(&buf, vars, root); err != nil {
		t.Fatalf("渲染 reactions 模板失败: %v", err)
	}
	return buf.String()
}

func TestTemplateRendersPressedState(t *testing.T) {
	html := renderReactions(t, BuildView(&Props{Items: "👍:12,🔥:5", ActiveIndex: 1}))
	wants := []string{
		`class="sky-c-r1 sky-reactions" role="group" aria-label="表情回应"`,
		`aria-pressed="false"`,
		`aria-pressed="true"`,
		`class="sky-reaction-emoji" aria-hidden="true">👍</span>`,
		`class="sky-reaction-count">12</span>`,
	}
	for _, want := range wants {
		if !strings.Contains(html, want) {
			t.Errorf("模板输出缺少 %q\n%s", want, html)
		}
	}
	if strings.Count(html, `aria-pressed="true"`) != 1 {
		t.Errorf("只应有一项选中，got %s", html)
	}
}

func TestTemplateNoItems(t *testing.T) {
	html := renderReactions(t, BuildView(&Props{}))
	if strings.Contains(html, "sky-reaction-chip") {
		t.Errorf("无 items 时不应输出按钮: %s", html)
	}
}
