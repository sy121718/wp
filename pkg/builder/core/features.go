package core

import (
	"sort"
	"sync"
)

type FeatureSet struct {
	mu      sync.RWMutex
	attrs   map[string]struct{}
	classes map[string]struct{}
	// order 按登记顺序记录特征事实，供节点级缓存截取增量。
	order []FeatureEntry
}

func NewFeatureSet() *FeatureSet {
	return &FeatureSet{
		attrs:   make(map[string]struct{}),
		classes: make(map[string]struct{}),
	}
}

func (f *FeatureSet) UseAttr(names ...string) {
	if f == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.attrs == nil {
		f.attrs = make(map[string]struct{})
	}
	for _, name := range names {
		if name = normalizeFeatureName(name); name != "" {
			if _, ok := f.attrs[name]; ok {
				continue
			}
			f.attrs[name] = struct{}{}
			f.order = append(f.order, FeatureEntry{Kind: "attr", Name: name})
		}
	}
}

func (f *FeatureSet) UseClass(names ...string) {
	if f == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.classes == nil {
		f.classes = make(map[string]struct{})
	}
	for _, name := range names {
		if name = normalizeFeatureName(name); name != "" {
			if _, ok := f.classes[name]; ok {
				continue
			}
			f.classes[name] = struct{}{}
			f.order = append(f.order, FeatureEntry{Kind: "class", Name: name})
		}
	}
}

func (f *FeatureSet) Attrs() map[string]struct{} { return f.snapshot(true) }

func (f *FeatureSet) Classes() map[string]struct{} { return f.snapshot(false) }

func (f *FeatureSet) snapshot(attrs bool) map[string]struct{} {
	out := map[string]struct{}{}
	if f == nil {
		return out
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	src := f.classes
	if attrs {
		src = f.attrs
	}
	for k := range src {
		out[k] = struct{}{}
	}
	return out
}

func (f *FeatureSet) Len() int {
	if f == nil {
		return 0
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	return len(f.attrs) + len(f.classes)
}

func normalizeFeatureName(name string) string {
	out := make([]rune, 0, len(name))
	for _, r := range name {
		switch {
		case r >= 'A' && r <= 'Z':
			out = append(out, r+('a'-'A'))
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':

		default:
			out = append(out, r)
		}
	}
	return string(out)
}

type ViewFeatureDeclarer interface {
	DeclareFeatures() (attrs, classes []string)
}

func (c *RenderContext) UseAttr(names ...string) {
	if c == nil || c.Features == nil {
		return
	}
	c.Features.UseAttr(names...)
}

func (c *RenderContext) UseClass(names ...string) {
	if c == nil || c.Features == nil {
		return
	}
	c.Features.UseClass(names...)
}

// FeatureMark 是 FeatureSet 的插入位置（节点级副作用截取的起点）。
type FeatureMark struct {
	pos int
}

// FeatureEntry 是一条特征事实：Kind 为 "attr" 或 "class"。
type FeatureEntry struct {
	Kind string
	Name string
}

// Mark 返回当前插入位置。相同位置只能用于 EntriesSince 一次截取。
//
// 只记长度而不是快照 map：节点级缓存每条都拷一份 attrs/classes 会把
// 每次渲染的开销从 O(1) 抬到 O(特征总数)。
func (f *FeatureSet) Mark() FeatureMark {
	if f == nil {
		return FeatureMark{}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.order == nil {
		f.buildOrderLocked()
	}
	return FeatureMark{pos: len(f.order)}
}

// EntriesSince 返回 mark 之后新增的特征事实，按登记顺序。
func (f *FeatureSet) EntriesSince(mark FeatureMark) []FeatureEntry {
	if f == nil {
		return nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.order == nil {
		f.buildOrderLocked()
	}
	if mark.pos < 0 || mark.pos > len(f.order) {
		return nil
	}
	out := make([]FeatureEntry, 0, len(f.order)-mark.pos)
	out = append(out, f.order[mark.pos:]...)
	return out
}

// AddEntry 回放一条特征事实（缓存命中时用），返回值表示是否新增。
func (f *FeatureSet) AddEntry(entry FeatureEntry) bool {
	if f == nil {
		return false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.order == nil {
		f.buildOrderLocked()
	}
	name := normalizeFeatureName(entry.Name)
	if name == "" {
		return false
	}
	switch entry.Kind {
	case "attr":
		if _, ok := f.attrs[name]; ok {
			return false
		}
		f.attrs[name] = struct{}{}
	default:
		if _, ok := f.classes[name]; ok {
			return false
		}
		f.classes[name] = struct{}{}
		entry.Kind = "class"
	}
	f.order = append(f.order, FeatureEntry{Kind: entry.Kind, Name: name})
	return true
}

// buildOrderLocked 由已有 map 重建插入顺序（旧调用方没有 order 时兜底）。
// 顺序按名字排序，保证同一份 map 重建后仍然确定。
func (f *FeatureSet) buildOrderLocked() {
	f.order = make([]FeatureEntry, 0, len(f.attrs)+len(f.classes))
	attrs := make([]string, 0, len(f.attrs))
	for name := range f.attrs {
		attrs = append(attrs, name)
	}
	sort.Strings(attrs)
	for _, name := range attrs {
		f.order = append(f.order, FeatureEntry{Kind: "attr", Name: name})
	}
	classes := make([]string, 0, len(f.classes))
	for name := range f.classes {
		classes = append(classes, name)
	}
	sort.Strings(classes)
	for _, name := range classes {
		f.order = append(f.order, FeatureEntry{Kind: "class", Name: name})
	}
}
