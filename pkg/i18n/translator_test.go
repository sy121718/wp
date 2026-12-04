package i18n

import (
	"strings"
	"testing"
)

func injectTranslatorDataB(b *testing.B) {
	b.Helper()
	InjectForTest(map[string]map[string]string{
		"navHome": {"zh-CN": "首页", "en-US": "Home"},
	}, map[string]int{})
	b.Cleanup(func() { InjectForTest(nil, nil) })
}

func injectTranslatorData(t *testing.T) {
	t.Helper()
	InjectForTest(map[string]map[string]string{
		"navHome":    {"zh-CN": "首页", "en-US": "Home"},
		"onlyZh":     {"zh-CN": "只有中文"},
		"onlyBase":   {"zh": "主语言兜底"},
		"plural":     {"en-US": "items", "zh-CN": "项目"},
		"plural.one": {"en-US": "item"},
		"pluralCnt":  {"zh-CN": "共 {count} 项，{name} 负责"},
		"inject":     {"zh-CN": "值={value}"},
	}, map[string]int{})
	t.Cleanup(func() { InjectForTest(nil, nil) })
}

func TestTranslatorDeterministicFallback(t *testing.T) {
	injectTranslatorData(t)

	// 同一份数据、同一语言，连续 100 次结果必须完全一致（旧实现在 map 上取第一个语言）。
	first := TranslatorFor("en-GB").T("onlyZh", "")
	if first != "只有中文" {
		t.Fatalf("en-GB 回退应落到默认语言 zh-CN，得到 %q", first)
	}
	for i := 0; i < 100; i++ {
		if got := TranslatorFor("en-GB").T("onlyZh", ""); got != first {
			t.Fatalf("第 %d 次回退结果漂移: %q != %q", i, got, first)
		}
	}

	// zh-Hant 先走别名 zh-CN，再走默认语言。
	if got := TranslatorFor("zh-Hant").T("navHome", ""); got != "首页" {
		t.Fatalf("zh-Hant 应命中 zh-CN 词条，得到 %q", got)
	}
}

func TestTranslatorExactLangWinsOverDefault(t *testing.T) {
	injectTranslatorData(t)
	if got := TranslatorFor("en-US").T("navHome", ""); got != "Home" {
		t.Fatalf("精确语言应优先，得到 %q", got)
	}
}

func TestTranslatorFallsBackToProvidedFallbackThenKey(t *testing.T) {
	injectTranslatorData(t)
	tr := TranslatorFor("en-US")
	if got := tr.T("missingKey", "兜底"); got != "兜底" {
		t.Fatalf("缺词应回落到 fallback，得到 %q", got)
	}
	if got := tr.T("missingKey", ""); got != "missingKey" {
		t.Fatalf("无 fallback 时返回 key，得到 %q", got)
	}
}

func TestTranslatorBaseLanguageFallback(t *testing.T) {
	injectTranslatorData(t)
	if got := TranslatorFor("zh-HK").T("onlyBase", ""); got != "主语言兜底" {
		t.Fatalf("地区语言应回退到主语言，得到 %q", got)
	}
}

// 参数值里含 {other} 时绝不能被二次替换（注入防护）。
func TestFillNamedPlaceholdersNoSecondPass(t *testing.T) {
	out, ok := FillNamedPlaceholders("{a} 与 {b}", map[string]string{
		"a": "{b}",
		"b": "B",
	})
	if !ok {
		t.Fatal("参数齐全应返回 ok")
	}
	if want := "{b} 与 B"; out != want {
		t.Fatalf("不得二次替换，得到 %q，期望 %q", out, want)
	}
}

func TestFillNamedPlaceholdersMissingParam(t *testing.T) {
	out, ok := FillNamedPlaceholders("你好 {name}", map[string]string{})
	if ok {
		t.Fatal("缺参必须返回 ok=false")
	}
	if !strings.Contains(out, "{name}") {
		t.Fatalf("缺参时原文应保留占位符，得到 %q", out)
	}

	// 非法形态按普通文本保留，不算占位符。
	if _, ok := FillNamedPlaceholders("{} 与 {a b}", nil); !ok {
		t.Fatal("非法占位符形态不应判为缺参")
	}
}

func TestTranslatorPlural(t *testing.T) {
	injectTranslatorData(t)
	tr := TranslatorFor("en-US")
	if got := tr.Plural("plural", "items", 1, nil); got != "item" {
		t.Fatalf("单数形态 = %q，期望 item", got)
	}
	if got := tr.Plural("plural", "items", 3, nil); got != "items" {
		t.Fatalf("复数形态 = %q，期望 items", got)
	}

	zh := TranslatorFor("zh-CN")
	if got := zh.Plural("pluralCnt", "", 5, map[string]string{"name": "阿吉"}); got != "共 5 项，阿吉 负责" {
		t.Fatalf("计数与具名参数替换 = %q", got)
	}
	// 缺参回落到 fallback。
	if got := zh.Plural("pluralCnt", "兜底句", 2, nil); got != "兜底句" {
		t.Fatalf("缺参应回落 fallback，得到 %q", got)
	}
}

func TestTranslateFuncBindsLangOnce(t *testing.T) {
	injectTranslatorData(t)
	tr := TranslateFunc("en-US")
	if got := tr("navHome", ""); got != "Home" {
		t.Fatalf("TranslateFunc 结果 = %q", got)
	}
	if got := Translate("navHome", "", "zh-CN"); got != "首页" {
		t.Fatalf("Translate 结果 = %q", got)
	}
}

// BenchmarkTranslatorT 是倒排合并词表后的单哈希取词路径（目标 0 alloc）。
func BenchmarkTranslatorT(b *testing.B) {
	injectTranslatorDataB(b)
	tr := TranslatorFor("en-US")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if got := tr.T("navHome", ""); got != "Home" {
			b.Fatalf("基准应命中，得到 %q", got)
		}
	}
}

// BenchmarkMemoryCacheGetPath 是 Get 的双表路径（含 httpCode 与回退链），用于对比。
func BenchmarkMemoryCacheGetPath(b *testing.B) {
	injectTranslatorDataB(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if res := Get("navHome", "en-US"); res.Value != "Home" {
			b.Fatalf("基准应命中，得到 %q", res.Value)
		}
	}
}
