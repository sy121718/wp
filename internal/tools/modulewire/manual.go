package modulewire

import (
	"errors"
	"fmt"
	"go/ast"
	"go/types"
	"strings"

	"golang.org/x/tools/go/packages"
)

// 显式装配仍以构造实参为准，晚接只认同一模块的 Link，不把其它模块的同名字段算进来。
func checkManual(root *packages.Package, nodes []*node) error {
	type call struct {
		lit  *ast.CompositeLit
		deps *types.Named
	}
	constructors := map[*types.Package][]call{}
	supplied := map[*types.Package]map[string]types.Type{}
	var problems []error
	for _, file := range root.Syntax {
		ast.Inspect(file, func(x ast.Node) bool {
			c, ok := x.(*ast.CallExpr)
			if !ok || len(c.Args) != 1 {
				return true
			}
			sel, ok := c.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			fn, ok := root.TypesInfo.Uses[sel.Sel].(*types.Func)
			if !ok || fn.Pkg() == nil {
				return true
			}
			pkg := fn.Pkg()
			if !strings.HasPrefix(pkg.Path(), prefix) || !strings.HasSuffix(pkg.Path(), "/http") {
				return true
			}
			ctor := strings.HasPrefix(fn.Name(), "New") && strings.HasSuffix(fn.Name(), "Module")
			if !ctor && fn.Name() != "Link" {
				return true
			}
			deps, ok := types.Unalias(root.TypesInfo.TypeOf(c.Args[0])).(*types.Named)
			if !ok || deps.Obj().Pkg() != pkg || !strings.HasSuffix(deps.Obj().Name(), "Deps") {
				return true
			}
			lit, ok := c.Args[0].(*ast.CompositeLit)
			if !ok {
				problems = append(problems, fmt.Errorf("%s：%s 需要显式 Deps 字面量", root.Fset.Position(c.Pos()), fn.Name()))
				return true
			}
			if ctor {
				constructors[pkg] = append(constructors[pkg], call{lit, deps})
			} else {
				if supplied[pkg] == nil {
					supplied[pkg] = map[string]types.Type{}
				}
				for key, typ := range literalFields(root, lit) {
					supplied[pkg][key] = typ
				}
			}
			return true
		})
	}
	for _, n := range nodes {
		if n.shared == "" {
			continue
		}
		calls := constructors[n.pkg.Types]
		if len(calls) == 0 {
			problems = append(problems, fmt.Errorf("共享模块 %s 未找到 New*Module(Deps) 显式构造", n.name))
			continue
		}
		for _, c := range calls {
			fields := literalFields(root, c.lit)
			st, ok := c.deps.Underlying().(*types.Struct)
			if !ok {
				return fmt.Errorf("%s 需要结构体依赖", c.deps)
			}
			for i := 0; i < st.NumFields(); i++ {
				f := st.Field(i)
				_, optional, err := fieldRule(st.Tag(i))
				if err != nil {
					return fmt.Errorf("%s.%s: %w", c.deps, f.Name(), err)
				}
				if optional || fields[f.Name()] != nil {
					continue
				}
				if late := supplied[n.pkg.Types][f.Name()]; late != nil && types.AssignableTo(late, f.Type()) {
					continue
				}
				problems = append(problems, fmt.Errorf("%s：模块 %s 漏传 %s.%s (%s)，请在构造或 Link 时接入", root.Fset.Position(c.lit.Pos()), n.name, c.deps.Obj().Name(), f.Name(), f.Type()))
			}
		}
	}
	return errors.Join(problems...)
}

func literalFields(pkg *packages.Package, lit *ast.CompositeLit) map[string]types.Type {
	fields := map[string]types.Type{}
	for _, e := range lit.Elts {
		kv, ok := e.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		key, ok := kv.Key.(*ast.Ident)
		if !ok || explicitNil(pkg.TypesInfo, kv.Value) {
			continue
		}
		fields[key.Name] = pkg.TypesInfo.TypeOf(kv.Value)
	}
	return fields
}

// 转成接口后，持有空指针的接口本身可能非 nil。显式类型转换也要检查原值。
func explicitNil(info *types.Info, expr ast.Expr) bool {
	for {
		expr = ast.Unparen(expr)
		call, ok := expr.(*ast.CallExpr)
		if !ok || len(call.Args) != 1 || !info.Types[call.Fun].IsType() {
			return info.Types[expr].IsNil()
		}
		expr = call.Args[0]
	}
}
