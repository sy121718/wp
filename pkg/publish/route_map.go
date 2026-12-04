package publish

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"
)

// RouteKey 是冻结路径映射的查询键。
type RouteKey struct {
	EntityType string
	EntityID   string
	Lang       string
}

// RouteEntry 是一条被冻结的规范路径事实。
//
// 它只是发布集这一代际的投影，不是第二套可编辑路由库：真源仍是
// page_routes(project_id, path) 与实体的多语种 slug 槽位。
type RouteEntry struct {
	EntityType string `json:"entityType"`
	EntityID   string `json:"entityId"`
	Lang       string `json:"lang"`
	Path       string `json:"path"`
}

// RouteMapSnapshot 冻结本批「实体 + 语种 → 规范完整路径」映射。
//
// 编译全过程只读本快照：任何需要站内链接、canonical、hreflang 与 sitemap
// 的地方都必须查它，禁止在构建期再手拼 "/" + lang + "/" + slug。
type RouteMapSnapshot struct {
	Digest  string       `json:"digest"`
	Entries []RouteEntry `json:"entries"`
}

// NewRouteMapSnapshot 规范化（去空、去重、排序）并计算摘要。
//
// 同键重复且路径不同说明上游解析出了两条互相矛盾的路径，这种情况保留
// 先到的一条并由 PrecheckRoutes 报冲突，避免静默丢掉其中一条。
func NewRouteMapSnapshot(entries []RouteEntry) *RouteMapSnapshot {
	seen := make(map[RouteKey]RouteEntry, len(entries))
	out := make([]RouteEntry, 0, len(entries))
	for _, e := range entries {
		e.EntityType = strings.TrimSpace(e.EntityType)
		e.EntityID = strings.TrimSpace(e.EntityID)
		e.Lang = strings.TrimSpace(e.Lang)
		e.Path = strings.TrimSpace(e.Path)
		if e.EntityType == "" || e.EntityID == "" || e.Path == "" {
			continue
		}
		key := RouteKey{EntityType: e.EntityType, EntityID: e.EntityID, Lang: e.Lang}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = e
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return lessRouteEntry(out[i], out[j]) })
	snap := &RouteMapSnapshot{Entries: out}
	snap.Digest = snap.computeDigest()
	return snap
}

func lessRouteEntry(a, b RouteEntry) bool {
	if a.EntityType != b.EntityType {
		return a.EntityType < b.EntityType
	}
	if a.EntityID != b.EntityID {
		return a.EntityID < b.EntityID
	}
	if a.Lang != b.Lang {
		return a.Lang < b.Lang
	}
	return a.Path < b.Path
}

func (s *RouteMapSnapshot) computeDigest() string {
	if s == nil || len(s.Entries) == 0 {
		return ""
	}
	buf := make([]byte, 0, len(s.Entries)*48)
	for _, e := range s.Entries {
		for _, part := range []string{e.EntityType, e.EntityID, e.Lang, e.Path} {
			buf = append(buf, part...)
			buf = append(buf, 31)
		}
		buf = append(buf, 10)
	}
	sum := sha256.Sum256(buf)
	return hex.EncodeToString(sum[:])
}

// Clone 深拷贝快照；计划规范化与冻结传递都用它，避免共享底层数组。
func (s *RouteMapSnapshot) Clone() *RouteMapSnapshot {
	if s == nil {
		return nil
	}
	out := &RouteMapSnapshot{Digest: s.Digest}
	if len(s.Entries) > 0 {
		out.Entries = append([]RouteEntry(nil), s.Entries...)
	}
	return out
}

// Len 返回条目数。
func (s *RouteMapSnapshot) Len() int {
	if s == nil {
		return 0
	}
	return len(s.Entries)
}

// Hash 返回冻结摘要（与 Digest 一致，空快照给空串）。
func (s *RouteMapSnapshot) Hash() string {
	if s == nil {
		return ""
	}
	if s.Digest == "" && len(s.Entries) > 0 {
		return s.computeDigest()
	}
	return s.Digest
}

// Path 查询某实体某语种冻结的规范路径。
func (s *RouteMapSnapshot) Path(entityType, entityID, lang string) (string, bool) {
	if s == nil || len(s.Entries) == 0 {
		return "", false
	}
	key := RouteKey{
		EntityType: strings.TrimSpace(entityType),
		EntityID:   strings.TrimSpace(entityID),
		Lang:       strings.TrimSpace(lang),
	}
	i := sort.Search(len(s.Entries), func(i int) bool {
		return !lessRouteEntry(s.Entries[i], RouteEntry{
			EntityType: key.EntityType,
			EntityID:   key.EntityID,
			Lang:       key.Lang,
		})
	})
	for ; i < len(s.Entries); i++ {
		e := s.Entries[i]
		if e.EntityType != key.EntityType || e.EntityID != key.EntityID || e.Lang != key.Lang {
			break
		}
		return e.Path, true
	}
	return "", false
}

// Entry 查询一条冻结条目（含路径与语种）。
func (s *RouteMapSnapshot) Entry(entityType, entityID, lang string) (RouteEntry, bool) {
	if s == nil {
		return RouteEntry{}, false
	}
	path, ok := s.Path(entityType, entityID, lang)
	if !ok {
		return RouteEntry{}, false
	}
	return RouteEntry{
		EntityType: entityType,
		EntityID:   entityID,
		Lang:       strings.TrimSpace(lang),
		Path:       path,
	}, true
}

// Paths 返回全部冻结路径（去重后按字典序）。
// ByPath 按已冻结的规范路径反查实体；同一路径冻结了多条时取排序首位。
func (s *RouteMapSnapshot) ByPath(path string) (RouteEntry, bool) {
	if s == nil || len(s.Entries) == 0 {
		return RouteEntry{}, false
	}
	p := strings.TrimSpace(path)
	if p == "" {
		return RouteEntry{}, false
	}
	// 首页在产物上是 /index，在站点上规范成 /：两个写法都要能反查到同一实体。
	for _, candidate := range pathLookupCandidates(p) {
		for _, e := range s.Entries {
			if e.Path == candidate {
				return e, true
			}
		}
	}
	return RouteEntry{}, false
}

// pathLookupCandidates 给出路径反查的等价写法：原值、去掉 /index 的规范形、
// 以及补回 /index 的产物形。顺序固定，先精确命中。
func pathLookupCandidates(p string) []string {
	out := make([]string, 0, 3)
	add := func(v string) {
		if v == "" {
			return
		}
		for _, existing := range out {
			if existing == v {
				return
			}
		}
		out = append(out, v)
	}
	add(p)
	if strings.HasSuffix(p, "/") && len(p) > 1 {
		add(strings.TrimRight(p, "/"))
	} else if p != "/" {
		add(p + "/")
	}
	if strings.HasSuffix(p, "/index") || p == "/index" {
		base := strings.TrimSuffix(p, "index")
		if base == "" {
			base = "/"
		}
		add(strings.TrimRight(base, "/"))
		if base == "/" {
			add("/")
		}
	} else {
		add(strings.TrimRight(p, "/") + "/index")
	}
	return out
}

func (s *RouteMapSnapshot) Paths() []string {
	if s == nil || len(s.Entries) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(s.Entries))
	out := make([]string, 0, len(s.Entries))
	for _, e := range s.Entries {
		if seen[e.Path] {
			continue
		}
		seen[e.Path] = true
		out = append(out, e.Path)
	}
	sort.Strings(out)
	return out
}

// OfEntity 返回某实体的全部语种条目（按语种排序）。
func (s *RouteMapSnapshot) OfEntity(entityType, entityID string) []RouteEntry {
	if s == nil {
		return nil
	}
	out := make([]RouteEntry, 0, 4)
	for _, e := range s.Entries {
		if e.EntityType == entityType && e.EntityID == entityID {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Lang < out[j].Lang })
	return out
}

// Add 返回追加条目后的新快照（不修改接收者）。
func (s *RouteMapSnapshot) Add(entries ...RouteEntry) *RouteMapSnapshot {
	merged := make([]RouteEntry, 0, s.Len()+len(entries))
	if s != nil {
		merged = append(merged, s.Entries...)
	}
	merged = append(merged, entries...)
	return NewRouteMapSnapshot(merged)
}

// MergeRouteEntries 合并两组冻结路由：同键（实体类型 + 实体 ID + 语言）由 over 覆盖 base。
// 构建期用它把「本批要激活的新路径」叠到全站已激活路由表上。
func MergeRouteEntries(base, over []RouteEntry) []RouteEntry {
	if len(base) == 0 && len(over) == 0 {
		return nil
	}
	out := make([]RouteEntry, 0, len(base)+len(over))
	index := make(map[RouteKey]int, len(base)+len(over))
	put := func(e RouteEntry) {
		if strings.TrimSpace(e.Path) == "" {
			return
		}
		key := RouteKey{EntityType: e.EntityType, EntityID: e.EntityID, Lang: e.Lang}
		if at, ok := index[key]; ok {
			out[at] = e
			return
		}
		index[key] = len(out)
		out = append(out, e)
	}
	for _, e := range base {
		put(e)
	}
	for _, e := range over {
		put(e)
	}
	return out
}
