package i18n

import (
	"context"
	"testing"
)

func TestWithTranslatorRoundTrip(t *testing.T) {
	injectTranslatorData(t)
	tr := TranslatorFor("en-US")
	ctx := WithTranslator(context.Background(), tr)

	got, ok := TranslatorFromContext(ctx)
	if !ok {
		t.Fatal("context 里应有取词器")
	}
	if got.T("navHome", "") != "Home" {
		t.Fatalf("取词结果 = %q", got.T("navHome", ""))
	}
}

func TestTranslatorFromContextMissing(t *testing.T) {
	if _, ok := TranslatorFromContext(context.Background()); ok {
		t.Fatal("未挂载时不应返回 true")
	}
	if _, ok := TranslatorFromContext(nil); ok {
		t.Fatal("nil context 不应 panic 且返回 false")
	}
}

func TestTranslatorFromContextOrLangFallback(t *testing.T) {
	injectTranslatorData(t)

	// 无 ctx 取词器时按显式语言现构。
	if got := TranslatorFromContextOrLang(context.Background(), "zh-CN").T("navHome", ""); got != "首页" {
		t.Fatalf("显式语言回落结果 = %q", got)
	}

	// 有 ctx 取词器时以 ctx 为准，忽略传入语言。
	ctx := WithTranslator(context.Background(), TranslatorFor("en-US"))
	if got := TranslatorFromContextOrLang(ctx, "zh-CN").T("navHome", ""); got != "Home" {
		t.Fatalf("ctx 应优先，得到 %q", got)
	}
}
