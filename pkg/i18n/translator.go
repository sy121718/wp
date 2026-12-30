package i18n

import (
	"maps"
	"strconv"
	"strings"
)

// Translator 是绑定了语言的取词器值对象。
//
// 一次请求只构造一次（TranslatorFor），之后每次 T(key, fallback) 都是
// 对一张扁平表的单次哈希查找：不抢锁、不拷贝 map、不再逐语言试探。
// dict 由快照在发布时预构建（语言回退链已合并进去），所以 T 本身零分配。
type Translator struct {
	lang string
	dict map[string]string
}

// TranslatorFor 返回绑定 lang 的取词器；lang 为空时用默认语言。
func TranslatorFor(lang string) Translator {
	snap := cache.snapshot()
	lang = normalizeLang(lang)
	return Translator{lang: lang, dict: snap.mergedFor(lang)}
}

// Lang 返回规范化后的语言。
func (t Translator) Lang() string { return t.lang }

// Has 报告词库里是否有该 key（不含默认语言的兜底 key 本身）。
func (t Translator) Has(key string) bool {
	_, ok := t.dict[strings.TrimSpace(key)]
	return ok
}

// T 取词：命中返回译文，未命中返回 fallback，fallback 也为空时返回 key。
//
// 与 Translate 的差别只有性能与「不做 httpCode 查询」；文案语义完全一致。
func (t Translator) T(key, fallback string) string {
	key = strings.TrimSpace(key)
	if key == "" {
		return fallback
	}
	if v, ok := t.dict[key]; ok && v != "" && v != key {
		return v
	}
	if fallback != "" {
		return fallback
	}
	return key
}

// Plural 取复数形态：count==1 用 "<key>.one"，其余用 "<key>.other"，
// 两者都不存在时回落到 key 本身。替换参数时 count 会自动以 {count} 提供。
func (t Translator) Plural(key, fallback string, count int, params map[string]string) string {
	suffix := ".other"
	if count == 1 {
		suffix = ".one"
	}
	if v, ok := t.dict[strings.TrimSpace(key)+suffix]; ok && v != "" {
		return t.fill(v, fallback, count, params)
	}
	return t.fill(t.T(key, fallback), fallback, count, params)
}

func (t Translator) fill(text, fallback string, count int, params map[string]string) string {
	merged := make(map[string]string, len(params)+1)
	for k, v := range params {
		merged[k] = v
	}
	if _, ok := merged["count"]; !ok {
		merged["count"] = strconv.Itoa(count)
	}
	if filled, ok := FillNamedPlaceholders(text, merged); ok {
		return filled
	}
	if filled, ok := FillNamedPlaceholders(fallback, merged); ok {
		return filled
	}
	return fallback
}

// normalizeLang 规范化语言标签；空串回落到默认语言。
func normalizeLang(lang string) string {
	lang = strings.TrimSpace(lang)
	if lang == "" {
		if def := strings.TrimSpace(GetDefaultLang()); def != "" {
			return def
		}
		return "zh-CN"
	}
	return lang
}

// langAliases 把地区变体折到本仓实际维护的语言上。
var langAliases = map[string]string{
	"zh-Hant": "zh-CN",
	"zh-TW":   "zh-CN",
	"zh-HK":   "zh-CN",
	"zh-MO":   "zh-CN",
	"en-GB":   "en-US",
	"en-AU":   "en-US",
	"en-CA":   "en-US",
	"pt-PT":   "pt-BR",
}

// 固定长度的回退链保留优先级。空项跳过，缺词时也无需分配切片。
func fallbackChainWithDefault(lang, def string) [4]string {
	lang = normalizeLang(lang)
	return [4]string{lang, langAliases[lang], baseLang(lang), strings.TrimSpace(def)}
}

// baseLang 返回主语言标签（zh-CN → zh），没有地区部分时返回空串。
func baseLang(lang string) string {
	if i := strings.IndexByte(lang, '-'); i > 0 {
		return lang[:i]
	}
	if i := strings.IndexByte(lang, '_'); i > 0 {
		return lang[:i]
	}
	return ""
}

// mergedFor 返回该语言在回退链上合并后的扁平词表（越靠前优先级越高）。
// 快照发布时已经为所有已知语言预先合并，这里只做一次查表。
func (s *i18nSnapshot) mergedFor(lang string) map[string]string {
	if s == nil {
		return nil
	}
	if dict, ok := s.merged[lang]; ok {
		return dict
	}
	return s.merged[strings.TrimSpace(GetDefaultLang())]
}

// 取词器忽略语言标签两端的空白，精确查询仍保留原始标签。
func normalizedTables(byLang map[string]map[string]string) map[string]map[string]string {
	tables := maps.Clone(byLang)
	for name, source := range byLang {
		lang := strings.TrimSpace(name)
		if lang == name {
			continue
		}
		delete(tables, name)
		dict := maps.Clone(source)
		for key, value := range tables[lang] {
			if value != "" {
				dict[key] = value
			}
		}
		tables[lang] = dict
	}
	return tables
}

// buildMerged 只在删除空译文或从其他语言补词时复制数据。
// 精确命中空串时 Get 保留原值，取词器则按原规则忽略空译文后再回退。
func buildMerged(byLang map[string]map[string]string, def string) map[string]map[string]string {
	byLang = normalizedTables(byLang)
	merged := make(map[string]map[string]string, len(byLang))
	for lang, source := range byLang {
		if lang == "" {
			continue
		}
		dict := source
		copied := false
		for key, value := range source {
			if value == "" {
				if !copied {
					dict = maps.Clone(source)
					copied = true
				}
				delete(dict, key)
			}
		}
		if len(dict) == 0 {
			continue
		}
		for _, candidate := range fallbackChainWithDefault(lang, def) {
			if candidate == "" || candidate == lang {
				continue
			}
			for key, v := range byLang[candidate] {
				if v == "" || dict[key] != "" {
					continue
				}
				if !copied {
					dict = maps.Clone(source)
					copied = true
				}
				dict[key] = v
			}
		}
		merged[lang] = dict
	}
	return merged
}
