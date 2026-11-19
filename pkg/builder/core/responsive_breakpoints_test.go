package core

import (
	"strings"
	"testing"
)

// 每节点断点覆盖体系的行为测试：AdvancedProps 的三档分桶（desktop 默认 /
// tablet ≤1024px / mobile ≤767px）是全部组件共享的断点契约 —— 之前零覆盖。
// 判据：desktop 声明不进媒体查询；tablet/mobile 各自只出现在对应断点；
// 未覆盖的档位不输出任何字节；dangerous 声明被丢弃。
func advancedCSSTestBuckets(a *AdvancedProps) string {
	b := &CSSBuckets{}
	sel := "." + NodeClass("n1")
	CompileAdvanced(sel, a, b)
	return b.String()
}

func TestAdvancedBreakpointsThreeBuckets(t *testing.T) {
	css := advancedCSSTestBuckets(&AdvancedProps{
		Margin: ResponsiveSpacing{
			Desktop: Spacing{Top: "10px"},
			Tablet:  Spacing{Top: "6px"},
			Mobile:  Spacing{Top: "4px"},
		},
		TabletCSS: "margin-bottom: 8px",
		MobileCSS: "margin-bottom: 4px; padding: 2px",
		HideOn:    HideOn{Mobile: true},
	})

	// 三档各自出现且只出现在自己的块里。
	if !strings.Contains(css, "margin-top: 10px") {
		t.Fatalf("desktop 声明丢失:\n%s", css)
	}
	if !strings.Contains(css, "@media (max-width: 1024px)") || !strings.Contains(css, "@media (max-width: 767px)") {
		t.Fatalf("tablet/mobile 媒体查询丢失:\n%s", css)
	}

	tabletBlock := blockOf(css, "@media (max-width: 1024px)")
	mobileBlock := blockOf(css, "@media (max-width: 767px)")
	if !strings.Contains(tabletBlock, "margin-top: 6px") || !strings.Contains(tabletBlock, "margin-bottom: 8px") {
		t.Fatalf("tablet 桶应含 margin-top:6px 与 tabletCss 覆盖:\n%s", tabletBlock)
	}
	if !strings.Contains(mobileBlock, "margin-top: 4px") || !strings.Contains(mobileBlock, "margin-bottom: 4px") || !strings.Contains(mobileBlock, "padding: 2px") {
		t.Fatalf("mobile 桶应含自己的覆盖与 HideOn:\n%s", mobileBlock)
	}
	if !strings.Contains(mobileBlock, "display: none") {
		t.Fatalf("HideOn.Mobile 应输出 display:none:\n%s", mobileBlock)
	}
	if strings.Contains(css, "display: none") && strings.Contains(blockOf(css, "@media (max-width: 1024px)"), "display: none") {
		t.Fatal("HideOn 只声明 mobile 时 tablet 桶不应有 display:none")
	}

	// desktop 声明绝不能落进媒体查询块。
	if strings.Contains(tabletBlock, "margin-top: 10px") || strings.Contains(mobileBlock, "margin-top: 10px") {
		t.Fatalf("desktop 声明泄漏进断点桶:\n%s", css)
	}
}

func TestAdvancedBreakpointsEmptyOutputsNothing(t *testing.T) {
	// 只有 desktop 值时不产生任何媒体查询 —— 断点桶为空即零字节。
	css := advancedCSSTestBuckets(&AdvancedProps{
		Margin: ResponsiveSpacing{Desktop: Spacing{Top: "10px"}},
	})
	if strings.Contains(css, "@media") {
		t.Fatalf("未覆盖断点不应输出媒体查询:\n%s", css)
	}
	if !strings.Contains(css, "margin-top: 10px") {
		t.Fatalf("desktop 声明应存在:\n%s", css)
	}

	// 完全空：零输出。
	if out := advancedCSSTestBuckets(&AdvancedProps{}); strings.TrimSpace(out) != "" {
		t.Fatalf("空 AdvancedProps 应零输出:\n%s", out)
	}
}

func TestAdvancedBreakpointsDangerousDeclsDropped(t *testing.T) {
	// 断点覆盖声明走 IsSafeCSSDecls 同一条安全线：expression/url()/@import 丢弃。
	css := advancedCSSTestBuckets(&AdvancedProps{
		MobileCSS: "background: url(https://evil.test/x.png); color: red; width: expression(alert(1))",
	})
	mobile := blockOf(css, "@media (max-width: 767px)")
	if !strings.Contains(mobile, "color: red") {
		t.Fatalf("安全声明应保留:\n%s", mobile)
	}
	for _, bad := range []string{"url(", "expression"} {
		if strings.Contains(mobile, bad) {
			t.Fatalf("危险声明 %q 应被丢弃:\n%s", bad, mobile)
		}
	}
}

func TestResponsiveSpacingFallback(t *testing.T) {
	// 档位回退语义：只声明 desktop 时 tablet/mobile 不输出（不继承也不报错），
	// 各档显式空串视为未声明。
	css := advancedCSSTestBuckets(&AdvancedProps{
		Margin: ResponsiveSpacing{Desktop: Spacing{Top: "10px"}, Tablet: Spacing{}},
	})
	if strings.Contains(css, "@media") {
		t.Fatalf("空 tablet 档不应产生媒体查询:\n%s", css)
	}
}

// blockOf 取第一个匹配块的花括号体（media query 单层嵌套够用）。
func blockOf(css, marker string) string {
	i := strings.Index(css, marker)
	if i < 0 {
		return ""
	}
	rest := css[i:]
	start := strings.Index(rest, "{")
	if start < 0 {
		return ""
	}
	depth := 0
	for j := start; j < len(rest); j++ {
		switch rest[j] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return rest[start+1 : j]
			}
		}
	}
	return rest[start+1:]
}
