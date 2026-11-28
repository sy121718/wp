package core

import (
	"strings"
	"testing"
)

// TestComponentCSSRejectsUnsafeDeclarations 钉住声明闸门：
// 属性不在白名单、值里能提前结束声明/规则块的字符都必须报错。
func TestComponentCSSRejectsUnsafeDeclarations(t *testing.T) {
	cases := []struct {
		name string
		src  string
		vars map[string]string
	}{
		{"值里注入规则", "& { color: {{v}}; }", map[string]string{"v": "red;}body{display:none"}},
		{"值里闭合标签", "& { color: {{v}}; }", map[string]string{"v": "red</style>"}},
		{"属性名来自变量", "& { {{p}}: red; }", map[string]string{"p": "color}body{display:none"}},
		{"未知属性", "& { not-a-real-prop: 1; }", nil},
		{"值里不平衡引号", "& { font-family: {{v}}; }", map[string]string{"v": `"Segoe UI`}},
		{"值里不平衡括号", "& { background: {{v}}; }", map[string]string{"v": "url(/a.png"}},
		{"选择器里注入规则块", "& {{sel}} { color: red; }", map[string]string{"sel": "x{}"}},
		{"选择器里注入 at 规则", "& {{sel}} { color: red; }", map[string]string{"sel": "x @import url(a.css)"}},
		{"选择器里不平衡引号", "& {{sel}} { color: red; }", map[string]string{"sel": `x"] , body`}},
		{"全局选择器注入", "@global {{sel}} { color: red; }", map[string]string{"sel": "body{display:none"}},
		{"容器条件非法", "@container (width >= 999999999px) & { color: red }", nil},
		{"查询属性非法", "@theme sky-theme color red & { color: red }", nil},
		{"查询值非法", "@style sky-theme --sky-x a.b & { color: red }", map[string]string{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var b CSSBuckets
			if err := ApplyComponentCSSTmpl(&b, ".x", c.src, c.vars); err == nil {
				t.Errorf("应当报错却通过了：src=%q vars=%v\n产物:\n%s", c.src, c.vars, b.String())
			}
		})
	}
}

// TestComponentCSSAllowsLegitimateValues 钉住闸门不误伤存量合法形态：
// 带引号的字体名、带括号的值、自定义属性、厂商前缀、多声明变量与正常选择器都放行。
func TestComponentCSSAllowsLegitimateValues(t *testing.T) {
	const src = "& {\n" +
		"  font-family: system-ui, -apple-system, \"Segoe UI\", sans-serif;\n" +
		"  background-image: url({{img}});\n" +
		"  -webkit-line-clamp: {{clamp}};\n" +
		"  filter: brightness(1.08);\n" +
		"  --sky-local: 0deg;\n" +
		"  {{decls}}\n" +
		"}\n" +
		"& a[aria-label=\"{{label}}\"] > span {\n" +
		"  color: red;\n" +
		"}\n"
	vars := map[string]string{
		"img":   "/storage/2026/a.png",
		"clamp": "3",
		"decls": "padding-bottom: 10px; padding-top: 20px",
		"label": "Facebook",
	}
	var b CSSBuckets
	if err := ApplyComponentCSSTmpl(&b, ".x", src, vars); err != nil {
		t.Fatalf("合法样式被误伤: %v", err)
	}
	out := b.String()
	for _, want := range []string{
		`"Segoe UI"`,
		"url(/storage/2026/a.png)",
		"-webkit-line-clamp: 3",
		"filter: brightness(1.08)",
		"--sky-local: 0deg",
		"padding-bottom: 10px",
		"padding-top: 20px",
		`a[aria-label="Facebook"] > span`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("产物缺少 %q\n%s", want, out)
		}
	}
}

func TestComponentCSSDeclPropWhitelist(t *testing.T) {
	allowed := []string{"color", "padding-inline-start", "-webkit-line-clamp", "-ms-overflow-style", "--sky-count"}
	for _, prop := range allowed {
		if !isSafeDeclProp(prop) {
			t.Errorf("%q 应被放行", prop)
		}
	}
	denied := []string{"behavior", "expression", "-moz-binding", "custom-prop", "color}", "url"}
	for _, prop := range denied {
		if isSafeDeclProp(prop) {
			t.Errorf("%q 应被拒绝", prop)
		}
	}
}

func TestComponentCSSValueGuardKeepsKeyframesAndProperty(t *testing.T) {
	// 关键帧帧体与 @property 块不属于普通声明，合法语法（引号、尖括号）不能被误伤。
	const src = "@keyframes sky-x {\n  from { opacity: 0 }\n  to { opacity: 1 }\n}\n" +
		"@property --sky-count {\n  syntax: \"<integer>\";\n  initial-value: 0;\n  inherits: false;\n}\n"
	var b CSSBuckets
	if err := ApplyComponentCSS(&b, ".x", src); err != nil {
		t.Fatalf("关键帧/@property 被误伤: %v", err)
	}
}

func TestComponentCSSContainLayoutContract(t *testing.T) {
	for _, value := range []string{"layout", "size", "inline-size", "paint", "strict", "content", "none", "layout paint", "size layout", "var(--contain)", "layout !important", "LAYOUT", "layout/*x*/", "layout;}body{display:none", "layout</style>"} {
		t.Run(value, func(t *testing.T) {
			if err := validateCSSDecl("contain: " + value); (err == nil) != (value == "layout") {
				t.Fatalf("直接声明校验与精确 layout 契约不符: %q，err=%v", value, err)
			}
			var b CSSBuckets
			err := ApplyComponentCSSTmpl(&b, ".x", "& { contain: {{value}}; }", map[string]string{"value": value})
			if value == "layout" {
				if err != nil {
					t.Fatalf("layout被拒: %v", err)
				}
				if !strings.Contains(b.String(), "contain: layout;") {
					t.Fatal("缺少layout声明")
				}
			} else if err == nil {
				t.Fatalf("非目标contain值被放行: %q", value)
			}
		})
	}
}
