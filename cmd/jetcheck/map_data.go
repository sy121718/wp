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
	return mapFields(lit.Pos(), fields)
}

func mapFields(pos token.Pos, fields []*types.Var) *types.Named {
	return types.NewNamed(types.NewTypeName(pos, nil, "map", nil), types.NewStruct(fields, nil), nil)
}

// 解析局部变量和同包辅助函数。仅追踪唯一来源，不跨过重赋值、动态改键或多个返回分支。
type dataOrigins struct {
	pkg     *packages.Package
	renders map[string]renderShape
	source  map[types.Object]ast.Expr
}

func (d *dataOrigins) indexOrigins() map[types.Object]ast.Expr {
	info := d.pkg.TypesInfo
	source := map[types.Object]ast.Expr{}
	// 局部数据只允许直接渲染或返回。其他用途可能通过别名、指针、闭包或函数参数改键。
	direct := map[ast.Expr]bool{}
	for _, file := range d.pkg.Syntax {
		ast.PreorderStack(file, nil, func(node ast.Node, stack []ast.Node) bool {
			switch n := node.(type) {
			case *ast.AssignStmt:
				if n.Tok != token.DEFINE {
					break
				}
				for i, lhs := range n.Lhs {
					id, _ := lhs.(*ast.Ident)
					if obj := info.Defs[id]; obj != nil {
						if len(n.Rhs) == len(n.Lhs) {
							source[obj] = n.Rhs[i]
						} else if i == 0 && len(n.Rhs) == 1 {
							source[obj] = n.Rhs[0]
						}
					}
				}
			case *ast.CallExpr:
				if shape, ok := renderShapeOf(n, info, d.renders); ok && shape.DataArg >= 0 && shape.DataArg < len(n.Args) {
					direct[ast.Unparen(n.Args[shape.DataArg])] = true
				}
			case *ast.ReturnStmt:
				fn := enclosingHandler(info, stack, nil)
				if fn == nil {
					break
				}
				var result ast.Expr
				if len(n.Results) > 0 {
					result = n.Results[0]
					// 只排除常见的 return nil, err。单独返回 nil 也会改变可用数据。
					if info.Types[result].IsNil() && len(n.Results) == 2 && !info.Types[n.Results[1]].IsNil() &&
						types.Identical(info.TypeOf(n.Results[1]), types.Universe.Lookup("error").Type()) {
						break
					}
					direct[ast.Unparen(result)] = true
				}
				// 裸返回依赖命名结果的赋值路径，和多条非空返回一样不能推断。
				if _, exists := source[fn]; exists {
					result = nil
				}
				source[fn] = result
			case *ast.Ident:
				if v, ok := info.Uses[n].(*types.Var); ok && !direct[n] {
					delete(source, v)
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
	// PrepareResult 仍会渲染显式 nil，但不会合并任何业务字段。
	if info.Types[expr].IsNil() {
		return mapFields(expr.Pos(), nil)
	}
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
			d.source = d.indexOrigins()
		}
		expr = d.source[obj]
	}
	return nil
}
