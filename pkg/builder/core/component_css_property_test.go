package core

import (
	"strings"
	"testing"
)

// @property 的 descriptor 必须写成「name: value;」。缺分号时浏览器丢弃整条规则，
// 自定义属性不会被注册（计数 / 角度插值静默失效），而样式源本身解析通过——
// 所以必须在编译期拦住，不能等产物到浏览器里才发现。
func TestComponentCSSPropertyRejectsMalformedDescriptor(t *testing.T) {
	invalid := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "整数属性三条 descriptor 全缺分号",
			src:  "@property --sky-count {\n  syntax: \"<integer>\"\n  initial-value: 0\n  inherits: false\n}",
			want: "必须以分号结尾",
		},
		{
			name: "最后一条缺分号",
			src:  "@property --sky-count {\n  syntax: \"<integer>\";\n  initial-value: 0;\n  inherits: false\n}",
			want: "必须以分号结尾",
		},
		{
			name: "descriptor 名拼错",
			src:  "@property --sky-count {\n  syntx: \"<integer>\";\n}",
			want: "不是合法的 @property descriptor",
		},
		{
			name: "缺冒号",
			src:  "@property --sky-count {\n  syntax \"<integer>\";\n}",
			want: "name: value",
		},
		{
			name: "值为空",
			src:  "@property --sky-count {\n  initial-value: ;\n}",
			want: "name: value",
		},
	}
	for _, c := range invalid {
		t.Run(c.name, func(t *testing.T) {
			var b CSSBuckets
			err := ApplyComponentCSS(&b, ".x", c.src)
			if err == nil {
				t.Fatalf("应当报错却通过了\n源:\n%s\n产物:\n%s", c.src, b.TopLevelCSS())
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("错误文案缺少 %q，got: %v", c.want, err)
			}
			if strings.Contains(err.Error(), "@property") && !strings.Contains(err.Error(), "第 1 行") {
				t.Errorf("错误应带样式源行号，got: %v", err)
			}
			if b.TopLevelCSS() != "" {
				t.Errorf("非法 @property 不该进产物:\n%s", b.TopLevelCSS())
			}
		})
	}
}

func TestComponentCSSPropertyAcceptsLegalDescriptor(t *testing.T) {
	const src = "@property --sky-count {\n  syntax: \"<integer>\";\n  initial-value: 0;\n  inherits: false;\n}"
	var b CSSBuckets
	if err := ApplyComponentCSS(&b, ".x", src); err != nil {
		t.Fatalf("合法 descriptor 被拒: %v", err)
	}
	for _, want := range []string{"syntax: \"<integer>\";", "initial-value: 0;", "inherits: false;"} {
		if !strings.Contains(b.TopLevelCSS(), want) {
			t.Errorf("注册块缺少 %q\n%s", want, b.TopLevelCSS())
		}
	}
}

// BorderFlowAngleProperty 是手写常量（不经样式源解析），同样必须是合法注册块，
// 否则边框流动动画里的 --sky-flow-angle 不会被注册成 <angle>，角度插值退化成离散跳变。
func TestBorderFlowAnglePropertyWellFormed(t *testing.T) {
	for _, line := range strings.Split(strings.TrimSpace(strings.TrimSuffix(BorderFlowAngleProperty, "}")), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "@property") {
			continue
		}
		if !strings.HasSuffix(line, ";") {
			t.Errorf("descriptor 缺分号: %q\n%s", line, BorderFlowAngleProperty)
		}
	}
	var b CSSBuckets
	if err := ApplyComponentCSS(&b, ".x", BorderFlowAngleProperty); err != nil {
		t.Fatalf("BorderFlowAngleProperty 不是合法的 @property 源: %v", err)
	}
	if !strings.Contains(b.TopLevelCSS(), "inherits: false;") {
		t.Errorf("注册块未进顶层:\n%s", b.TopLevelCSS())
	}
}
