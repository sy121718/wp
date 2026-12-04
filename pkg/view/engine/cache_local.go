package engine

import localcache "go_wp/pkg/cache"

// LocalCacheAdapter 把 pkg/cache 的实例级本地缓存接到引擎的模板缓存接口上，
// 让模板缓存与进程内其他缓存共享容量、TTL 与命中统计口径。
//
// 与引擎默认的 sync.Map 缓存相比，它的价值在于：容量上限可控、TTL 可配、
// 统计可观测（cache.LocalStats）。developmentMode 下 GetTemplate 本来就不查缓存，
// 所以适配器不会掩盖开发期的模板改动。
type LocalCacheAdapter struct {
	local *localcache.LocalCache[string, *Template]
}

// compile-time check
var _ Cache = (*LocalCacheAdapter)(nil)

// NewLocalCacheAdapter 用既有 LocalCache 构造模板缓存。
func NewLocalCacheAdapter(local *localcache.LocalCache[string, *Template]) *LocalCacheAdapter {
	return &LocalCacheAdapter{local: local}
}

// Get 取出已解析的模板；过期或未命中返回 nil，交由 Set 回落到 Loader。
func (a *LocalCacheAdapter) Get(templatePath string) *Template {
	if a == nil || a.local == nil {
		return nil
	}
	if t, ok := a.local.Get(templatePath); ok {
		return t
	}
	return nil
}

// Put 存入已解析的模板。
func (a *LocalCacheAdapter) Put(templatePath string, t *Template) {
	if a == nil || a.local == nil || t == nil {
		return
	}
	a.local.Set(templatePath, t)
}
