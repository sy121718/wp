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
	data        map[string]map[string]string
	httpCodes   map[string]int
	version     int64
	defaultLang string

	// byLang 是按语言倒排的词表（lang → key → value），由 data 在发布时构建；
	// merged 是每个语言的回退链合并结果（lang → key → value），读路径单次哈希。
	byLang map[string]map[string]string
	merged map[string]map[string]string
}

type MemoryCache struct {
	// writeMu 串行化修订号读取、词库加载与发布，不影响无锁取词。
	writeMu  sync.Mutex
	revision int64 // 当前快照对应的数据库修订号，零表示不可复用。

	snap atomic.Pointer[i18nSnapshot]
}

func newMemoryCache() *MemoryCache {
	c := &MemoryCache{}
	c.snap.Store(newSnapshot(map[string]map[string]string{}, map[string]int{}, 0))
	return c
}

var cache = newMemoryCache()

// snapshot 取当前快照；零值 MemoryCache 也能安全读取。
func (c *MemoryCache) snapshot() *i18nSnapshot {
	if s := c.snap.Load(); s != nil {
		return s
	}
	return newSnapshot(map[string]map[string]string{}, map[string]int{}, 0)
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

		// 确定性回退链：精确语言 → 地区别名 → 主语言 → 默认语言。
		// 绝不再在 map 上取“第一个出现的语言”，那会让同一份数据输出不稳定。
		for _, candidate := range fallbackChain(lang) {
			if v, ok := m[candidate]; ok && v != "" {
				result.Value = v
				result.Lang = candidate
				return result
			}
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

	c.replaceLocked(newData, newHttpCodes, 0)
}

func (c *MemoryCache) replaceLocked(newData map[string]map[string]string, newHttpCodes map[string]int, revision int64) {
	if newData == nil {
		newData = map[string]map[string]string{}
	}
	if newHttpCodes == nil {
		newHttpCodes = map[string]int{}
	}
	c.snap.Store(newSnapshot(newData, newHttpCodes, c.snapshot().version+1))
	c.revision = revision
}

// newSnapshot 构建不可变快照：倒排表与合并词表都在这里一次算好。
func newSnapshot(data map[string]map[string]string, httpCodes map[string]int, version int64) *i18nSnapshot {
	byLang := buildByLang(data)
	def := GetDefaultLang()
	return &i18nSnapshot{
		data:        data,
		httpCodes:   httpCodes,
		version:     version,
		byLang:      byLang,
		defaultLang: def,
		merged:      buildMerged(byLang, def),
	}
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
