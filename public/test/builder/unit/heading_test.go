package unit

import (
	"strings"
	"testing"

	"go_wp/pkg/builder"
)

type mapResolver map[string]string

func (m mapResolver) ResolveString(field string) (string, error) {
	return m[field], nil
}

func headingDoc(t *testing.T, props string) *builder.Page {
	t.Helper()
	return mustParse(t, `{"settings":{"layout":{"mode":"full","mainLandmark":false}},"root":[{"id":"h1","type":"core.heading","props":`+props+`}]}`)
}

func TestHeadingStaticCompile(t *testing.T) {
	props := `{
		"text": "核心产品特性介绍",
		"tag": "h2",
		"align": {"desktop":"center","mobile":"left"},
		"transform": "uppercase",
		"decor": {"decoration": "underline", "decorationColor": "#f00"},
		"lineClamp": 2,
		"textShadowY": "1px",
		"textShadowBlur": "2px",
		"textShadowColor": "rgba(0,0,0,0.45)",
		"advanced": {
			"margin": {"desktop": {"bottom": "24px"}},
			"fontSize": {"desktop":"2rem","tablet":"1.75rem","mobile":"clamp(1.25rem, 4vw, 1.5rem)"},
			"lineHeight": {"desktop":"1.2"}, "fontWeight":{"desktop":"600"},
			"letterSpacing":"0.05em", "color":{"desktop":"var(--color-primary)"}
		}
	}`
	c, err := compile(t, headingDoc(t, props))
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}

	wantHTML := `<h2 class="sky-c-h1">核心产品特性介绍</h2>`
	if strings.TrimSpace(c.HTML) != wantHTML {
		t.Errorf("HTML 不符合单层语义标签:\nwant %q\ngot  %q", wantHTML, c.HTML)
	}

	for _, want := range []string{
		"font-size: 2rem",
		"line-height: 1.2",
		"text-align: center",
		"@media (max-width: 1024px)",
		"font-size: 1.75rem",
		"@media (max-width: 767px)",
		"font-size: clamp(1.25rem, 4vw, 1.5rem)",
		"font-weight: 600",
		"letter-spacing: 0.05em",
		"text-transform: uppercase",
		"text-decoration: underline #f00",
		"color: var(--color-primary)",
		"-webkit-line-clamp: 2",
		"text-shadow: 0 1px 2px rgba(0,0,0,0.45)",
		"margin-bottom: 24px",
	} {
		if !strings.Contains(c.CSS, want) {
			t.Errorf("CSS 缺少 %q\n%s", want, c.CSS)
		}
	}
}

func TestHeadingBindingCompile(t *testing.T) {
	resolver := mapResolver{"post.title": "2026 年度旗舰款无线降噪耳机"}
	props := `{"binding":{"field":"post.title","fallback":"默认标题"},"tag":"h1"}`

	c, err := compile(t, headingDoc(t, props), builder.WithContentResolver(resolver))
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	if !strings.Contains(c.HTML, ">2026 年度旗舰款无线降噪耳机</h1>") {
		t.Errorf("绑定值未静态填入: %s", c.HTML)
	}

	empty := mapResolver{"post.title": ""}
	c2, err := compile(t, headingDoc(t, props), builder.WithContentResolver(empty))
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	if !strings.Contains(c2.HTML, ">默认标题</h1>") {
		t.Errorf("Fallback 未生效: %s", c2.HTML)
	}
}

func TestHeadingBindingMissingResolver(t *testing.T) {
	props := `{"binding":{"field":"post.title"}}`
	_, err := compile(t, headingDoc(t, props))
	if err == nil || !strings.Contains(err.Error(), "内容解析器") {
		t.Errorf("缺少解析器应报错: %v", err)
	}
}

func TestHeadingXSS(t *testing.T) {
	props := `{"text":"<script>alert(1)</script>","tag":"h3"}`
	c, err := compile(t, headingDoc(t, props))
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	if strings.Contains(c.HTML, "<script>") {
		t.Errorf("文本未转义: %s", c.HTML)
	}
	if !strings.Contains(c.HTML, "&lt;script&gt;") {
		t.Errorf("转义输出异常: %s", c.HTML)
	}
}

func TestHeadingValidateErrors(t *testing.T) {
	cases := []struct{ name, props, want string }{
		{"无内容", `{"tag":"h2"}`, "必须提供静态文本或 CMS 绑定"},
		{"非法标签", `{"text":"x","tag":"p"}`, "不在选项内"},
		{"非法字号", `{"text":"x","advanced":{"fontSize":{"desktop":"2url"}}}`, "无效的"},
		{"非法对齐", `{"text":"x","align":{"desktop":"middle"}}`, "无效的"},
		{"非法字重", `{"text":"x","advanced":{"fontWeight":{"desktop":"bolder"}}}`, "字重"},
		{"非法转换", `{"text":"x","transform":"titlecase"}`, "不在选项内"},
		{"非法装饰", `{"text":"x","decor":{"decoration":"blink"}}`, "不在选项内"},
		{"非法颜色", `{"text":"x","advanced":{"color":{"desktop":"red}body{y:1}"}}}`, "无效"},
		{"截断越界", `{"text":"x","lineClamp":9}`, "超出上限 6"},
		{"非法文字阴影", `{"text":"x","textShadowX":"1px;color:red"}`, "值非法"},
		{"非法绑定路径", `{"binding":{"field":"Post.Title"}}`, "无效的绑定字段路径"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := compile(t, headingDoc(t, tc.props), builder.WithCompileMode(builder.CompileModePublish))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("期望错误含 %q，实际: %v", tc.want, err)
			}
		})
	}

	t.Run("带子节点", func(t *testing.T) {
		doc := `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"h1","type":"core.heading","props":{"text":"x"},"children":[{"id":"c1","type":"core.heading","props":{"text":"y"}}]}]}`
		_, err := compile(t, mustParse(t, doc))
		if err == nil || !strings.Contains(err.Error(), "叶子节点") {
			t.Errorf("期望叶子节点错误，实际: %v", err)
		}
	})
}

func TestHeadingWeightNumeric(t *testing.T) {
	c, err := compile(t, headingDoc(t, `{"text":"x","advanced":{"fontWeight":{"desktop":"800"}}}`))
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	if !strings.Contains(c.CSS, "font-weight: 800") {
		t.Errorf("数值字重未生效:\n%s", c.CSS)
	}
}

func TestHeadingDefaultTag(t *testing.T) {
	c, err := compile(t, headingDoc(t, `{"text":"标题"}`))
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	if !strings.HasPrefix(c.HTML, "<h2") {
		t.Errorf("默认标签应为 h2: %s", c.HTML)
	}
}
