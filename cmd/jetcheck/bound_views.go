package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"

	viewjet "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"golang.org/x/tools/go/packages"
)

type handlerView struct {
	template    string
	nonViewOnly bool
}

// 只看 web 路由末尾的真实处理器，不把同名方法、内部闭包或 web.Result 当数据返回。
func directHandler(fn *types.Func) (action, data bool) {
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig.Params().Len() != 1 {
		return false, false
	}
	ptr, ok := types.Unalias(sig.Params().At(0).Type()).(*types.Pointer)
	if !ok {
		return false, false
	}
	ctx, ok := types.Unalias(ptr.Elem()).(*types.Named)
	if !ok || ctx.Obj().Pkg() == nil || ctx.Obj().Pkg().Path() != "go_wp/pkg/web" || ctx.Obj().Name() != "Ctx" {
		return false, false
	}
	results := sig.Results()
	n := results.Len()
	if n == 0 || !types.Identical(results.At(n-1).Type(), types.Universe.Lookup("error").Type()) {
		return false, false
	}
	return n == 1, n == 2 && types.Identical(results.At(0).Type(), types.Universe.Lookup("any").Type())
}

// 路由扫描覆盖整个模块。检查组件目录时，应用模板只提供绑定事实，
// 不参与当前目录的字段映射，即使两边恰好存在同名模板。
type routeDeclarations struct {
	selected map[string]web.ViewBinding
	all      map[string]web.ViewBinding
}

func readRouteDeclarations(opt pageCheckOptions) (routeDeclarations, error) {
	decls := routeDeclarations{all: map[string]web.ViewBinding{}}
	seen := map[string]bool{}
	scan := func(root string) error {
		root, err := filepath.Abs(root)
		if err != nil {
			return err
		}
		return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if path == root && os.IsNotExist(err) {
				return nil
			}
			if err != nil {
				return err
			}
			if d.IsDir() {
				if seen[path] {
					return filepath.SkipDir
				}
				seen[path] = true
				return nil
			}
			if !strings.HasSuffix(path, ".html") {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			f, err := os.Open(path)
			if err != nil {
				return err
			}
			defer f.Close()
			return viewjet.ReadViewHeader(f, filepath.ToSlash(rel), decls.all)
		})
	}
	for _, root := range opt.Roots {
		if err := scan(root); err != nil {
			return decls, err
		}
	}
	decls.selected = maps.Clone(decls.all)
	if opt.Dir != "" {
		if err := scan(filepath.Join(opt.Dir, "internal", "templates")); err != nil {
			return decls, err
		}
	}
	return decls, nil
}

// boundPageTemplates 把路由末尾的处理器方法对象关联到模板。多模板共用同一个
// 方法时放弃推断，具名块也不能用整页字段集校验。运行时绑定只由 Router 决定。
func boundPageTemplates(pkgs []*packages.Package, opt pageCheckOptions) (map[*types.Func]handlerView, error) {
	out := map[*types.Func]handlerView{}
	declarations, err := readRouteDeclarations(opt)
	if err != nil {
		return nil, err
	}
	for _, pkg := range pkgs {
		info := pkg.TypesInfo
		if info == nil {
			continue
		}
		for _, file := range pkg.Syntax {
			if err := collectRouteViews(info, file, declarations, out); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// platform.Platform 的挂载点与 internal/routers 的 providers、links 及 openapi_install 保持一致。
// 只有真实平台对象的字段可以作为挂载点，不能按变量名、字段名或路径后缀猜测。
var platformRoots = map[string]string{
	"Router": "", "WorkbenchPages": "", "AdminPages": "/admin",
	"API": "/api", "BaseAPI": "/api", "OpenAPI": "/api/v1", "OpenAPIRoot": "/api/v1",
}

func routeSelector(info *types.Info, call *ast.CallExpr) *ast.SelectorExpr {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	fn, ok := info.Uses[sel.Sel].(*types.Func)
	if !ok || fn.Pkg() == nil || fn.Pkg().Path() != "go_wp/pkg/web" {
		return nil
	}
	return sel
}

// Router.Scene 只改错误场景，必须确认接收者就是被赋值的变量。
func sameRouterScene(info *types.Info, obj types.Object, rhs ast.Expr) bool {
	call, ok := ast.Unparen(rhs).(*ast.CallExpr)
	if !ok {
		return false
	}
	sel := routeSelector(info, call)
	if sel == nil || sel.Sel.Name != "Scene" {
		return false
	}
	recv, ok := ast.Unparen(sel.X).(*ast.Ident)
	return ok && info.Uses[recv] == obj
}

// 只追踪局部单次初始化的组。除原路由的 Scene 标记外，重赋值使整个变量失去确定性。
func collectRouteViews(info *types.Info, file *ast.File, declarations routeDeclarations, out map[*types.Func]handlerView) error {
	locals := map[types.Object]ast.Expr{}
	next := map[*ast.CallExpr]*ast.CallExpr{}
	var routes []*ast.CallExpr
	for n := range ast.Preorder(file) {
		switch node := n.(type) {
		case *ast.AssignStmt:
			for i, lhs := range node.Lhs {
				id, ok := lhs.(*ast.Ident)
				if !ok {
					continue
				}
				if obj := info.Defs[id]; node.Tok == token.DEFINE && obj != nil && len(node.Lhs) == len(node.Rhs) {
					locals[obj] = node.Rhs[i]
				} else if obj := info.Uses[id]; obj != nil {
					if len(node.Rhs) == len(node.Lhs) && sameRouterScene(info, obj, node.Rhs[i]) {
						continue
					}
					locals[obj] = nil
				}
			}
		case *ast.ValueSpec:
			if len(node.Values) == len(node.Names) {
				for i, id := range node.Names {
					if obj := info.Defs[id]; obj != nil && obj.Parent() != obj.Pkg().Scope() {
						locals[obj] = node.Values[i]
					}
				}
			}
		case *ast.CallExpr:
			sel := routeSelector(info, node)
			if sel == nil {
				continue
			}
			if prev, ok := sel.X.(*ast.CallExpr); ok {
				next[prev] = node
			}
			switch sel.Sel.Name {
			case "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD":
				if len(node.Args) >= 2 {
					routes = append(routes, node)
				}
			}
		}
	}
	for _, route := range routes {
		var last *ast.Ident
		switch arg := ast.Unparen(route.Args[len(route.Args)-1]).(type) {
		case *ast.SelectorExpr:
			last = arg.Sel
		case *ast.Ident:
			last = arg
		default:
			continue
		}
		handler, ok := info.Uses[last].(*types.Func)
		if !ok {
			continue
		}
		reg := routeSelector(info, route)
		var admin bool
		var protocol string
		var binding *ast.CallExpr
		for call := next[route]; call != nil; call = next[call] {
			name := routeSelector(info, call).Sel.Name
			switch name {
			case "Name":
				value, _ := constStringValue(info, 0, call)
				admin = strings.HasPrefix(value, "admin.")
			case "Page", "Fragment":
				binding, protocol = call, name
			case "Action", "JSON", "Stream":
				protocol = name
			}
		}
		group := routeGroupOf(info, reg.X, locals, admin)
		if protocol == "" {
			protocol = group.protocol
		}
		path, constant := constStringValue(info, 0, route)
		var declared bool
		var view web.ViewBinding
		var key string
		if group.known && constant {
			if path != "" && !strings.HasPrefix(path, "/") {
				path = "/" + path
			}
			if group.adminRoot && !strings.HasPrefix(group.prefix+path, "/admin/") {
				group.prefix = "/admin" + group.prefix
			}
			path = group.prefix + path
			if path == "" {
				path = "/"
			}
			key = reg.Sel.Name + " " + path
			view, declared = declarations.all[key]
		}
		action, data := directHandler(handler)
		if group.protocol == "SuccessFragment" {
			if !action || binding != nil || declared || protocol != "SuccessFragment" {
				return fmt.Errorf("%s 公共成功片段仅允许纯操作，不能另绑模板或协议", key)
			}
			out[handler] = handlerView{nonViewOnly: true}
			continue
		}
		if action {
			if binding != nil || (protocol != "" && protocol != "Action" && protocol != "Page") {
				return fmt.Errorf("%s 纯消息处理器与 %s 协议冲突", key, protocol)
			}
			protocol = "Action"
		}
		if data && key != "" && !group.adminRoot && protocol != "JSON" && binding == nil && !declared {
			return fmt.Errorf("%s 数据处理器缺少视图声明或 JSON 协议", key)
		}
		if data && (protocol == "Action" || protocol == "Stream") {
			return fmt.Errorf("%s 数据处理器与 %s 协议冲突", key, protocol)
		}
		if protocol == "Action" || protocol == "JSON" || protocol == "Stream" {
			if declared || binding != nil {
				return fmt.Errorf("%s 不是 HTML 路由", key)
			}
			// 同一处理器还可能挂到 HTML 路由，不能让 JSON 或操作消息出口抹掉已知视图。
			if _, seen := out[handler]; !seen && protocol != "Stream" {
				out[handler] = handlerView{nonViewOnly: true}
			}
			continue
		}
		// 组上的 Page/Fragment 仅声明响应协议。只有注册后的句柄能启用缺省模板。
		var tpl string
		switch {
		case binding != nil && len(binding.Args) > 0:
			tpl, _ = constStringValue(info, 0, binding)
			if declared && tpl != "" && (view.Template != tpl || view.FragmentOnly()) {
				return fmt.Errorf("%s 视图冲突 %s 与 %s", key, view.Template, tpl)
			}
		case declared:
			if view.FragmentOnly() && protocol == "Page" && (!data || binding != nil) {
				return fmt.Errorf("%s 仅局部响应可绑定 block 或 bare", key)
			}
			if view.Block == "" {
				tpl = view.Template
			}
		case binding != nil && key != "":
			tpl = strings.TrimPrefix(path, "/") + ".html"
		}
		if _, selected := declarations.selected[key]; declared && !selected {
			continue
		}
		if old, seen := out[handler]; seen && !old.nonViewOnly && old.template != tpl {
			tpl = ""
		}
		out[handler] = handlerView{template: tpl}
	}
	return nil
}

type routeGroup struct {
	prefix, protocol string
	known            bool
	adminRoot        bool
}

func routeGroupOf(info *types.Info, expr ast.Expr, locals map[types.Object]ast.Expr, admin bool) routeGroup {
	switch x := ast.Unparen(expr).(type) {
	case *ast.Ident:
		obj := info.Uses[x]
		if init, ok := locals[obj]; ok {
			if init == nil {
				return routeGroup{}
			}
			return routeGroupOf(info, init, locals, admin)
		}
		// 旧的后台挂载函数接收 *web.Router 参数，用 admin. 名称确定其根组。
		if admin && obj != nil && obj.Pkg() != nil && obj.Parent() != obj.Pkg().Scope() {
			return routeGroup{adminRoot: true, known: true}
		}
	case *ast.SelectorExpr:
		if named, ok := asNamedStruct(info.TypeOf(x.X)); ok && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == "go_wp/pkg/platform" && named.Obj().Name() == "Platform" {
			prefix, known := platformRoots[x.Sel.Name]
			group := routeGroup{prefix: prefix, known: known}
			switch x.Sel.Name {
			case "OpenAPI":
				group.protocol = "JSON"
			case "AdminPages":
				group.protocol = "Page"
			}
			return group
		}
	case *ast.CallExpr:
		sel := routeSelector(info, x)
		if sel == nil {
			return routeGroup{}
		}
		group := routeGroupOf(info, sel.X, locals, admin)
		switch sel.Sel.Name {
		case "Group":
			part, ok := constStringValue(info, 0, x)
			if !ok {
				group.known = false
			} else if part != "" && part != "/" {
				if !strings.HasPrefix(part, "/") {
					part = "/" + part
				}
				group.prefix += strings.TrimSuffix(part, "/")
			}
		case "Page", "Fragment", "Action", "JSON", "Stream", "SuccessFragment":
			group.protocol = sel.Sel.Name
		case "Scene", "With", "WithMeta":
		default:
			return routeGroup{}
		}
		return group
	}
	return routeGroup{}
}
