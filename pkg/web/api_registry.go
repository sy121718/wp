package web

import (
	"sort"
	"strings"
	"sync"
)

// APIRoute 是一条公开 Open API v1 路由的事实：方法、路径模式、元数据与处理器身份。
// 发现端点与 OpenAPI 文档生成直接读它。
type APIRoute struct {
	Method  string
	Pattern string
	Meta    APIMeta
	Handler string
}

// apiRegistry 收集本路由树上带 .OpenAPI(...) 元数据的路由；装配期写入，运行期只读。
type apiRegistry struct {
	mu     sync.RWMutex
	routes []APIRoute
}

func newAPIRegistry() *apiRegistry { return &apiRegistry{} }

func (g *apiRegistry) add(r APIRoute) {
	if g == nil {
		return
	}
	g.mu.Lock()
	g.routes = append(g.routes, r)
	g.mu.Unlock()
}

// APIEntries 返回当前路由树注册的全部 Open API 元数据（按领域、路径、方法排序）。
func (r *Router) APIEntries() []APIRoute {
	if r == nil || r.apiRoutes == nil {
		return nil
	}
	r.apiRoutes.mu.RLock()
	out := make([]APIRoute, len(r.apiRoutes.routes))
	copy(out, r.apiRoutes.routes)
	r.apiRoutes.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool {
		if out[i].Meta.Domain != out[j].Meta.Domain {
			return out[i].Meta.Domain < out[j].Meta.Domain
		}
		if out[i].Pattern != out[j].Pattern {
			return out[i].Pattern < out[j].Pattern
		}
		return out[i].Method < out[j].Method
	})
	return out
}

// APIDomains 返回给定路由集合里的全部领域键（去重排序）。
func APIDomains(routes []APIRoute) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0)
	for _, rt := range routes {
		d := strings.TrimSpace(rt.Meta.Domain)
		if d == "" {
			continue
		}
		if _, ok := seen[d]; ok {
			continue
		}
		seen[d] = struct{}{}
		out = append(out, d)
	}
	sort.Strings(out)
	return out
}
