package i18n

import "strings"

type frozenCache struct {
	data        map[string]map[string]string
	defaultLang string
}

// freeze 拿一份不可变快照：Snapshot 之后词库再更新也不会影响已发出的取词闭包。
func (c *MemoryCache) freeze() *frozenCache {
	snap := c.snapshot()
	return &frozenCache{data: snap.data, defaultLang: GetDefaultLang()}
}

func (f *frozenCache) translate(key, fallback, lang string) string {
	key = strings.TrimSpace(key)
	if key == "" {
		if fallback != "" {
			return fallback
		}
		return key
	}
	if m, ok := f.data[key]; ok {
		if v, ok := m[lang]; ok && v != "" {
			return v
		}
		if v, ok := m[f.defaultLang]; ok && v != "" {
			return v
		}
	}
	if fallback != "" {
		return fallback
	}
	return key
}

func Snapshot(lang string) func(key, fallback string) string {
	f := cache.freeze()
	lang = strings.TrimSpace(lang)
	if lang == "" {
		lang = f.defaultLang
	}
	return func(key, fallback string) string {
		return f.translate(key, fallback, lang)
	}
}
