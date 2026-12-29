package engine

import "sync"

// Cache is the interface Jet uses to store and retrieve parsed templates.
type Cache interface {

	// Get fetches a template from the cache. If Get returns nil, the same path with a different extension will be tried.
	// If Get() returns nil for all configured extensions, the same path and extensions will be tried on the Set's Loader.
	Get(templatePath string) *Template

	// Put places the result of parsing a template "file"/string in the cache.
	Put(templatePath string, t *Template)
}

const defaultCacheCapacity = 2048

// 每个 Set 的默认缓存按首次写入顺序淘汰，读命中不加写锁、不更新队列。
// 只限制名称数。调用方或其他模板持有的已编译引用仍然有效。
type cache struct {
	m      sync.Map
	mu     sync.Mutex
	names  []string // 按需增长，满容量后循环复用
	oldest int
}

// compile-time check that cache implements Cache
var _ Cache = (*cache)(nil)

func (c *cache) Get(templatePath string) *Template {
	_t, ok := c.m.Load(templatePath)
	if !ok {
		return nil
	}
	return _t.(*Template)
}

func (c *cache) Put(templatePath string, t *Template) {
	if t == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.m.Load(templatePath); !exists {
		if len(c.names) < defaultCacheCapacity {
			c.names = append(c.names, templatePath)
		} else {
			c.m.Delete(c.names[c.oldest])
			c.names[c.oldest] = templatePath
			c.oldest = (c.oldest + 1) % defaultCacheCapacity
		}
	}
	c.m.Store(templatePath, t)
}
