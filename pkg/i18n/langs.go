package i18n

import (
	"sort"
	"strings"
)

var langLabels = map[string]string{
	"zh-CN": "简体中文",
	"zh-TW": "繁體中文",
	"en-US": "English",
	"en-GB": "English (UK)",
	"ja":    "日本語",
	"ko":    "한국어",
	"fr":    "Français",
	"de":    "Deutsch",
	"es":    "Español",
	"pt-BR": "Português (BR)",
	"ru":    "Русский",
	"ar":    "العربية",
}

func AvailableLangs() []string {
	out := cache.availableLangs()
	if len(out) == 0 {
		return []string{"zh-CN", "en-US"}
	}
	sort.Strings(out)
	return out
}

func LangLabel(lang string) string {
	lang = strings.TrimSpace(lang)
	if v, ok := langLabels[lang]; ok {
		return v
	}
	return lang
}
