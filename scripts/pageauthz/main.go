// Command pageauthz 只识别来自实际路由组和 Casbin 调用的写端点。访客链与豁免对账在调用方完成。
package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"log"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"go_wp/pkg/jsonx"
)

func scan(name, src string) map[int]string {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, src, 0)
	if err != nil {
		log.Fatal(err)
	}
	imports := map[string]bool{}
	for _, spec := range file.Imports {
		if path, _ := strconv.Unquote(spec.Path.Value); path == "go_wp/pkg/middleware" {
			alias := "middleware"
			if spec.Name != nil {
				alias = spec.Name.Name
			}
			imports[alias] = true
		}
	}
	// 每个声明有独立的对象。同名局部变量、其他函数的形参和遮蔽导入都不能继承证明。
	groups := map[*ast.Object]string{}
	guards := map[*ast.Object]bool{}
	proofs := map[int]string{}
	type use struct {
		obj *ast.Object
		end token.Pos
	}
	var uses []use
	isGuard := func(expr ast.Expr, method string) bool {
		if id, ok := expr.(*ast.Ident); ok {
			return guards[id.Obj]
		}
		call, ok := expr.(*ast.CallExpr)
		if !ok {
			return false
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return false
		}
		id, ok := sel.X.(*ast.Ident)
		if !ok || id.Obj != nil || !imports[id.Name] {
			return false
		}
		switch sel.Sel.Name {
		case "PageAuthzAs":
			// GET 读权限不能替代写权限，只认可实际中间件位置上方法相同的静态写权限。
			if method == "" || len(call.Args) != 2 {
				return false
			}
			path, ok := call.Args[0].(*ast.BasicLit)
			act, valid := call.Args[1].(*ast.BasicLit)
			if !ok || !valid {
				return false
			}
			obj, _ := strconv.Unquote(path.Value)
			verb, _ := strconv.Unquote(act.Value)
			return strings.HasPrefix(obj, "/") && len(obj) > 1 && method == verb
		case "CasbinMiddleware", "RouteAuthz":
			return len(call.Args) == 0
		case "CasbinMiddlewareForPath":
			return len(call.Args) == 1
		case "CasbinMiddlewareForPathAs":
			return len(call.Args) == 2
		}
		return false
	}
	protected := func(args []ast.Expr, method string) bool {
		for _, a := range args {
			if isGuard(a, method) {
				return true
			}
		}
		return false
	}
	// 已知未鉴权根保留真实前缀，避免 /api/admin/logout 与 /admin/logout 共用登记。
	group := func(expr ast.Expr) string {
		suffix := ""

		for {
			switch x := expr.(type) {
			case *ast.Ident:
				for _, u := range uses {
					if u.obj == x.Obj && x.Pos() < u.end {
						return "guarded"
					}
				}
				root := groups[x.Obj]
				if strings.HasPrefix(root, "/") {
					return root + suffix
				}
				return root
			case *ast.SelectorExpr:
				if x.Sel.Name == "BaseAPI" {
					return "/api" + suffix
				}
				if x.Sel.Name == "AdminPages" {
					return "/admin" + suffix
				}
				if x.Sel.Name == "API" || x.Sel.Name == "OpenAPI" {
					return "route_group"
				}
				return ""
			case *ast.CallExpr:
				sel, ok := x.Fun.(*ast.SelectorExpr)
				if !ok {
					return ""
				}
				switch sel.Sel.Name {
				case "Group":
					if len(x.Args) > 1 && protected(x.Args[1:], "") {
						return "guarded"
					}
					if len(x.Args) == 0 {
						return ""
					}
					part, ok := x.Args[0].(*ast.BasicLit)
					if !ok || part.Kind != token.STRING {
						return ""
					}
					sub, _ := strconv.Unquote(part.Value)
					suffix = sub + suffix
				case "Scene", "Page", "Fragment", "SuccessFragment", "Action", "JSON", "Stream", "WithMeta":
				default:
					return ""
				}
				expr = sel.X
			default:
				return ""
			}
		}
	}
	// 只从声明和直接挂载取证。已赋值、被取址的变量保守失效，条件分支里的 Use 不外溢。
	invalidate := func(e ast.Expr) {
		if id, ok := e.(*ast.Ident); ok && id.Obj != nil {
			delete(groups, id.Obj)
			delete(guards, id.Obj)
			for i, u := range uses {
				if u.obj == id.Obj {
					uses[i].end = id.Pos()
				}
			}
		}
	}
	var stack []ast.Node
	ast.Inspect(file, func(node ast.Node) bool {
		if node == nil {
			stack = stack[:len(stack)-1]
			return false
		}
		stack = append(stack, node)
		switch n := node.(type) {
		case *ast.FuncType:
			for _, field := range n.Params.List {
				ptr, ok := field.Type.(*ast.StarExpr)
				if !ok {
					continue
				}
				sel, ok := ptr.X.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "Router" {
					continue
				}
				pkg, ok := sel.X.(*ast.Ident)
				if !ok || pkg.Name != "web" {
					continue
				}
				for _, id := range field.Names {
					switch id.Name {
					case "adminPages":
						if id.Obj != nil {
							groups[id.Obj] = "/admin"
						}
					case "api", "apiGroup", "g", "group", "rg":
						if id.Obj != nil {
							groups[id.Obj] = "route_group"
						}
					}
				}
			}
		case *ast.AssignStmt:
			for i, e := range n.Lhs {
				id, ok := e.(*ast.Ident)
				if !ok || id.Obj == nil || id.Obj.Decl != n || len(n.Lhs) != len(n.Rhs) {
					// 同一路由组调用 Scene 后写回时保留路径，不能恢复已经失效的守卫。
					var prefix string
					if i < len(n.Rhs) {
						prefix = group(n.Rhs[i])
					}
					invalidate(e)
					if ok && id.Obj != nil && strings.HasPrefix(prefix, "/") {
						groups[id.Obj] = prefix
					}
					continue
				}
				guards[id.Obj] = isGuard(n.Rhs[i], "")
				groups[id.Obj] = group(n.Rhs[i])
			}
		case *ast.ValueSpec:
			for i, id := range n.Names {
				if id.Obj != nil && len(n.Names) == len(n.Values) {
					guards[id.Obj] = isGuard(n.Values[i], "")
					groups[id.Obj] = group(n.Values[i])
				}
			}
		case *ast.RangeStmt:
			invalidate(n.Key)
			invalidate(n.Value)
		case *ast.UnaryExpr:
			if n.Op == token.AND {
				invalidate(n.X)
			}
		case *ast.CallExpr:
			sel, ok := n.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			switch sel.Sel.Name {
			case "Use":
				id, ok := sel.X.(*ast.Ident)
				if ok && id.Obj != nil && protected(n.Args, "") && len(stack) >= 3 {
					if block, ok := stack[len(stack)-3].(*ast.BlockStmt); ok {
						uses = append(uses, use{id.Obj, block.End()})
					}
				}
			case "POST", "PUT", "PATCH", "DELETE":
				if len(n.Args) < 2 {
					return true
				}
				proof := group(sel.X)
				if (proof == "" || strings.HasPrefix(proof, "/")) && protected(n.Args[1:len(n.Args)-1], sel.Sel.Name) {
					proof = "guarded"
				}
				if proof != "" {
					off := fset.PositionFor(sel.Sel.Pos(), false).Offset
					proofs[utf8.RuneCountInString(src[:off])-1] = proof
				}
			}
		}
		return true
	})
	return proofs
}

func main() {
	var sources map[string]string
	if err := jsonx.UnmarshalRead(os.Stdin, &sources); err != nil {
		log.Fatal(err)
	}
	if len(os.Args) == 2 && os.Args[1] == "-csrf" {
		if err := jsonx.MarshalWrite(os.Stdout, csrfBindings(sources)); err != nil {
			log.Fatal(err)
		}
		return
	}
	out := map[string]map[int]string{}
	for name, src := range sources {
		if !strings.HasPrefix(strings.TrimSpace(src), "package ") {
			log.Fatalf("%s 缺少包声明", name)
		}
		out[name] = scan(name, src)
	}
	if err := jsonx.MarshalWrite(os.Stdout, out); err != nil {
		log.Fatal(err)
	}
}
