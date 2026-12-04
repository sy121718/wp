package i18n

import (
	"strings"
	"sync"
	"sync/atomic"
)

type I18nResult struct {
	Key      string
	Value    string
	Lang     string
	HttpCode int
}

// i18nSnapshot 是不可变词库快照：一旦发布就不再被原地修改。
//
// 读路径只做 snap.Load()，因此模板高频取词完全不抢锁、不拷贝 map；
// 写路径整份替换原子指针，旧快照由 GC 回收。
type i18nSnapshot struct {
	data      map[string]map[string]string
	httpCodes map[string]int
	version   int64
}

type MemoryCache struct {
	// writeMu 只保护 version 递增与发布顺序，不参与读路径。
	writeMu sync.Mutex

	snap atomic.Pointer[i18nSnapshot]
}

func newMemoryCache() *MemoryCache {
	c := &MemoryCache{}
	c.snap.Store(&i18nSnapshot{
		data:      map[string]map[string]string{},
		httpCodes: map[string]int{},
	})
	return c
}

var cache = newMemoryCache()

// snapshot 取当前快照；零值 MemoryCache 也能安全读取。
func (c *MemoryCache) snapshot() *i18nSnapshot {
	if s := c.snap.Load(); s != nil {
		return s
	}
	return &i18nSnapshot{data: map[string]map[string]string{}, httpCodes: map[string]int{}}
}

// Get 无锁读取词条：命中当前语言走当前语言，否则回退默认语言，再回退任一可用语言。
//
// 按值返回（而不是指针）：这是模板高频取词路径，返回指针会让每次读取多一次堆分配。
func (c *MemoryCache) Get(key, lang string) I18nResult {
	snap := c.snapshot()

	result := I18nResult{
		Key:      key,
		HttpCode: 200,
	}

	if code, ok := snap.httpCodes[key]; ok {
		result.HttpCode = code
	}

	if m, ok := snap.data[key]; ok {
		if v, ok := m[lang]; ok {
			result.Value = v
			result.Lang = lang
			return result
		}

		defaultLang := GetDefaultLang()
		if v, ok := m[defaultLang]; ok {
			result.Value = v
			result.Lang = defaultLang
			return result
		}

		for availLang, value := range m {
			result.Value = value
			result.Lang = availLang
			return result
		}
	}

	result.Value = key
	result.Lang = lang
	return result
}

// Update 整份替换快照：版本号严格递增，读路径立刻看到新数据。
func (c *MemoryCache) Update(newData map[string]map[string]string, newHttpCodes map[string]int) {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()

	next := &i18nSnapshot{
		data:      newData,
		httpCodes: newHttpCodes,
		version:   c.snapshot().version + 1,
	}
	if next.data == nil {
		next.data = map[string]map[string]string{}
	}
	if next.httpCodes == nil {
		next.httpCodes = map[string]int{}
	}
	c.snap.Store(next)
}

func InjectForTest(data map[string]map[string]string, httpCodes map[string]int) {
	cache.Update(data, httpCodes)
}

func (c *MemoryCache) GetVersion() int64 {
	return c.snapshot().version
}

// availableLangs 从当前快照收集出现过的语言并去重排序（读取不持锁）。
func (c *MemoryCache) availableLangs() []string {
	snap := c.snapshot()
	seen := map[string]struct{}{}
	for _, langs := range snap.data {
		for lang := range langs {
			if lang = strings.TrimSpace(lang); lang != "" {
				seen[lang] = struct{}{}
			}
		}
	}
	out := make([]string, 0, len(seen))
	for lang := range seen {
		out = append(out, lang)
	}
	return out
}
