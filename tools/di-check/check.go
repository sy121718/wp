package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"
)

type diagnostic struct {
	pos token.Position
	msg string
}

type provider struct {
	typ      string
	pos      token.Position
	optional bool
}

type dependency struct {
	typ string
	pos token.Position
}

type binding struct {
	iface        string
	concrete     string
	ifaceType    types.Type
	concreteType types.Type
	pos          token.Position
}

type graph struct {
	appPath  string
	funcs    map[*types.Func]*ast.FuncDecl
	funcPkgs map[*types.Func]*packages.Package

	providers map[string][]provider
	deps      map[string][]dependency
	bindings  []binding
	lookups   map[string][]token.Position
	errors    []diagnostic
}

func newGraph(appPath string) *graph {
	return &graph{
		appPath:   appPath,
		funcs:     map[*types.Func]*ast.FuncDecl{},
		funcPkgs:  map[*types.Func]*packages.Package{},
		providers: map[string][]provider{},
		deps:      map[string][]dependency{},
		lookups:   map[string][]token.Position{},
	}
}

func (g *graph) collect(pkg *packages.Package) {
	if pkg == nil || pkg.TypesInfo == nil || pkg.Fset == nil {
		return
	}
	if pkg.PkgPath == g.appPath {
		return
	}
	for _, file := range pkg.Syntax {
		ast.Inspect(file, func(n ast.Node) bool {
			fn, ok := n.(*ast.FuncDecl)
			if !ok || fn.Name == nil {
				return true
			}
			if obj, ok := pkg.TypesInfo.Defs[fn.Name].(*types.Func); ok {
				g.funcs[obj] = fn
				g.funcPkgs[obj] = pkg
			}
			return true
		})
	}
	for _, file := range pkg.Syntax {
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			g.collectCall(pkg, call)
			return true
		})
	}
}

func (g *graph) collectCall(pkg *packages.Package, call *ast.CallExpr) {
	fn, typeArgs := g.appCall(pkg, call)
	if fn == nil {
		return
	}
	pos := pkg.Fset.Position(call.Pos())
	switch fn.Name() {
	case "Provide", "ProvideOptional":
		typ, err := g.providerType(pkg, call, typeArgs)
		if err != nil {
			g.addDiag(pos, err.Error())
			return
		}
		g.providers[typ] = append(g.providers[typ], provider{
			typ: typ, pos: pos, optional: fn.Name() == "ProvideOptional",
		})
		if len(call.Args) >= 2 {
			g.deps[typ] = append(g.deps[typ], g.scanDeps(pkg, call.Args[1])...)
		}
	case "Bind":
		if len(typeArgs) < 2 {
			g.addDiag(pos, "Bind 需要显式写出接口和具体类型参数，例如 Bind[Iface, *Concrete](app)")
			return
		}
		iface, concrete := g.canonical(typeArgs[0]), g.canonical(typeArgs[1])
		g.providers[iface] = append(g.providers[iface], provider{typ: iface, pos: pos})
		g.deps[iface] = append(g.deps[iface], dependency{typ: concrete, pos: pos})
		g.bindings = append(g.bindings, binding{
			iface: iface, concrete: concrete,
			ifaceType: typeArgs[0], concreteType: typeArgs[1], pos: pos,
		})
	case "Get", "MustGet":
		if len(typeArgs) < 1 {
			g.addDiag(pos, fn.Name()+" 需要显式写出类型参数")
			return
		}
		typ := g.canonical(typeArgs[0])
		g.lookups[typ] = append(g.lookups[typ], pos)
	}
}

func (g *graph) appCall(pkg *packages.Package, call *ast.CallExpr) (*types.Func, []types.Type) {
	fun := call.Fun
	var typeArgs []types.Type
	switch f := fun.(type) {
	case *ast.IndexExpr:
		if t := pkg.TypesInfo.TypeOf(f.Index); t != nil {
			typeArgs = []types.Type{t}
		}
		fun = f.X
	case *ast.IndexListExpr:
		for _, index := range f.Indices {
			if t := pkg.TypesInfo.TypeOf(index); t != nil {
				typeArgs = append(typeArgs, t)
			}
		}
		fun = f.X
	}
	selector, ok := fun.(*ast.SelectorExpr)
	if !ok {
		return nil, nil
	}
	obj, ok := pkg.TypesInfo.Uses[selector.Sel].(*types.Func)
	if !ok || obj.Pkg() == nil || obj.Pkg().Path() != g.appPath {
		return nil, nil
	}
	return obj, typeArgs
}

func (g *graph) providerType(pkg *packages.Package, call *ast.CallExpr, typeArgs []types.Type) (string, error) {
	if len(typeArgs) > 0 {
		return g.canonical(typeArgs[0]), nil
	}
	if len(call.Args) < 2 {
		return "", fmt.Errorf("Provide 缺少构造函数参数")
	}
	sig, ok := pkg.TypesInfo.TypeOf(call.Args[1]).(*types.Signature)
	if !ok || sig.Results().Len() == 0 {
		return "", fmt.Errorf("Provide 无法推断服务类型：请显式写 Provide[T](...) 或让构造函数返回 T")
	}
	return g.canonical(sig.Results().At(0).Type()), nil
}

func (g *graph) canonical(t types.Type) string {
	return types.TypeString(t, func(p *types.Package) string { return p.Path() })
}

func (g *graph) scanDeps(pkg *packages.Package, expr ast.Expr) []dependency {
	seen := map[*types.Func]bool{}
	var out []dependency
	g.scanExpr(pkg, expr, seen, &out, 0)
	return out
}

func (g *graph) scanExpr(pkg *packages.Package, expr ast.Expr, seen map[*types.Func]bool, out *[]dependency, depth int) {
	if expr == nil || depth > 20 {
		return
	}
	switch e := expr.(type) {
	case *ast.FuncLit:
		g.scanNode(pkg, e.Body, seen, out, depth)
	case *ast.Ident:
		if obj, ok := pkg.TypesInfo.Uses[e].(*types.Func); ok {
			g.scanFunc(obj, seen, out, depth)
		}
	case *ast.SelectorExpr:
		if obj, ok := pkg.TypesInfo.Uses[e.Sel].(*types.Func); ok {
			g.scanFunc(obj, seen, out, depth)
		}
	}
}

func (g *graph) scanFunc(fn *types.Func, seen map[*types.Func]bool, out *[]dependency, depth int) {
	if fn == nil || seen[fn] {
		return
	}
	seen[fn] = true
	decl := g.funcs[fn]
	pkg := g.funcPkgs[fn]
	if decl == nil || pkg == nil {
		return
	}
	g.scanNode(pkg, decl.Body, seen, out, depth+1)
}

func (g *graph) scanNode(pkg *packages.Package, node ast.Node, seen map[*types.Func]bool, out *[]dependency, depth int) {
	if node == nil {
		return
	}
	ast.Inspect(node, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		fn, typeArgs := g.appCall(pkg, call)
		if fn != nil {
			if fn.Name() == "Get" || fn.Name() == "MustGet" {
				if len(typeArgs) > 0 {
					*out = append(*out, dependency{
						typ: g.canonical(typeArgs[0]),
						pos: pkg.Fset.Position(call.Pos()),
					})
				}
			}
			return true
		}
		if target := g.calledFunc(pkg, call); target != nil {
			g.scanFunc(target, seen, out, depth)
		}
		return true
	})
}

func (g *graph) calledFunc(pkg *packages.Package, call *ast.CallExpr) *types.Func {
	fun := call.Fun
	switch f := fun.(type) {
	case *ast.IndexExpr:
		fun = f.X
	case *ast.IndexListExpr:
		fun = f.X
	}
	switch f := fun.(type) {
	case *ast.Ident:
		if obj, ok := pkg.TypesInfo.Uses[f].(*types.Func); ok {
			return obj
		}
	case *ast.SelectorExpr:
		if obj, ok := pkg.TypesInfo.Uses[f.Sel].(*types.Func); ok {
			return obj
		}
	}
	return nil
}

func (g *graph) check() []diagnostic {
	diags := append([]diagnostic{}, g.errors...)
	provided := map[string]bool{}
	for typ, entries := range g.providers {
		provided[typ] = true
		if len(entries) > 1 {
			for _, entry := range entries[1:] {
				diags = append(diags, diagnostic{pos: entry.pos, msg: "服务重复注册: " + typ})
			}
		}
	}

	missing := map[string]bool{}
	for typ, deps := range g.deps {
		for _, dep := range deps {
			if !provided[dep.typ] && !missing[dep.typ+"|"+dep.pos.String()] {
				missing[dep.typ+"|"+dep.pos.String()] = true
				diags = append(diags, diagnostic{
					pos: dep.pos,
					msg: fmt.Sprintf("%s 依赖的 %s 没有 provider", typ, dep.typ),
				})
			}
		}
	}
	for typ, positions := range g.lookups {
		if provided[typ] {
			continue
		}
		for _, pos := range positions {
			key := typ + "|" + pos.String()
			if missing[key] {
				continue
			}
			missing[key] = true
			diags = append(diags, diagnostic{pos: pos, msg: "Get/MustGet 的 " + typ + " 没有 provider"})
		}
	}

	for _, b := range g.bindings {
		if _, ok := b.ifaceType.Underlying().(*types.Interface); !ok {
			diags = append(diags, diagnostic{pos: b.pos, msg: "Bind 的第一个类型不是接口: " + b.iface})
			continue
		}
		if !types.Implements(b.concreteType, b.ifaceType.Underlying().(*types.Interface)) {
			diags = append(diags, diagnostic{
				pos: b.pos,
				msg: fmt.Sprintf("Bind 类型不匹配: %s 未实现 %s", b.concrete, b.iface),
			})
		}
	}

	diags = append(diags, g.cycles()...)
	return diags
}

func (g *graph) cycles() []diagnostic {
	const (
		white = 0
		gray  = 1
		black = 2
	)
	color := map[string]int{}
	stack := []string{}
	reported := map[string]bool{}
	var diags []diagnostic
	var visit func(string)
	visit = func(typ string) {
		color[typ] = gray
		stack = append(stack, typ)
		for _, dep := range g.deps[typ] {
			if _, exists := g.providers[dep.typ]; !exists {
				continue
			}
			switch color[dep.typ] {
			case white:
				visit(dep.typ)
			case gray:
				start := 0
				for i, item := range stack {
					if item == dep.typ {
						start = i
						break
					}
				}
				path := append(append([]string{}, stack[start:]...), dep.typ)
				key := strings.Join(path, " -> ")
				if !reported[key] {
					reported[key] = true
					diags = append(diags, diagnostic{
						pos: g.providers[dep.typ][0].pos,
						msg: "依赖环: " + key,
					})
				}
			}
		}
		stack = stack[:len(stack)-1]
		color[typ] = black
	}
	keys := make([]string, 0, len(g.providers))
	for typ := range g.providers {
		keys = append(keys, typ)
	}
	sort.Strings(keys)
	for _, typ := range keys {
		if color[typ] == white {
			visit(typ)
		}
	}
	return diags
}

func (g *graph) addDiag(pos token.Position, msg string) {
	g.errors = append(g.errors, diagnostic{pos: pos, msg: msg})
}

func (g *graph) providerCount() int {
	count := 0
	for _, entries := range g.providers {
		count += len(entries)
	}
	return count
}
