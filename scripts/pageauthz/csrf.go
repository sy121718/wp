package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"log"
	"strconv"
	"strings"
)

// 从组合根实际注入的包和字段取证。同名 PublicMiddleware 在只读模块中可能仅携带站点身份。
func csrfBindings(sources map[string]string) map[string]map[string]bool {
	out := map[string]map[string]bool{}
	var methods []wiringMethod
	for name, src := range sources {
		f, err := parser.ParseFile(token.NewFileSet(), name, src, 0)
		if err != nil {
			log.Fatal(err)
		}
		packages := map[string]string{}
		for _, spec := range f.Imports {
			path, _ := strconv.Unquote(spec.Path.Value)
			if spec.Name != nil && strings.HasPrefix(path, "go_wp/internal/module/") {
				packages[spec.Name.Name] = strings.TrimPrefix(path, "go_wp/")
			}
		}
		owner := func(s *ast.SelectorExpr) string {
			if id, ok := s.X.(*ast.Ident); ok && id.Obj == nil {
				return packages[id.Name]
			}
			return ""
		}
		hasGuard := func(expr ast.Expr) bool {
			lit, ok := expr.(*ast.CompositeLit)
			if !ok {
				return false
			}
			if _, ok := lit.Type.(*ast.ArrayType); !ok {
				return false
			}
			for _, item := range lit.Elts {
				call, ok := item.(*ast.CallExpr)
				if !ok || len(call.Args) > 0 {
					continue
				}
				fn, ok := call.Fun.(*ast.SelectorExpr)
				if ok && fn.Sel.Name == "VisitorCSRFMiddleware" && owner(fn) == "internal/module/user/http" {
					return true
				}
			}
			return false
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || fn.Body == nil {
				continue
			}
			recv := fn.Recv.List[0]
			star, ok := recv.Type.(*ast.StarExpr)
			if !ok || len(recv.Names) != 1 {
				continue
			}
			typ, ok := star.X.(*ast.Ident)
			if ok && typ.Name == "moduleWiring" {
				methods = append(methods, wiringMethod{fn.Body, recv.Names[0].Obj, owner, hasGuard})
			}
		}
		// 只传播未重写的局部切片声明。字段按所有装配点取交集。
		locals := map[*ast.Object]bool{}
		ast.Inspect(f, func(node ast.Node) bool {
			switch n := node.(type) {
			case *ast.AssignStmt:
				for i, e := range n.Lhs {
					if id, ok := e.(*ast.Ident); ok && id.Obj != nil {
						locals[id.Obj] = id.Obj.Decl == n && len(n.Rhs) == len(n.Lhs) && hasGuard(n.Rhs[i])
					} else if elem, ok := e.(*ast.IndexExpr); ok {
						if id, ok := elem.X.(*ast.Ident); ok {
							delete(locals, id.Obj)
						}
					}
				}
			case *ast.CompositeLit:
				sel, ok := n.Type.(*ast.SelectorExpr)
				if !ok || !strings.HasSuffix(sel.Sel.Name, "Deps") {
					return true
				}
				dir := owner(sel)
				if dir == "" {
					return true
				}
				if out[dir] == nil {
					out[dir] = map[string]bool{}
				}
				for _, item := range n.Elts {
					pair, ok := item.(*ast.KeyValueExpr)
					if !ok {
						continue
					}
					field, ok := pair.Key.(*ast.Ident)
					if !ok || !strings.HasSuffix(field.Name, "Middleware") {
						continue
					}
					protected := hasGuard(pair.Value)
					if id, ok := pair.Value.(*ast.Ident); ok {
						protected = locals[id.Obj]
					}
					old, seen := out[dir][field.Name]
					out[dir][field.Name] = protected && (!seen || old)
				}
			}
			return true
		})
	}
	traceWiring(methods, out)
	return out
}

// 跨文件跟踪组合根接收者的字段。只认同一接收者和传给模块构造器的实际局部变量。
type wiringMethod struct {
	body    *ast.BlockStmt
	recv    *ast.Object
	owner   func(*ast.SelectorExpr) string
	guarded func(ast.Expr) bool
}

func (m wiringMethod) source(expr ast.Expr) string {
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok || id.Obj == nil || id.Obj != m.recv {
		return ""
	}
	return sel.Sel.Name
}

func intersect(fields map[string]bool, field string, guarded bool) {
	old, seen := fields[field]
	fields[field] = guarded && (!seen || old)
}

func traceWiring(methods []wiringMethod, out map[string]map[string]bool) {
	sources := map[string]bool{}
	calls := map[string][]map[string]bool{}
	for _, m := range methods {
		direct := map[ast.Node]bool{}
		for _, stmt := range m.body.List {
			direct[stmt] = true
		}
		ast.Inspect(m.body, func(node ast.Node) bool {
			a, ok := node.(*ast.AssignStmt)
			if !ok {
				return true
			}
			for i, lhs := range a.Lhs {
				if index, ok := lhs.(*ast.IndexExpr); ok {
					if name := m.source(index.X); name != "" {
						sources[name] = false
					}
				} else if name := m.source(lhs); name != "" {
					intersect(sources, name, direct[a] && len(a.Lhs) == len(a.Rhs) && m.guarded(a.Rhs[i]))
				}
			}
			return true
		})
	}
	for _, m := range methods {
		// 只传播方法体顶层无条件赋值。嵌套作用域的覆盖和切片改写都令证明失效。
		direct := map[ast.Node]bool{}
		for _, stmt := range m.body.List {
			direct[stmt] = true
		}
		fields := map[*ast.Object]map[string]bool{}
		ast.Inspect(m.body, func(node ast.Node) bool {
			switch n := node.(type) {
			case *ast.AssignStmt:
				for i, lhs := range n.Lhs {
					if id, ok := lhs.(*ast.Ident); ok {
						delete(fields, id.Obj)
						continue
					}
					index, mutated := lhs.(*ast.IndexExpr)
					if mutated {
						lhs = index.X
					}
					sel, ok := lhs.(*ast.SelectorExpr)
					if !ok || !strings.HasSuffix(sel.Sel.Name, "Middleware") {
						continue
					}
					id, ok := sel.X.(*ast.Ident)
					if !ok || id.Obj == nil || id.Obj == m.recv {
						continue
					}
					if fields[id.Obj] == nil {
						fields[id.Obj] = map[string]bool{}
					}
					intersect(fields[id.Obj], sel.Sel.Name, direct[n] && !mutated && len(n.Lhs) == len(n.Rhs) && sources[m.source(n.Rhs[i])])
				}
			case *ast.CallExpr:
				sel, ok := n.Fun.(*ast.SelectorExpr)
				if !ok || !strings.HasPrefix(sel.Sel.Name, "New") || !strings.HasSuffix(sel.Sel.Name, "Module") || len(n.Args) != 1 {
					return true
				}
				dir := m.owner(sel)
				id, ok := n.Args[0].(*ast.Ident)
				if dir == "" || !ok || id.Obj == nil {
					return true
				}
				calls[dir] = append(calls[dir], fields[id.Obj])
				delete(fields, id.Obj)
			}
			return true
		})
	}

	for dir, group := range calls {
		if out[dir] == nil {
			out[dir] = map[string]bool{}
		}
		for field := range group[0] {
			for _, call := range group {
				intersect(out[dir], field, call[field])
			}
		}
	}
}
