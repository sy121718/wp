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
	"slices"
	"strings"

	viewjet "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/types/typeutil"
)

type handlerView struct {
	template, block string
	nonViewOnly     bool
}

// 只看 web 路由末尾的真实处理器，不把同名方法、内部闭包或 web.Result 当数据返回。
func directHandler(fn *types.Func) (action, data bool) {
	return handlerSignature(fn.Type())
}

func webPointer(t types.Type, name string) bool {
	ptr, ok := types.Unalias(t).(*types.Pointer)
	if !ok {
		return false
	}
	n, ok := types.Unalias(ptr.Elem()).(*types.Named)
	return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "go_wp/pkg/web" && n.Obj().Name() == name
}

func handlerSignature(t types.Type) (action, data bool) {
	sig, ok := types.Unalias(t).(*types.Signature)
	if !ok || sig.Params().Len() != 1 || !webPointer(sig.Params().At(0).Type(), "Ctx") {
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

// 一个处理器可同时用于 JSON 和多个视图。每个实际渲染的模板、局部块各校验一次。
type handlerViews struct {
	byFunc map[*types.Func][]handlerView
	inline map[*ast.FuncLit]*types.Func
}

func (views *handlerViews) add(fn *types.Func, v handlerView) {
	prev := views.byFunc[fn]
	if len(prev) > 0 {
		if v.nonViewOnly || slices.Contains(prev, v) {
			return
		}
		if prev[0].nonViewOnly {
			prev = nil
		}
	}
	views.byFunc[fn] = append(prev, v)
}

// 注册辅助函数的声明和调用可以分属不同文件、包。先按 Go 对象收集实参，再解析路由。
func boundPageTemplates(pkgs []*packages.Package, opt pageCheckOptions, report *pageFieldReport) (*handlerViews, error) {
	declarations, err := readRouteDeclarations(opt)
	if err != nil {
		return nil, err
	}
	scan := routeScan{factories: map[*types.Func]*ast.FuncLit{}, sources: map[types.Object][]routerExpr{}, next: map[*ast.CallExpr]*ast.CallExpr{}}
	for _, pkg := range pkgs {
		if pkg.TypesInfo == nil {
			continue
		}
		for _, file := range pkg.Syntax {
			scan.collect(pkg, file)
		}
	}
	out := &handlerViews{byFunc: map[*types.Func][]handlerView{}, inline: map[*ast.FuncLit]*types.Func{}}
	for _, route := range scan.routes {
		if err := scan.bind(route.pkg, route.call, declarations, out, report); err != nil {
			return nil, err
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

type routerExpr struct {
	info *types.Info
	expr ast.Expr
}
type registeredRoute struct {
	pkg  *packages.Package
	call *ast.CallExpr
}
type routeScan struct {
	factories map[*types.Func]*ast.FuncLit
	sources   map[types.Object][]routerExpr
	next      map[*ast.CallExpr]*ast.CallExpr
	routes    []registeredRoute
}

func routerObject(obj types.Object) bool {
	return obj != nil && webPointer(obj.Type(), "Router")
}

func (s *routeScan) arguments(info *types.Info, call *ast.CallExpr) {
	fn := typeutil.StaticCallee(info, call)
	if fn == nil {
		return
	}
	params := fn.Signature().Params()
	args := call.Args
	if sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr); ok {
		if selection := info.Selections[sel]; selection != nil && selection.Kind() == types.MethodExpr && len(args) > 0 {
			args = args[1:]
		}
	}
	for i := 0; i < min(params.Len(), len(args)); i++ {
		param := params.At(i)
		if !routerObject(param) || info.Types[args[i]].IsNil() {
			continue
		}
		if old, ok := s.sources[param]; !ok || old != nil {
			s.sources[param] = append(old, routerExpr{info, args[i]})
		}
	}
}

// 除原路由的 Scene 标记外，重赋值会使变量来源不确定。
func (s *routeScan) collect(pkg *packages.Package, file *ast.File) {
	info := pkg.TypesInfo
	for n := range ast.Preorder(file) {
		switch node := n.(type) {
		case *ast.FuncDecl:
			// 只认函数体恰为 return func(...) {...} 的工厂，不模拟分支执行。
			if node.Body != nil && len(node.Body.List) == 1 {
				if ret, ok := node.Body.List[0].(*ast.ReturnStmt); ok && len(ret.Results) == 1 {
					if lit, ok := ast.Unparen(ret.Results[0]).(*ast.FuncLit); ok {
						s.factories[info.Defs[node.Name].(*types.Func)] = lit
					}
				}
			}
		case *ast.AssignStmt:
			for i, lhs := range node.Lhs {
				id, ok := lhs.(*ast.Ident)
				if !ok {
					continue
				}
				if obj := info.Defs[id]; node.Tok == token.DEFINE && routerObject(obj) && len(node.Lhs) == len(node.Rhs) {
					s.sources[obj] = []routerExpr{{info, node.Rhs[i]}}
				} else if obj := info.Uses[id]; routerObject(obj) {
					if len(node.Rhs) == len(node.Lhs) && sameRouterScene(info, obj, node.Rhs[i]) {
						continue
					}
					s.sources[obj] = nil
				}
			}
		case *ast.ValueSpec:
			if len(node.Values) == len(node.Names) {
				for i, id := range node.Names {
					if obj := info.Defs[id]; routerObject(obj) && obj.Parent() != obj.Pkg().Scope() {
						s.sources[obj] = []routerExpr{{info, node.Values[i]}}
					}
				}
			}
		case *ast.CallExpr:
			sel := routeSelector(info, node)
			if sel == nil {
				s.arguments(info, node)
				continue
			}
			if prev, ok := sel.X.(*ast.CallExpr); ok {
				s.next[prev] = node
			}
			switch sel.Sel.Name {
			case "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD":
				if len(node.Args) >= 2 {
					s.routes = append(s.routes, registeredRoute{pkg, node})
				}
			}
		}
	}
}

func (s *routeScan) bind(pkg *packages.Package, route *ast.CallExpr, declarations routeDeclarations, out *handlerViews, report *pageFieldReport) error {
	info := pkg.TypesInfo
	arg := ast.Unparen(route.Args[len(route.Args)-1])
	// web.Chain 展开后最后一个参数仍是原处理器。
	if chain, ok := arg.(*ast.CallExpr); ok && route.Ellipsis.IsValid() && len(chain.Args) == 2 {
		if fn := typeutil.StaticCallee(info, chain); fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == "go_wp/pkg/web" && fn.Name() == "Chain" {
			arg = ast.Unparen(chain.Args[1])
		}
	}
	var handler *types.Func
	lit, _ := arg.(*ast.FuncLit)
	if call, ok := arg.(*ast.CallExpr); ok {
		lit = s.factories[typeutil.StaticCallee(info, call)]
	}
	if lit != nil {
		handler = out.inline[lit]
		if handler == nil {
			sig, ok := info.TypeOf(arg).Underlying().(*types.Signature)
			if !ok {
				return nil
			}
			handler = types.NewFunc(lit.Pos(), pkg.Types, "", sig)
			out.inline[lit] = handler
		}
	} else {
		switch x := arg.(type) {
		case *ast.SelectorExpr:
			handler, _ = info.Uses[x.Sel].(*types.Func)
		case *ast.Ident:
			handler, _ = info.Uses[x].(*types.Func)
		}
	}
	action, data := handlerSignature(info.TypeOf(arg))
	if handler == nil && !data && !action {
		return nil
	}
	reg := routeSelector(info, route)
	var explicit string
	var binding *ast.CallExpr
	for call := s.next[route]; call != nil; call = s.next[call] {
		name := routeSelector(info, call).Sel.Name
		switch name {
		case "Page", "Fragment", "Action", "JSON", "Stream":
			if explicit != "" && (explicit != name || binding != nil) {
				return fmt.Errorf("路由协议冲突 %s 与 %s", explicit, name)
			}
			explicit = name
			if name == "Page" || name == "Fragment" {
				binding = call
			}
		}
	}
	for _, group := range s.groups(info, reg.X, map[types.Object]bool{}) {
		if group.conflict {
			return fmt.Errorf("%s 成功片段协议冲突", pkg.Fset.Position(route.Pos()))
		}
		protocol := explicit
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
			path = group.prefix + path
			if path == "" {
				path = "/"
			}
			key = reg.Sel.Name + " " + path
			view, declared = declarations.all[key]
		}
		if group.protocol == "SuccessFragment" {
			if !action || binding != nil || declared || protocol != "SuccessFragment" {
				return fmt.Errorf("%s 公共成功片段仅允许纯操作，不能另绑模板或协议", key)
			}
			if handler != nil {
				out.add(handler, handlerView{nonViewOnly: true})
			}
			continue
		}
		// 注册时先校验组协议，之后的句柄调用无法补救已经失败的注册。
		if action && group.protocol != "" && group.protocol != "Action" && group.protocol != "Page" || data && (group.protocol == "Action" || group.protocol == "Stream") {
			return fmt.Errorf("%s 处理器与组协议 %s 冲突", key, group.protocol)
		}
		if action {
			if binding != nil || (protocol != "" && protocol != "Action" && protocol != "Page") {
				return fmt.Errorf("%s 纯消息处理器与 %s 协议冲突", key, protocol)
			}
			protocol = "Action"
		}
		if data && key != "" && protocol != "JSON" && binding == nil && !declared {
			return fmt.Errorf("%s 数据处理器缺少视图声明或 JSON 协议", key)
		}
		if data && (protocol == "Action" || protocol == "Stream") {
			return fmt.Errorf("%s 数据处理器与 %s 协议冲突", key, protocol)
		}
		if protocol == "Action" || protocol == "JSON" || protocol == "Stream" {
			if declared || binding != nil {
				return fmt.Errorf("%s 不是 HTML 路由", key)
			}
			if handler != nil {
				out.add(handler, handlerView{nonViewOnly: true})
			} else if data {
				report.NonViews++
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
			tpl = view.Template
		case binding != nil && key != "":
			tpl = strings.TrimPrefix(path, "/") + ".html"
		}
		if _, selected := declarations.selected[key]; declared && !selected {
			continue
		}
		if handler == nil {
			// 数据处理器来自工厂或运行时变量，能校验协议，不能猜测返回体。
			report.CallSites++
			report.UncoveredCalls++
			report.Skipped = append(report.Skipped, fmt.Sprintf("%s：%s 数据处理器无法静态定位", pkg.Fset.Position(arg.Pos()), key))
			continue
		}
		out.add(handler, handlerView{template: tpl, block: view.Block})
	}
	return nil
}

type routeGroup struct {
	prefix, protocol string
	conflict         bool
	known            bool
}

func (s *routeScan) groups(info *types.Info, expr ast.Expr, visiting map[types.Object]bool) []routeGroup {
	switch x := ast.Unparen(expr).(type) {
	case *ast.Ident:
		obj := info.Uses[x]
		if visiting[obj] || len(s.sources[obj]) == 0 {
			break
		}
		visiting[obj] = true
		var groups []routeGroup
		for _, src := range s.sources[obj] {
			for _, g := range s.groups(src.info, src.expr, visiting) {
				if !slices.Contains(groups, g) {
					groups = append(groups, g)
				}
			}
		}
		delete(visiting, obj)
		return groups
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
			return []routeGroup{group}
		}
	case *ast.CallExpr:
		sel := routeSelector(info, x)
		if sel == nil {
			break
		}
		groups := s.groups(info, sel.X, visiting)
		for i := range groups {
			group := &groups[i]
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
				if group.protocol == "SuccessFragment" {
					group.conflict = group.conflict || (sel.Sel.Name != "Fragment" && sel.Sel.Name != "SuccessFragment")
				} else {
					group.protocol = sel.Sel.Name
				}
			case "Scene", "With", "WithMeta":
			default:
				return []routeGroup{{}}
			}
		}
		return groups
	}
	return []routeGroup{{}}
}
