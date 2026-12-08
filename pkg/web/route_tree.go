package web

import (
	"net/http"
	"sort"
	"strings"
)

// maxInlineParams 栈上捕获路径参数的上限；超过此数自动回退到切片（几乎不可能触发）。
const maxInlineParams = 16

// routeIndex 是全路由树共享的加速索引（由 Router 与所有 Group/With/Route 共享指针）：
//   - static：无参数/通配的纯静态路由走 O(1) 哈希直达（零分配）；
//   - root：含 `{id}` 或 `{path...}` 的动态路由走段级前缀树（优先级：静态段 > 单段参数 > 末尾通配）。
//
// 该优先级与注册顺序无关，完整规则（含同层重复注册、参数名归属、HEAD 复用 GET）见
// Router.ServeHTTP 的「路由匹配优先级」注释。
type routeIndex struct {
	static map[string]map[string]*route
	root   *routeNode
}

func newRouteIndex() *routeIndex {
	return &routeIndex{
		static: make(map[string]map[string]*route, 64),
	}
}

type routeNode struct {
	staticChildren map[string]*routeNode
	paramChild     *routeNode
	wildcardChild  *routeNode
	handlers       map[string]*route
}

// normalizeStaticKey 把路径归一化为与 splitSegments 等价的静态查表键：
// "/" 保持 "/"，其余路径去掉末尾多余的 "/"（"/admin/" 与 "/admin" 映射到同一键）。
func normalizeStaticKey(p string) string {
	if p == "" || p == "/" {
		return "/"
	}
	if p[len(p)-1] == '/' {
		p = strings.TrimRight(p, "/")
		if p == "" {
			return "/"
		}
	}
	return p
}

// isCleanPath 快速判断请求路径是否已经规整，避免热路径上无谓调用 path.Clean 产生字符串分配。
// 满足：以 '/' 开头、不含 "//"、不含 "/."（覆盖 "." 与 ".."）。
func isCleanPath(p string) bool {
	n := len(p)
	if n == 0 || p[0] != '/' {
		return false
	}
	for i := 0; i < n; i++ {
		if p[i] == '/' {
			if i+1 < n {
				next := p[i+1]
				if next == '/' {
					return false
				}
				if next == '.' {
					// 仅当 "." 或 ".." 是完整段时才不规整（允许 "/.well-known" 这类合法点前缀段）
					if i+2 == n || p[i+2] == '/' {
						return false
					}
					if p[i+2] == '.' && (i+3 == n || p[i+3] == '/') {
						return false
					}
				}
			}
		}
	}
	return true
}

// isParamSegment 报告一个已规范化段是否是单段参数 `{name}`（不含通配 `{name...}`）。
func isParamSegment(seg string) bool {
	return len(seg) > 2 && seg[0] == '{' && seg[len(seg)-1] == '}' && !strings.HasSuffix(seg, "...}")
}

func paramSegmentName(seg string) string {
	return seg[1 : len(seg)-1]
}

// add 把注册好的路由插入静态表或动态前缀树（同位置同方法遵循先注册优先）。
func (idx *routeIndex) add(rt *route) {
	if rt.isStatic {
		key := normalizeStaticKey(rt.pattern)
		methods := idx.static[key]
		if methods == nil {
			methods = make(map[string]*route, 2)
			idx.static[key] = methods
		}
		if _, exists := methods[rt.method]; !exists {
			methods[rt.method] = rt
		}
		return
	}

	if idx.root == nil {
		idx.root = &routeNode{}
	}
	cur := idx.root
	for _, seg := range rt.segments {
		switch {
		case isWildcardSegment(seg):
			if cur.wildcardChild == nil {
				cur.wildcardChild = &routeNode{}
			}
			cur = cur.wildcardChild
		case isParamSegment(seg):
			if cur.paramChild == nil {
				cur.paramChild = &routeNode{}
			}
			cur = cur.paramChild
		default:
			if cur.staticChildren == nil {
				cur.staticChildren = make(map[string]*routeNode, 4)
			}
			next := cur.staticChildren[seg]
			if next == nil {
				next = &routeNode{}
				cur.staticChildren[seg] = next
			}
			cur = next
		}
	}
	if cur.handlers == nil {
		cur.handlers = make(map[string]*route, 2)
	}
	if _, exists := cur.handlers[rt.method]; !exists {
		cur.handlers[rt.method] = rt
	}
}

// matchResult 是单次路由查找的零堆分配结果载体（仅在捕获动态参数时按需分配 map）。
type matchResult struct {
	rt          *route
	headRoute   *route
	pathMatched bool
	// 栈上暂存捕获的参数值；仅最终派发时按 rt.paramNames 组装 params。
	paramVals   [maxInlineParams]string
	paramCount  int
	extraParams []string

	headParamVals   [maxInlineParams]string
	headParamCount  int
	headExtraParams []string

	// allowedBuf 在栈上暂存 405 允许的方法，绝大多数路径 <= 8 个方法，零分配。
	allowedBuf [8]string
	allowedLen int
	allowedExt []string
}

func (m *matchResult) addAllowed(method string) {
	for i := 0; i < m.allowedLen; i++ {
		if m.allowedBuf[i] == method {
			return
		}
	}
	for _, s := range m.allowedExt {
		if s == method {
			return
		}
	}
	if m.allowedLen < len(m.allowedBuf) {
		m.allowedBuf[m.allowedLen] = method
		m.allowedLen++
		return
	}
	m.allowedExt = append(m.allowedExt, method)
}

func (m *matchResult) allowedHeader() string {
	total := m.allowedLen + len(m.allowedExt)
	if total == 0 {
		return ""
	}
	if total == 1 {
		return m.allowedBuf[0]
	}
	var slice []string
	if len(m.allowedExt) == 0 {
		slice = m.allowedBuf[:m.allowedLen]
	} else {
		slice = make([]string, 0, total)
		slice = append(slice, m.allowedBuf[:m.allowedLen]...)
		slice = append(slice, m.allowedExt...)
	}
	sort.Strings(slice)
	return strings.Join(slice, ", ")
}

// fillParams 把捕获的参数值按 rt.paramNames 填入复用缓冲 dst（零额外 map 分配）。
func (m *matchResult) fillParams(rt *route, useHead bool, dst map[string]string) {
	if useHead {
		for i, name := range rt.paramNames {
			if i < m.headParamCount {
				dst[name] = m.headParamVals[i]
			} else if extIdx := i - maxInlineParams; extIdx >= 0 && extIdx < len(m.headExtraParams) {
				dst[name] = m.headExtraParams[extIdx]
			}
		}
		return
	}
	for i, name := range rt.paramNames {
		if i < m.paramCount {
			dst[name] = m.paramVals[i]
		} else if extIdx := i - maxInlineParams; extIdx >= 0 && extIdx < len(m.extraParams) {
			dst[name] = m.extraParams[extIdx]
		}
	}
}

// lookup 执行「静态表 O(1) -> 动态前缀树」联合查找。
//
// 静态路径若存在但方法不匹配（例如仅注册了 POST /users/new，而请求是 GET /users/new），
// 不会草率直接返回 405，而是继续搜索动态树（例如匹配 GET /users/{id}），
// 仅在静态与动态均无匹配方法时才汇总两者的 Allow 列表返回 405。
func (idx *routeIndex) lookup(method, cleanP string, res *matchResult) {
	// 1. 静态 O(1) 快路径
	if methods := idx.static[normalizeStaticKey(cleanP)]; methods != nil {
		if rt := methods[method]; rt != nil {
			res.rt = rt
			res.pathMatched = true
			return
		}
		res.pathMatched = true
		if method == http.MethodHead {
			if getRt := methods[http.MethodGet]; getRt != nil && res.headRoute == nil {
				res.headRoute = getRt
			}
		}
		for m := range methods {
			res.addAllowed(m)
		}
	}

	// 2. 动态前缀树查找（零 strings.Split 分配）
	if idx.root == nil {
		return
	}
	// 剥离首尾斜杠：空串表示根路径 "/"（0 段）
	trimmed := trimSlashes(cleanP)
	var scratch [maxInlineParams]string
	var extra []string
	idx.matchTree(idx.root, trimmed, method, &scratch, 0, &extra, res)
}

func trimSlashes(p string) string {
	start := 0
	end := len(p)
	for start < end && p[start] == '/' {
		start++
	}
	for end > start && p[end-1] == '/' {
		end--
	}
	return p[start:end]
}

// matchTree 在前缀树上做深度优先匹配（静态段 > 单段参数 > 末尾通配）。
// 返回 true 表示已找到当前 method 的精确匹配，调用栈可立即提前终止。
//
// 三条优先级是「同一层的尝试顺序」而非硬性路由归属：高优先级分支下降后若整条路径都拿不到
// 当前方法的处理器，会回退到下一优先级继续尝试。参数名归各路由自己（rt.paramNames），
// 同层参数子节点只共享位置、不共享名字。
func (idx *routeIndex) matchTree(
	node *routeNode,
	rest string,
	method string,
	vals *[maxInlineParams]string,
	depth int,
	extra *[]string,
	res *matchResult,
) bool {
	if rest == "" {
		// 已消费完所有段：检查本节点终结路由
		if len(node.handlers) > 0 {
			if checkNodeHandlers(node.handlers, method, vals, depth, *extra, res) {
				return true
			}
		}
		// 末尾通配 `{path...}` 允许匹配空剩余段（与原 matchSegments 中 len(actual) >= n-1 一致）
		if wc := node.wildcardChild; wc != nil && len(wc.handlers) > 0 {
			pushParam(vals, depth, extra, "")
			if checkNodeHandlers(wc.handlers, method, vals, depth+1, *extra, res) {
				return true
			}
			popParam(depth, extra)
		}
		return false
	}

	// 切出当前段与剩余串（零分配切片）
	seg := rest
	nextRest := ""
	if slash := strings.IndexByte(rest, '/'); slash >= 0 {
		seg = rest[:slash]
		nextRest = rest[slash+1:]
	}

	// 优先级 1：静态子节点
	if node.staticChildren != nil {
		if child := node.staticChildren[seg]; child != nil {
			if idx.matchTree(child, nextRest, method, vals, depth, extra, res) {
				return true
			}
		}
	}

	// 优先级 2：单段参数子节点 `{id}`（段非空）
	if node.paramChild != nil && seg != "" {
		pushParam(vals, depth, extra, seg)
		if idx.matchTree(node.paramChild, nextRest, method, vals, depth+1, extra, res) {
			return true
		}
		popParam(depth, extra)
	}

	// 优先级 3：末尾通配子节点 `{path...}`（吞掉整个 rest）
	if wc := node.wildcardChild; wc != nil && len(wc.handlers) > 0 {
		pushParam(vals, depth, extra, rest)
		if checkNodeHandlers(wc.handlers, method, vals, depth+1, *extra, res) {
			return true
		}
		popParam(depth, extra)
	}

	return false
}

func pushParam(vals *[maxInlineParams]string, depth int, extra *[]string, val string) {
	if depth < maxInlineParams {
		vals[depth] = val
	} else {
		*extra = append(*extra, val)
	}
}

func popParam(depth int, extra *[]string) {
	if depth >= maxInlineParams && len(*extra) > 0 {
		*extra = (*extra)[:len(*extra)-1]
	}
}

func checkNodeHandlers(
	handlers map[string]*route,
	method string,
	vals *[maxInlineParams]string,
	depth int,
	extra []string,
	res *matchResult,
) bool {
	res.pathMatched = true
	if rt := handlers[method]; rt != nil {
		res.rt = rt
		copyCaptured(vals, depth, extra, &res.paramVals, &res.paramCount, &res.extraParams)
		return true
	}
	if method == http.MethodHead {
		if getRt := handlers[http.MethodGet]; getRt != nil && res.headRoute == nil {
			res.headRoute = getRt
			copyCaptured(vals, depth, extra, &res.headParamVals, &res.headParamCount, &res.headExtraParams)
		}
	}
	for m := range handlers {
		res.addAllowed(m)
	}
	return false
}

func copyCaptured(
	srcVals *[maxInlineParams]string,
	depth int,
	srcExtra []string,
	dstVals *[maxInlineParams]string,
	dstCount *int,
	dstExtra *[]string,
) {
	n := depth
	if n > maxInlineParams {
		n = maxInlineParams
	}
	for i := 0; i < n; i++ {
		dstVals[i] = srcVals[i]
	}
	*dstCount = n
	if len(srcExtra) > 0 {
		*dstExtra = append((*dstExtra)[:0], srcExtra...)
	}
}
