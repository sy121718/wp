package i18n

import "strings"

// Snapshot 固定当前语言和默认语言的词表，后续刷新不影响已经取得的闭包。
func Snapshot(lang string) func(key, fallback string) string {
	snap := cache.snapshot()
	def := GetDefaultLang()
	lang = strings.TrimSpace(lang)
	if lang == "" {
		lang = def
	}
	current, defaults := snap.byLang[lang], snap.byLang[def]
	return func(key, fallback string) string {
		key = strings.TrimSpace(key)
		if key == "" {
			return fallback
		}
		if v := current[key]; v != "" {
			return v
		}
		if v := defaults[key]; v != "" {
			return v
		}
		if fallback != "" {
			return fallback
		}
		return key
	}
}
