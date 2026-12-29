package main

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/types/typeutil"
)

// 仅对静态键构造字段表。保留每个值的原始类型，沿用 DTO 的嵌套字段和 range 检查。
func literalFields(info *types.Info, lit *ast.CompositeLit) *types.Named {
	if _, ok := info.TypeOf(lit).Underlying().(*types.Map); !ok {
		return nil
	}
	var fields []*types.Var
	seen := map[string]bool{}
	for _, elem := range lit.Elts {
		kv, ok := elem.(*ast.KeyValueExpr)
		if !ok {
			return nil
		}
		key := info.Types[kv.Key].Value
		if key == nil || key.Kind() != constant.String {
			return nil
		}
		name := constant.StringVal(key)
		if seen[name] || !token.IsIdentifier(name) {
			return nil
		}
		seen[name] = true
		fields = append(fields, types.NewField(kv.Pos(), nil, name, info.TypeOf(kv.Value), false))
	}
	return types.NewNamed(types.NewTypeName(lit.Pos(), nil, "map", nil), types.NewStruct(fields, nil), nil)
}

// 解析局部变量和同包辅助函数。仅追踪唯一来源，不跨过重赋值、动态改键或多个返回分支。
type dataOrigins struct {
	pkg    *packages.Package
	source map[types.Object]ast.Expr
}

func indexOrigins(pkg *packages.Package) map[types.Object]ast.Expr {
	info := pkg.TypesInfo
	source := map[types.Object]ast.Expr{}
	for _, file := range pkg.Syntax {
		ast.PreorderStack(file, nil, func(node ast.Node, stack []ast.Node) bool {
			switch n := node.(type) {
			case *ast.AssignStmt:
				for i, lhs := range n.Lhs {
					switch x := lhs.(type) {
					case *ast.Ident:
						if obj := info.Defs[x]; obj != nil {
							if len(n.Rhs) == len(n.Lhs) {
								source[obj] = n.Rhs[i]
							} else if i == 0 && len(n.Rhs) == 1 {
								source[obj] = n.Rhs[0]
							}
						} else {
							delete(source, info.Uses[x])
						}
					case *ast.IndexExpr:
						if id, ok := x.X.(*ast.Ident); ok {
							delete(source, info.Uses[id])
						}
					}
				}
			case *ast.CallExpr:
				if id, ok := n.Fun.(*ast.Ident); ok && len(n.Args) > 0 {
					if builtin, ok := info.Uses[id].(*types.Builtin); ok && (builtin.Name() == "delete" || builtin.Name() == "clear") {
						if m, ok := n.Args[0].(*ast.Ident); ok {
							delete(source, info.Uses[m])
						}
					}
				}
			case *ast.ReturnStmt:
				if len(n.Results) == 0 || info.Types[n.Results[0]].IsNil() {
					break
				}
				fn := enclosingHandler(info, stack)
				if fn != nil {
					if _, exists := source[fn]; exists {
						source[fn] = nil
					} else {
						source[fn] = n.Results[0]
					}
				}
			}
			return true
		})
	}
	return source
}

func (d *dataOrigins) resolve(index int, args []ast.Expr) *types.Named {
	if index < 0 || index >= len(args) {
		return nil
	}
	expr := args[index]
	info := d.pkg.TypesInfo
	seen := map[ast.Expr]bool{}
	for expr != nil && !seen[expr] {
		seen[expr] = true
		t := info.TypeOf(expr)
		if tuple, ok := t.(*types.Tuple); ok && tuple.Len() > 0 {
			t = tuple.At(0).Type()
		}
		if named, ok := asNamedStruct(t); ok {
			return named
		}
		var obj types.Object
		switch x := ast.Unparen(expr).(type) {
		case *ast.CompositeLit:
			return literalFields(info, x)
		case *ast.Ident:
			obj = info.Uses[x]
		case *ast.CallExpr:
			obj = typeutil.StaticCallee(info, x)
		default:
			return nil
		}
		if d.source == nil {
			d.source = indexOrigins(d.pkg)
		}
		expr = d.source[obj]
	}
	return nil
}
