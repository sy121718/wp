package web

import (
	"fmt"
	"net/url"
	"sort"
	"strings"
	"sync"
)

// routeNames 是命名路由索引：名字全局唯一，注册期写入、运行期只读。
//
// 与 routes 一样挂在共享指针上：分组注册的路由父组同样要能反查，
// 否则在子组命名的路由只在子组可见。
type routeNames struct {
	mu    sync.RWMutex
	index map[string]*route
}

// RouteHandle 是注册结果的句柄，用于链式声明协议、场景名与反向路由名。
//
// 不需要额外声明时忽略返回值即可；句柄不暴露 route 内部结构，避免调用方绕过 Router 改路由表。
type RouteHandle struct {
	router *Router
	route  *route
}

// Scene 给当前路由声明日志/错误场景名，覆盖组级默认。
func (h *RouteHandle) Scene(name string) *RouteHandle {
	if h != nil && h.route != nil {
		h.route.scene = strings.TrimSpace(name)
	}
	return h
}

func (h *RouteHandle) withProtocol(p Protocol) *RouteHandle {
	if h != nil && h.route != nil {
		checkHandlerProtocol(h.route.kind, p, h.route.pattern)
		if (h.route.explicitProtocol || h.route.success.key != "") && h.route.protocol != p {
			panic("web: 路由协议冲突 " + h.route.pattern)
		}
		h.route.explicitProtocol = true
		h.route.protocol = p
		h.route.declared = true
	}
	return h
}

// Page 显式声明此路由响应完整 HTML 页面。
func (h *RouteHandle) Page(template ...string) *RouteHandle {
	return h.bindView(ProtocolHTMLPage, template)
}

// Fragment 显式声明此路由响应局部 HTML 片段。
func (h *RouteHandle) Fragment(template ...string) *RouteHandle {
	return h.bindView(ProtocolHTMLFragment, template)
}

// Action 显式声明此路由仅输出操作消息。
func (h *RouteHandle) Action() *RouteHandle { return h.withProtocol(ProtocolAction) }

// JSON 显式声明此路由响应 JSON 数据。
func (h *RouteHandle) JSON() *RouteHandle { return h.withProtocol(ProtocolJSON) }

// OnSuccess 为固定成功响应指定消息键。JSON 数据只取键，操作回执可追加兜底和位置参数。
// 路由只保存消息事实，按请求语言取词仍由各协议的共享出口完成。
func (h *RouteHandle) OnSuccess(key string, text ...string) *RouteHandle {
	rt := h.route
	if strings.TrimSpace(key) == "" || rt.success.key != "" {
		panic("web: 成功消息键为空或重复声明 " + rt.pattern)
	}
	switch rt.kind {
	case actionHandler, fragmentSuccessHandler:
		if len(text) > 0 {
			rt.success.fallback = text[0]
			rt.success.args = append([]string(nil), text[1:]...)
		}
	case dataHandler:
		if rt.protocol != ProtocolJSON || len(text) != 0 {
			panic("web: 数据处理器仅允许为 JSON 指定成功消息键 " + rt.pattern)
		}
	default:
		panic("web: 显式结果处理器不能声明固定成功消息 " + rt.pattern)
	}
	rt.success.key = key
	return h
}

// Stream 显式声明此路由响应字节流。
func (h *RouteHandle) Stream() *RouteHandle { return h.withProtocol(ProtocolStream) }

// Name 给路由声明全局唯一的名字，供 Router.URL 反向生成 URL。
//
// 空名与重名都在注册期 panic：名字是装配契约，冲突必须当场暴露，
// 不能留到请求期让某一条路由静默覆盖另一条。
func (h *RouteHandle) Name(name string) *RouteHandle {
	if h == nil || h.route == nil || h.router == nil {
		panic("web: 在空路由句柄上声明路由名")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		panic("web: 路由名不能为空")
	}
	names := h.router.names
	names.mu.Lock()
	defer names.mu.Unlock()
	if prev, ok := names.index[name]; ok && prev != h.route {
		panic("web: 路由名重复：" + name + "（" + prev.method + " " + prev.pattern + " 与 " + h.route.method + " " + h.route.pattern + "）")
	}
	if h.route.name != "" && h.route.name != name {
		delete(names.index, h.route.name)
	}
	h.route.name = name
	names.index[name] = h.route
	return h
}

// URL 按路由名反向生成 URL。
//
// 路径段：`{name}` 由同名参数填充并做 PathEscape（中文、空格、`?`、`#`、`%` 都变成
// 安全字节）；`{name...}` 通配段的参数按 `/` 拆分后逐段转义，保留层级。
// 查询串：没被路径消费的参数按键名排序、QueryEscape，空值跳过，保证同一输入产生同一 URL。
//
// 缺必填路径参数、参数个数为奇数、名字未注册都返回明确错误，不做静默降级。
func (r *Router) URL(name string, kv ...string) (string, error) {
	rt, err := r.routeByName(name)
	if err != nil {
		return "", err
	}
	params, err := pairsToParams(name, kv)
	if err != nil {
		return "", err
	}
	segs := make([]string, 0, len(rt.segments))
	used := make(map[string]struct{}, len(params))
	for _, seg := range rt.segments {
		if isWildcardSegment(seg) {
			key := wildcardName(seg)
			v, ok := params[key]
			if !ok || v == "" {
				return "", fmt.Errorf("web: 路由 %q 缺少路径参数 %q", name, key)
			}
			used[key] = struct{}{}
			segs = append(segs, escapeWildcardValue(v))
			continue
		}
		if key, ok := segmentParam(seg); ok {
			v, ok := params[key]
			if !ok || v == "" {
				return "", fmt.Errorf("web: 路由 %q 缺少路径参数 %q", name, key)
			}
			used[key] = struct{}{}
			segs = append(segs, url.PathEscape(v))
			continue
		}
		segs = append(segs, seg)
	}
	path := "/" + strings.Join(segs, "/")
	if len(segs) == 0 {
		path = "/"
	}
	query := url.Values{}
	for k, v := range params {
		if _, ok := used[k]; ok || v == "" {
			continue
		}
		query.Set(k, v)
	}
	if encoded := query.Encode(); encoded != "" {
		path += "?" + encoded
	}
	return path, nil
}

// RouteNames 返回全部已命名的路由名（升序），供静态检查与诊断页消费。
func (r *Router) RouteNames() []string {
	if r.names == nil {
		return nil
	}
	r.names.mu.RLock()
	defer r.names.mu.RUnlock()
	out := make([]string, 0, len(r.names.index))
	for name := range r.names.index {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func (r *Router) routeByName(name string) (*route, error) {
	if r.names == nil {
		return nil, fmt.Errorf("web: 未注册的路由名 %q", name)
	}
	r.names.mu.RLock()
	defer r.names.mu.RUnlock()
	rt, ok := r.names.index[name]
	if !ok {
		return nil, fmt.Errorf("web: 未注册的路由名 %q", name)
	}
	return rt, nil
}

// pairsToParams 把 `k1, v1, k2, v2, ...` 拆成参数表；键重复取最后一个，与链式调用直觉一致。
func pairsToParams(routeName string, kv []string) (map[string]string, error) {
	if len(kv)%2 != 0 {
		return nil, fmt.Errorf("web: 路由 %q 的参数必须成对出现（名字, 值），实际 %d 个", routeName, len(kv))
	}
	params := make(map[string]string, len(kv)/2)
	for i := 0; i < len(kv); i += 2 {
		key := strings.TrimSpace(kv[i])
		if key == "" {
			return nil, fmt.Errorf("web: 路由 %q 的参数名不能为空", routeName)
		}
		params[key] = kv[i+1]
	}
	return params, nil
}

// segmentParam 判断字面段是否是单段参数 `{name}` 并返回参数名。
func segmentParam(seg string) (string, bool) {
	if !strings.HasPrefix(seg, "{") || !strings.HasSuffix(seg, "}") || isWildcardSegment(seg) {
		return "", false
	}
	return strings.TrimSuffix(strings.TrimPrefix(seg, "{"), "}"), true
}

// escapeWildcardValue 把通配参数按 `/` 拆分后逐段转义：段内特殊字符被编码，层级保留。
func escapeWildcardValue(v string) string {
	parts := strings.Split(strings.Trim(v, "/"), "/")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p == "" || p == "." || p == ".." {
			continue
		}
		out = append(out, url.PathEscape(p))
	}
	return strings.Join(out, "/")
}
