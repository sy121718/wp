package modulewire

import (
	"fmt"
	"go/ast"
	"go/types"
	"reflect"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"
)

// 实例字段只供显式回接复用。所有构造器均由生成器调用，普通模块无须增加字段。
func (p *plan) inspectHooks(root *packages.Package, wiring *types.Struct) error {
	byName := map[string]*node{}
	byCtor := map[*types.Func]*node{}
	byPackage := map[*types.Package]*node{}
	hooks := map[string]*node{}
	for _, n := range p.routes {
		byName[n.name], byCtor[n.ctor], byPackage[n.pkg.Types] = n, n, n
		hooks["provide"+n.ident()], hooks["ready"+n.ident()] = n, n
		n.late = map[string]types.Type{}
	}
	for i := 0; i < wiring.NumFields(); i++ {
		f := wiring.Field(i)
		if after := reflect.StructTag(wiring.Tag(i)).Get("after"); after != "" {
			if byName[after] == nil {
				return fmt.Errorf("moduleWiring.%s 的 after 来源 %s 未登记", f.Name(), after)
			}
			p.producers[f.Name()] = byName[after]
			continue
		}
		result := pointerTarget(f.Type())
		if result == nil {
			continue
		}
		n := byPackage[result.Obj().Pkg()]
		if n == nil || result != n.result {
			continue
		}
		if n.slot != "" {
			return fmt.Errorf("模块 %s 有多个实例字段 %s、%s", n.name, n.slot, f.Name())
		}
		n.slot = f.Name()
		p.priority = append(p.priority, n)
		p.producers[f.Name()] = n
	}
	for _, n := range p.routes {
		if n.slot == "" {
			p.priority = append(p.priority, n)
		}
	}

	info := root.TypesInfo
	for _, file := range root.Syntax {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil {
				continue
			}
			sig := info.Defs[fn.Name].Type().(*types.Signature)
			name := fn.Name.Name
			if !strings.HasPrefix(name, "provide") && !strings.HasPrefix(name, "ready") {
				continue
			}
			recv := sig.Recv().Type()
			if recv.Underlying() == wiring {
				return fmt.Errorf("%s：%s 必须使用 *moduleWiring 指针接收者", root.Fset.Position(fn.Pos()), name)
			}
			if t := pointerTarget(recv); t == nil || t.Underlying() != wiring {
				continue
			}
			n := hooks[name]
			if n == nil {
				return fmt.Errorf("%s：%s 没有对应的模块", root.Fset.Position(fn.Pos()), name)
			}
			if err := p.hook(root, fn, sig, n); err != nil {
				return fmt.Errorf("%s：%s: %w", root.Fset.Position(fn.Pos()), name, err)
			}
		}
		if err := checkConnections(root, file, wiring, byCtor, byPackage); err != nil {
			return err
		}
	}
	for i := 0; i < wiring.NumFields(); i++ {
		f := wiring.Field(i)
		if after := reflect.StructTag(wiring.Tag(i)).Get("after"); after != "" && !byName[after].ready.IsValid() {
			return fmt.Errorf("moduleWiring.%s 依赖未声明的 ready%s", f.Name(), byName[after].ident())
		}
	}
	return nil
}

func checkConnections(root *packages.Package, file *ast.File, wiring *types.Struct, byCtor map[*types.Func]*node, byPackage map[*types.Package]*node) error {
	info := root.TypesInfo
	var problem error
	ast.Inspect(file, func(x ast.Node) bool {
		if problem != nil {
			return false
		}
		if id, ok := x.(*ast.Ident); ok {
			if fn, ok := info.Uses[id].(*types.Func); ok && byCtor[fn] != nil {
				problem = fmt.Errorf("%s：%s 的构造器由生成器统一调用，请移除手写构造", root.Fset.Position(id.Pos()), byCtor[fn].name)
			}
		}
		c, ok := x.(*ast.CallExpr)
		if !ok || len(c.Args) != 1 {
			return true
		}
		sel, ok := c.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Link" {
			return true
		}
		fn, ok := info.Uses[sel.Sel].(*types.Func)
		if !ok {
			return true
		}
		n := byPackage[fn.Pkg()]
		if n == nil || fn.Signature().Recv() == nil || pointerTarget(fn.Signature().Recv().Type()) != n.result {
			return true
		}
		deps, ok := types.Unalias(info.TypeOf(c.Args[0])).(*types.Named)
		if !ok || !strings.HasSuffix(deps.Obj().Name(), "Deps") {
			return true
		}
		// 其它临时实例上的 Link 不能满足当前组合根的依赖。
		field, ok := ast.Unparen(sel.X).(*ast.SelectorExpr)
		if !ok || field.Sel.Name != n.slot || info.Selections[field] == nil {
			problem = fmt.Errorf("%s：%s.Link 应直接连接 moduleWiring 的实例字段", root.Fset.Position(c.Pos()), n.name)
			return false
		}
		t := pointerTarget(info.TypeOf(field.X))
		if t == nil || t.Underlying() != wiring {
			problem = fmt.Errorf("%s：%s.Link 的实例来源必须是 moduleWiring", root.Fset.Position(c.Pos()), n.name)
			return false
		}
		lit, ok := c.Args[0].(*ast.CompositeLit)
		if !ok {
			problem = fmt.Errorf("%s：Link 需要具名依赖字面量", root.Fset.Position(c.Pos()))
			return false
		}
		if err := readFields(info, lit, n.late); err != nil {
			problem = fmt.Errorf("%s：%s.Link: %w", root.Fset.Position(c.Pos()), n.name, err)
		}
		return true
	})
	return problem
}

// provide 只负责无法按类型确定的部分。闭包中的取值在实际调用时发生，不作为构造顺序。
// ready 在所属实例写入后立即运行，失败时保留原始错误并停止装配。
func (p *plan) hook(root *packages.Package, fn *ast.FuncDecl, sig *types.Signature, n *node) error {
	errType := types.Universe.Lookup("error").Type()
	results := sig.Results()
	ready := strings.HasPrefix(fn.Name.Name, "ready")
	if sig.Params().Len() != 0 {
		return fmt.Errorf("不能有参数")
	}
	if ready {
		if n.slot == "" || results.Len() != 1 || !types.Identical(results.At(0).Type(), errType) {
			return fmt.Errorf("需要实例字段，且必须返回 error")
		}
		n.ready = fn.Name.Pos()
	} else {
		if results.Len() < 1 || results.Len() > 2 || !types.Identical(results.At(0).Type(), n.deps) || results.Len() == 2 && !types.Identical(results.At(1).Type(), errType) {
			return fmt.Errorf("必须返回 %s 或 (%s, error)", n.deps, n.deps)
		}
		n.provider, n.providerErr = fn.Name.Pos(), results.Len() == 2
	}
	info := root.TypesInfo
	var problem error
	ast.Inspect(fn.Body, func(x ast.Node) bool {
		if problem != nil {
			return false
		}
		switch v := x.(type) {
		case *ast.FuncLit:
			return false
		case *ast.SelectorExpr:
			id, ok := v.X.(*ast.Ident)
			if !ok || info.Uses[id] != sig.Recv() {
				break
			}
			dep := p.producers[v.Sel.Name]
			if dep != nil && !(ready && dep == n) && !slices.ContainsFunc(n.requires, func(r prerequisite) bool { return r.module == dep && r.method == fn.Name.Name }) {
				n.requires = append(n.requires, prerequisite{dep, fn.Name.Name, v.Sel.Pos()})
			}
		case *ast.ReturnStmt:
			if ready {
				break
			}
			if len(v.Results) != results.Len() {
				problem = fmt.Errorf("请直接返回具名字段字面量")
				break
			}
			lit, ok := v.Results[0].(*ast.CompositeLit)
			if !ok {
				problem = fmt.Errorf("请直接返回具名字段字面量")
				break
			}
			if n.providerErr && !info.Types[v.Results[1]].IsNil() {
				if len(lit.Elts) != 0 {
					problem = fmt.Errorf("错误分支应返回空依赖和错误")
				}
				break
			}
			if n.supplied != nil {
				problem = fmt.Errorf("只能有一个成功出口")
				break
			}
			n.supplied = map[string]types.Type{}
			problem = readFields(info, lit, n.supplied)
		}
		return true
	})
	if problem == nil && !ready && n.supplied == nil {
		return fmt.Errorf("缺少返回依赖的成功出口")
	}
	return problem
}

func readFields(info *types.Info, lit *ast.CompositeLit, fields map[string]types.Type) error {
	for _, e := range lit.Elts {
		kv, ok := e.(*ast.KeyValueExpr)
		if !ok {
			return fmt.Errorf("依赖必须写明字段名")
		}
		id, ok := kv.Key.(*ast.Ident)
		if !ok {
			return fmt.Errorf("请使用具名结构体字段")
		}
		key := id.Name
		if explicitNil(info, kv.Value) {
			return fmt.Errorf("字段 %s 显式传入 nil", key)
		}
		if fields[key] != nil {
			return fmt.Errorf("重复赋值字段 %s", key)
		}
		fields[key] = info.TypeOf(kv.Value)
	}
	return nil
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
