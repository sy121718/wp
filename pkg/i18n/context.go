package i18n

import "context"

// translatorCtxKey 是 Translator 在请求 context 上的键。
type translatorCtxKey struct{}

// WithTranslator 把取词器挂到请求 context 上。
//
// 入口只构造一次 Translator（按请求语言），下游（模板函数、service、错误出口）
// 从同一个 context 取用，避免每层各自解析语言、各自建词表。
func WithTranslator(ctx context.Context, tr Translator) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, translatorCtxKey{}, tr)
}

// TranslatorFromContext 取请求级的取词器；没有挂载时返回 false。
func TranslatorFromContext(ctx context.Context) (Translator, bool) {
	if ctx == nil {
		return Translator{}, false
	}
	tr, ok := ctx.Value(translatorCtxKey{}).(Translator)
	return tr, ok
}

// TranslatorFromContextOrLang 取请求级取词器，没有就用 lang 现构一个。
//
// 这是「ctx 直通、缺失才回落到显式语言」的统一入口，调用方不用自己判空。
func TranslatorFromContextOrLang(ctx context.Context, lang string) Translator {
	if tr, ok := TranslatorFromContext(ctx); ok {
		return tr
	}
	return TranslatorFor(lang)
}
