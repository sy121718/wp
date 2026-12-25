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

// NormalizeRequestLang 把请求级语言标记（Cookie / 查询参数 / Accept-Language）
// 归一为本仓受支持的标准语言代码；无法识别或超长时返回 fallback。
func NormalizeRequestLang(raw, fallback string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 10 {
		return fallback
	}
	lower := strings.ToLower(raw)
	switch lower {
	case "zh", "zh-cn", "zh_cn", "zh-hans":
		return "zh-CN"
	case "en", "en-us", "en_us", "en-gb":
		return "en-US"
	default:
		return fallback
	}
}
