package i18n

func Translate(key, fallback, lang string) string {
	return TranslatorFor(lang).T(key, fallback)
}

// TranslateFunc 返回绑定语言的取词函数：语言解析与词表查找只做一次。
func TranslateFunc(lang string) func(key, fallback string) string {
	tr := TranslatorFor(lang)
	return tr.T
}
