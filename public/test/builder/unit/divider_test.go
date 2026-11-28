package unit

import (
	"context"
	"strings"
	"testing"

	"go_wp/pkg/builder"
	"go_wp/pkg/i18n"
)

func dividerDoc(t *testing.T, props string) *builder.Page {
	t.Helper()
	return mustParse(t, `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"d1","type":"core.divider","props":`+props+`}]}`)
}

func TestDividerPlain(t *testing.T) {
	props := `{"style":"dashed","weight":"2px","color":"var(--color-border)","align":"center","advanced":{"width":{"desktop":"80%","mobile":"100%"},"margin":{"desktop":{"top":"24px","bottom":"24px"}}}}`
	c, err := compile(t, dividerDoc(t, props))
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	if !strings.Contains(c.HTML, `<hr class="sky-c-d1"/>`) && !strings.Contains(c.HTML, `<hr class="sky-c-d1" />`) {
		t.Errorf("纯线应输出单层 hr: %s", c.HTML)
	}
	for _, want := range []string{
		"border-top: 2px dashed var(--color-border)",
		"width: 80%",
		"margin-left: auto", "margin-right: auto",
		"@media (max-width: 767px)",
		"width: 100%",
		"margin-top: 24px", "margin-bottom: 24px",
	} {
		if !strings.Contains(c.CSS, want) {
			t.Errorf("CSS 缺少 %q\n%s", want, c.CSS)
		}
	}
}

func TestDividerTextInset(t *testing.T) {
	props := `{"inset":{"kind":"text","text":"或者","fontSize":"0.75rem","fontWeight":"500","color":"#9ca3af","spacing":"12px","position":"left"}}`
	c, err := compile(t, dividerDoc(t, props))
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	for _, want := range []string{
		`<span class="dt-line"></span>`,
		`<span class="dt-inset dt-inset-text">或者</span>`,
		"display: flex",
		"flex: 0.5",
		"flex: 1.5",
		"padding: 0 12px",
		"font-size: 0.75rem", "font-weight: 500", "color: #9ca3af",
	} {
		if !strings.Contains(c.HTML, want) && !strings.Contains(c.CSS, want) {
			t.Errorf("输出缺少 %q", want)
		}
	}
}

func TestDividerIconInset(t *testing.T) {
	props := `{"inset":{"kind":"icon","iconName":"star"}}`
	c, err := compile(t, dividerDoc(t, props))
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	if !strings.Contains(c.HTML, "<svg") || !strings.Contains(c.HTML, `class="dt-inset"`) {
		t.Errorf("图标嵌入异常: %s", c.HTML)
	}
	if !strings.Contains(c.HTML, "<circle") && !strings.Contains(c.HTML, "<path") {
		t.Errorf("star 图标路径缺失: %s", c.HTML)
	}
}

func TestDividerValidate(t *testing.T) {
	cases := []struct{ name, props, want string }{
		{"文本嵌入缺文案", `{"inset":{"kind":"text"}}`, "文本嵌入必须提供文案"},
		// 图标白名单由 ct 声明的 select 选项在控件校验阶段拦住，错误信息直接给出有效值。
		{"非法内置图标", `{"inset":{"kind":"icon","iconName":"hacker"}}`, "不在选项内"},
		{"非法线粗注入", `{"weight":"1px}body{x:1}"}`, "值非法"},
		{"非法颜色注入", `{"color":"red}body{y:1}"}`, "值非法"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := compile(t, dividerDoc(t, tc.props))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("期望错误含 %q，实际: %v", tc.want, err)
			}
		})
	}
}

func TestDividerDeterministic(t *testing.T) {
	props := `{"inset":{"kind":"text","text":"OR"},"advanced":{"width":{"desktop":"60%"}}}`
	c1, err := compile(t, dividerDoc(t, props))
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	c2, err := compile(t, dividerDoc(t, props))
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	if c1.HTML != c2.HTML || c1.CSS != c2.CSS {
		t.Error("同一文档两次编译输出不一致")
	}
}

// dividerContentStore 只回一条 divider 文案译文：用来确认 Translatable 声明的扁平
// 字段名 text 能命中嵌套值路径 inset.text（渲染落点在 .dt-inset-text 里）。
type dividerContentStore struct{}

func (dividerContentStore) LoadTargets(_ context.Context, _ string, hashes []string) (map[string]string, error) {
	out := map[string]string{}
	for _, h := range hashes {
		out[i18n.ContentIndexKey(h, "core.divider.text")] = "Or"
	}
	return out, nil
}

func TestDividerInsetTranslationLandsInInset(t *testing.T) {
	page := dividerDoc(t, `{"inset":{"kind":"text","text":"或者"}}`)
	cands := builder.CollectContentCandidates(page)
	if len(cands) != 1 || cands[0].Context != "core.divider.text" || cands[0].Source != "或者" {
		t.Fatalf("内容候选 = %+v，期望只有 core.divider.text ← 或者", cands)
	}

	translator := i18n.NewContentTranslatorWith(context.Background(), dividerContentStore{}, "en-US",
		builder.ContentHashes(cands))
	c, err := compile(t, page, builder.WithLanguage("en-US"), builder.WithContentTranslator(translator))
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	if !strings.Contains(c.HTML, `<span class="dt-inset dt-inset-text">Or</span>`) {
		t.Fatalf("译文未落到嵌入文案节点: %s", c.HTML)
	}
	if strings.Contains(c.HTML, "或者") {
		t.Fatalf("en-US 产物不应保留原文: %s", c.HTML)
	}
}
