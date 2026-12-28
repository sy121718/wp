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
				if ok && fn.Sel.Name == "VisitorCSRFMiddleware" && owner(fn) == "internal/module/user/inbound/http" {
					return true
				}
			}
			return false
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
	return out
}
