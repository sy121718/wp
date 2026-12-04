package publish

import (
	"sort"
	"strings"
)

// 预检发现的冲突种类。构建期用它拒绝整批，不做自动加后缀。
const (
	RouteConflictDuplicate    = "duplicate_path"
	RouteConflictOccupied     = "occupied_path"
	RouteConflictInvalid      = "invalid_path"
	RouteConflictRedirectLoop = "redirect_loop"
)

// RouteOwner 是占用清单里的一条既有事实（来自 page_routes）。
type RouteOwner struct {
	EntityType string
	EntityID   string
}

// RouteConflict 是一条可定位的路径冲突。
type RouteConflict struct {
	Kind       string
	Path       string
	EntityType string
	EntityID   string
	Detail     string
}

// RedirectEdge 是一条重定向事实（历史 redirect 行或本批计划）。
type RedirectEdge struct {
	From string
	To   string
}

// PrecheckRoutes 预检本批冻结路径与既有占用、重定向计划之间的冲突。
//
// 它不代替提交时的最终并发裁决：构建期预检只保证「本批自身一致且不与
// 当前已发布事实冲突」，真正的唯一占用仍由 page_routes(project_id, path)
// 在准备事务里裁决。
func PrecheckRoutes(snap *RouteMapSnapshot, occupied map[string]RouteOwner, edges []RedirectEdge) []RouteConflict {
	out := make([]RouteConflict, 0)
	if snap == nil {
		return out
	}
	first := make(map[string]RouteEntry, len(snap.Entries))
	for _, e := range snap.Entries {
		path, err := NormalizeURL(e.Path)
		if err != nil {
			out = append(out, RouteConflict{
				Kind: RouteConflictInvalid, Path: e.Path,
				EntityType: e.EntityType, EntityID: e.EntityID, Detail: err.Error(),
			})
			continue
		}
		if prev, ok := first[path]; ok {
			if prev.EntityType != e.EntityType || prev.EntityID != e.EntityID {
				out = append(out, RouteConflict{
					Kind: RouteConflictDuplicate, Path: path,
					EntityType: e.EntityType, EntityID: e.EntityID,
					Detail: "同一路径被多处占用: " + prev.EntityType + "/" + prev.EntityID + " 与 " + e.EntityType + "/" + e.EntityID,
				})
			}
			continue
		}
		first[path] = e
		if owner, ok := occupied[path]; ok {
			if owner.EntityType != e.EntityType || owner.EntityID != e.EntityID {
				out = append(out, RouteConflict{
					Kind: RouteConflictOccupied, Path: path,
					EntityType: e.EntityType, EntityID: e.EntityID,
					Detail: "路径当前归 " + owner.EntityType + "/" + owner.EntityID + " 所有",
				})
			}
		}
	}

	loop := FindRedirectLoop(edges)
	if len(loop) > 0 {
		onLoop := make(map[string]bool, len(loop))
		for _, p := range loop {
			onLoop[p] = true
		}
		for path, e := range first {
			if onLoop[path] {
				out = append(out, RouteConflict{
					Kind: RouteConflictRedirectLoop, Path: path,
					EntityType: e.EntityType, EntityID: e.EntityID,
					Detail: "路径落在重定向环内: " + strings.Join(loop, " -> "),
				})
			}
		}
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Path != out[j].Path {
			return out[i].Path < out[j].Path
		}
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].EntityID < out[j].EntityID
	})
	return out
}

// FindRedirectLoop 返回重定向图里所有成环的路径（升序）。
//
// 自环（A → A）与多跳环（A → B → A）都算；不在环上的路径不返回。
func FindRedirectLoop(edges []RedirectEdge) []string {
	next := make(map[string][]string, len(edges))
	nodes := make(map[string]bool, len(edges)*2)
	for _, e := range edges {
		from := strings.TrimSpace(e.From)
		to := strings.TrimSpace(e.To)
		if from == "" || to == "" {
			continue
		}
		next[from] = append(next[from], to)
		nodes[from] = true
		nodes[to] = true
	}
	keys := make([]string, 0, len(nodes))
	for n := range nodes {
		keys = append(keys, n)
	}
	sort.Strings(keys)

	const (
		white = 0
		grey  = 1
		black = 2
	)
	color := make(map[string]int, len(keys))
	onLoop := make(map[string]bool)
	var stack []string
	var walk func(n string)
	walk = func(n string) {
		color[n] = grey
		stack = append(stack, n)
		for _, m := range next[n] {
			switch color[m] {
			case white:
				walk(m)
			case grey:
				for i := len(stack) - 1; i >= 0; i-- {
					onLoop[stack[i]] = true
					if stack[i] == m {
						break
					}
				}
			}
		}
		stack = stack[:len(stack)-1]
		color[n] = black
	}
	for _, n := range keys {
		if color[n] == white {
			walk(n)
		}
	}
	if len(onLoop) == 0 {
		return nil
	}
	out := make([]string, 0, len(onLoop))
	for p := range onLoop {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// RouteRedirectEdges 把「旧路径 → 新路径」的冻结迁移计划转成重定向边。
func RouteRedirectEdges(moves map[string]string) []RedirectEdge {
	if len(moves) == 0 {
		return nil
	}
	out := make([]RedirectEdge, 0, len(moves))
	for from, to := range moves {
		out = append(out, RedirectEdge{From: from, To: to})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].From < out[j].From })
	return out
}
