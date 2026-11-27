package unit

import (
	"strings"
	"testing"

	"go_wp/pkg/builder"
)

func spacerDoc(t *testing.T, props string) *builder.Page {
	t.Helper()
	return mustParse(t, `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"sp1","type":"core.spacer","props":`+props+`}]}`)
}

func TestSpacerCompile(t *testing.T) {
	props := `{"advanced":{"height":{"desktop":"80px","tablet":"48px","mobile":"24px"},"margin":{"desktop":{"bottom":"16px"}},"customClasses":["gap-fix"],"customId":"anchor-gap"}}`
	c, err := compile(t, spacerDoc(t, props))
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}

	wantHTML := `<div class="sky-c-sp1 gap-fix" id="anchor-gap"></div>`
	if c.HTML != wantHTML {
		t.Errorf("HTML 异常:\nwant %s\ngot  %s", wantHTML, c.HTML)
	}

	for _, want := range []string{
		"height: 80px",
		"@media (max-width: 1024px)",
		"height: 48px",
		"@media (max-width: 767px)",
		"height: 24px",
		"margin-bottom: 16px",
	} {
		if !strings.Contains(c.CSS, want) {
			t.Errorf("CSS 缺少 %q\n%s", want, c.CSS)
		}
	}
}

func TestSpacerValidate(t *testing.T) {
	cases := []struct{ name, props, want string }{
		{"高度注入", `{"advanced":{"height":{"desktop":"1px}body{x:1}"}}}`, "无效的高度"},
		{"Advanced 非法 class", `{"advanced":{"customClasses":["sky-evil"]}}`, "sky- 保留前缀"},

		{"Advanced 非法透明度", `{"advanced":{"opacity":150}}`, "超出上限"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := compile(t, spacerDoc(t, tc.props))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("期望错误含 %q，实际: %v", tc.want, err)
			}
		})
	}

	t.Run("叶子约束", func(t *testing.T) {
		doc := `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"sp1","type":"core.spacer","props":{},"children":[{"id":"c1","type":"core.spacer","props":{}}]}]}`
		_, err := compile(t, mustParse(t, doc))
		if err == nil || !strings.Contains(err.Error(), "叶子节点") {
			t.Errorf("期望叶子节点错误，实际: %v", err)
		}
	})

	t.Run("ID查重", func(t *testing.T) {
		doc := `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"sp1","type":"core.spacer","props":{}},{"id":"sp1","type":"core.spacer","props":{}}]}`
		_, err := compile(t, mustParse(t, doc))
		if err == nil || !strings.Contains(err.Error(), "ID 重复") {
			t.Errorf("期望 ID 重复错误，实际: %v", err)
		}
	})
}

func TestSpacerDeterministic(t *testing.T) {
	props := `{"advanced":{"height":{"desktop":"40px"}}}`
	c1, err := compile(t, spacerDoc(t, props))
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	c2, err := compile(t, spacerDoc(t, props))
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	if c1.HTML != c2.HTML || c1.CSS != c2.CSS {
		t.Error("同一文档两次编译输出不一致")
	}
}
