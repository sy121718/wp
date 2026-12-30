package web

import (
	"fmt"
	"io/fs"
	"strings"
)

// ViewBinding 是装配期解析后的渲染目标。空 Block 表示执行整个模板。
type ViewBinding struct {
	Template, Block string
	Bare            bool // 独立片段不注入后台导航与权限公共事实。
}

// FragmentOnly 判断声明是否要求局部协议。
func (v ViewBinding) FragmentOnly() bool { return v.Bare || v.Block != "" }

// ViewCatalog 由视图层提供，路由层不解释模板语法。
type ViewCatalog interface {
	ViewDeclarations() (map[string]ViewBinding, error)
	CheckView(ViewBinding) error
}

func (h *RouteHandle) bindView(p Protocol, names []string) *RouteHandle {
	if len(names) > 1 || len(names) == 1 && names[0] == "" {
		panic("web: 只能指定一个非空模板名")
	}
	if h.route.bindView {
		panic("web: 重复绑定视图 " + h.route.pattern)
	}
	h.route.bindView = true
	if len(names) == 1 {
		h.route.explicitView = names[0]
	}
	return h.withProtocol(p)
}

// BindViews 先验证所有目标，再一次性安装。根路由在所有模块挂载后核对完整模板目录，
// 非空前缀的分组只绑定该范围实际挂载的路由，不要求独立夹具装配兄弟入口。
func (r *Router) BindViews() error {
	catalog, ok := r.currentRenderer().(ViewCatalog)
	if !ok {
		return fmt.Errorf("web: 渲染器未提供视图目录")
	}
	declarations, err := catalog.ViewDeclarations()
	if err != nil {
		return err
	}
	inGroup := func(path string) bool {
		return r.prefix == "" || path == r.prefix || strings.HasPrefix(path, r.prefix+"/")
	}
	pending := make(map[*route]ViewBinding)
	// 只在本轮装配中复用相同目标的检查结果。协议和路由冲突仍逐条核验。
	checked := make(map[ViewBinding]bool)
	var matched map[string]bool
	if r.prefix == "" {
		matched = make(map[string]bool, len(declarations))
	}
	for _, rt := range *r.routes {
		if !inGroup(rt.pattern) {
			continue
		}
		key := rt.method + " " + rt.pattern
		v, declared := declarations[key]
		if !rt.bindView && !declared {
			if rt.kind == dataHandler && rt.protocol != ProtocolJSON {
				return fmt.Errorf("%s 数据处理器缺少视图声明或 JSON 协议", key)
			}
			continue
		}
		if rt.kind == fragmentSuccessHandler {
			return fmt.Errorf("%s 成功片段不能重复绑定视图", key)
		}
		if rt.protocol != ProtocolHTMLPage && rt.protocol != ProtocolHTMLFragment {
			return fmt.Errorf("%s 不是 HTML 路由", key)
		}
		if declared {
			if matched != nil {
				matched[key] = true
			}
			if rt.explicitView != "" && (v.Template != rt.explicitView || v.FragmentOnly()) {
				return fmt.Errorf("%s 视图冲突 %s 与 %s", key, v.Template, rt.explicitView)
			}
		} else {
			v.Template = rt.explicitView
			if v.Template == "" {
				v.Template = strings.TrimPrefix(rt.pattern, "/") + ".html"
			}
		}
		if !fs.ValidPath(v.Template) || !strings.HasSuffix(v.Template, ".html") || strings.ContainsAny(v.Template, "{}\\") {
			return fmt.Errorf("%s 无效模板 %q", key, v.Template)
		}
		if v.Bare && v.Block != "" {
			return fmt.Errorf("%s bare 与 block 不能同时指定", key)
		}
		if v.FragmentOnly() && rt.protocol != ProtocolHTMLFragment && (rt.kind != dataHandler || rt.explicitProtocol) {
			return fmt.Errorf("%s 仅局部响应可绑定 block 或 bare", key)
		}
		if !checked[v] {
			if err := catalog.CheckView(v); err != nil {
				return fmt.Errorf("%s 绑定 %s 失败: %w", key, v.Template, err)
			}
			checked[v] = true
		}
		pending[rt] = v
	}
	if matched != nil {
		for key, v := range declarations {
			if !matched[key] {
				return fmt.Errorf("%s 声明了未注册路由 %s", v.Template, key)
			}
		}
	}
	for rt, v := range pending {
		rt.view = v
		rt.declared = true
		if v.FragmentOnly() {
			rt.protocol = ProtocolHTMLFragment
		}
	}
	return nil
}

// respond 直接接收 Service 的 (data, error)，错误沿原有统一出口传递。
func (c *Ctx) respond(data any, err error) (Result, error) {
	if err != nil {
		return nil, err
	}
	switch c.Protocol {
	case ProtocolJSON:
		var key string
		if c.route != nil {
			key = c.route.success.key
		}
		return jsonResult{message: key, data: data}, nil
	case ProtocolAction:
		return nil, fmt.Errorf("web: 操作消息不接收业务数据，请使用 error 处理器")
	case ProtocolHTMLPage, ProtocolHTMLFragment:
		if c.route == nil {
			return nil, fmt.Errorf("web: 请求未匹配路由")
		}
		v := c.route.view
		if v.Template == "" {
			return nil, fmt.Errorf("web: 路由未绑定视图")
		}
		if v.Bare {
			return c.BareView(v.Template, data), nil
		}
		if v.Block != "" {
			return c.Block(v.Template, v.Block, data), nil
		}
		if c.Protocol == ProtocolHTMLFragment {
			return c.Fragment(v.Template, data), nil
		}
		return c.View(v.Template, data), nil
	default:
		return nil, fmt.Errorf("web: 流式响应不能使用 Respond")
	}
}
