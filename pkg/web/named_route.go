package web

import (
	"fmt"
	"net/url"
	"slices"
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
	// 空参数段 "{}" 和 ":" 拆段后都是 "{}"，反查仍须报告缺参。
	static := rt.isStatic && !strings.HasPrefix(rt.pattern, "//") && !slices.Contains(rt.segments, "{}")
	if static && len(kv) == 0 {
		return normalizeStaticKey(rt.pattern), nil
	}
	if len(kv)%2 != 0 {
		return "", fmt.Errorf("web: 路由 %q 的参数必须成对出现（名字, 值），实际 %d 个", name, len(kv))
	}
	// 短参数表留在栈上。先校验所有键，重复键以最后一次为准。
	params := make(map[string]string, len(kv)/2)
	for i := 0; i < len(kv); i += 2 {
		key := strings.TrimSpace(kv[i])
		if key == "" {
			return "", fmt.Errorf("web: 路由 %q 的参数名不能为空", name)
		}
		params[key] = kv[i+1]
	}

	// 按有效参数的原始长度预留，转义膨胀时再按需扩容。
	size := len(rt.pattern)
	for k, v := range params {
		if v != "" {
			size += len(k) + len(v) + 2
		}
	}
	var out strings.Builder
	out.Grow(size)
	if static {
		out.WriteString(normalizeStaticKey(rt.pattern))
	} else {
		if err := writeRoutePath(&out, rt, name, params); err != nil {
			return "", err
		}
		// 一个键可以填充多段路径，整条路径写完后再移除。
		for _, key := range rt.paramNames {
			delete(params, key)
		}
	}
	var local [8]string
	keys := local[:0]
	if len(params) > len(local) {
		keys = make([]string, 0, len(params))
	}
	for k, v := range params {
		if v != "" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	sep := byte('?')
	for _, k := range keys {
		out.WriteByte(sep)
		sep = '&'
		out.WriteString(url.QueryEscape(k))
		out.WriteByte('=')
		out.WriteString(url.QueryEscape(params[k]))
	}
	return out.String(), nil
}

func writeRoutePath(out *strings.Builder, rt *route, name string, params map[string]string) error {
	if len(rt.segments) == 0 {
		out.WriteByte('/')
	}
	for _, seg := range rt.segments {
		out.WriteByte('/')
		if !strings.HasPrefix(seg, "{") || !strings.HasSuffix(seg, "}") {
			out.WriteString(seg)
			continue
		}
		key, wildcard := strings.CutSuffix(seg[1:len(seg)-1], "...")
		v := params[key]
		if v == "" {
			return fmt.Errorf("web: 路由 %q 缺少路径参数 %q", name, key)
		}
		if wildcard {
			writeWildcardValue(out, v)
		} else {
			out.WriteString(url.PathEscape(v))
		}
	}
	return nil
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

// writeWildcardValue 逐段转义并跳过空段和点段，保留有效层级。
func writeWildcardValue(out *strings.Builder, v string) {
	first := true
	for part := range strings.SplitSeq(v, "/") {
		if part == "" || part == "." || part == ".." {
			continue
		}
		if !first {
			out.WriteByte('/')
		}
		out.WriteString(url.PathEscape(part))
		first = false
	}
}
