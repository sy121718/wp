package jettest

import (
	"fmt"
	"reflect"

	"github.com/CloudyKit/jet/v6"
)

func indirect(typ reflect.Type) reflect.Type {
	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	return typ
}

func (a *analysis) member(base Context, name string, at jet.NodeBase, expr string) Context {
	if base.fields != nil {
		if typ, ok := (*base.fields)[name]; ok {
			a.checker.Checked[at.TemplatePath]++
			return Context{typ: typ}
		}
	}
	if base.complete {
		a.problem(fmt.Errorf("%s:%d: 视图没有渲染键 %s（%s）", at.TemplatePath, at.Line, name, expr))
		return Context{}
	}
	if base.typ != nil {
		typ := indirect(base.typ)
		// Jet 优先查方法，再查字段或 map 键。
		methodType := typ
		if typ.Kind() != reflect.Interface {
			methodType = reflect.PointerTo(typ)
		}
		if method, ok := methodType.MethodByName(name); ok {
			a.checker.Checked[at.TemplatePath]++
			return Context{typ: method.Type}
		}
		switch typ.Kind() {
		case reflect.Map:
			a.dynamic(at, "map 键 "+expr)
			return Context{typ: typ.Elem()}
		case reflect.Interface:
			// 只有执行期才有实际类型。
		default:
			if typ.Kind() == reflect.Struct {
				if field, ok := typ.FieldByName(name); ok && field.IsExported() {
					a.checker.Checked[at.TemplatePath]++
					return Context{typ: field.Type}
				}
			}
			a.problem(fmt.Errorf("%s:%d: %s 没有导出字段或方法 %s（%s）", at.TemplatePath, at.Line, typ, name, expr))
			return Context{}
		}
	}
	a.dynamic(at, "未知上下文 "+expr)
	return Context{}
}

func (a *analysis) chain(base Context, fields []string, at jet.NodeBase, expr string) Context {
	for _, name := range fields {
		base = a.member(base, name, at, expr)
	}
	return base
}

func (a *analysis) expr(node jet.Node, s scope) Context {
	switch n := node.(type) {
	case *jet.FieldNode:
		return a.chain(s.dot, n.Ident, n.NodeBase, n.String())
	case *jet.ChainNode:
		return a.chain(a.expr(n.Node, s), n.Field, n.NodeBase, n.String())
	case *jet.IndexExprNode:
		base := a.expr(n.Base, s)
		a.expr(n.Index, s)
		if name, ok := n.Index.(*jet.StringNode); ok {
			return a.member(base, name.Text, n.NodeBase, n.String())
		}
		if base.typ != nil {
			switch typ := indirect(base.typ); typ.Kind() {
			case reflect.Array, reflect.Slice, reflect.Map:
				return Context{typ: typ.Elem()}
			}
		}
		a.dynamic(n.NodeBase, "动态下标 "+n.String())
	case *jet.SliceExprNode:
		base := a.expr(n.Base, s)
		a.expr(n.Index, s)
		a.expr(n.EndIndex, s)
		if base.typ != nil {
			switch typ := indirect(base.typ); typ.Kind() {
			case reflect.Array:
				return Context{typ: reflect.SliceOf(typ.Elem())}
			case reflect.Slice, reflect.String:
				return Context{typ: typ}
			}
		}
	case *jet.IdentifierNode:
		if n.Ident == "." {
			return s.dot
		}
		if v, ok := s.vars[n.Ident]; ok {
			return v
		}
		if v, ok := a.checker.set.LookupGlobal(n.Ident); ok {
			if wrapped, ok := v.(reflect.Value); ok && wrapped.IsValid() {
				return Context{typ: wrapped.Type()}
			}
		}
	case *jet.PipeNode:
		var result Context
		if n != nil {
			for i, cmd := range n.Cmds {
				result = a.call(&cmd.CallExprNode, s, i > 0)
			}
		}
		return result
	case *jet.CallExprNode:
		return a.call(n, s, true)
	case *jet.TernaryExprNode:
		a.expr(n.Boolean, s)
		left, right := a.expr(n.Left, s), a.expr(n.Right, s)
		if left == right {
			return left
		}
	case *jet.NotExprNode:
		a.expr(n.Expr, s)
		return Context{typ: reflect.TypeFor[bool]()}
	case *jet.LogicalExprNode:
		return a.compare(n.Left, n.Right, s)
	case *jet.ComparativeExprNode:
		return a.compare(n.Left, n.Right, s)
	case *jet.NumericComparativeExprNode:
		return a.compare(n.Left, n.Right, s)
	case *jet.AdditiveExprNode:
		a.expr(n.Left, s)
		a.expr(n.Right, s)
	case *jet.MultiplicativeExprNode:
		a.expr(n.Left, s)
		a.expr(n.Right, s)
	case *jet.BoolNode:
		return Context{typ: reflect.TypeFor[bool]()}
	case *jet.StringNode:
		return Context{typ: reflect.TypeFor[string]()}
	case *jet.NumberNode:
		// Jet 优先把可表示为浮点数的字面量求值成 float64。
		switch {
		case n.IsFloat:
			return Context{typ: reflect.TypeFor[float64]()}
		case n.IsInt:
			return Context{typ: reflect.TypeFor[int64]()}
		case n.IsUint:
			return Context{typ: reflect.TypeFor[uint64]()}
		}
	}
	return Context{}
}

func (a *analysis) compare(left, right jet.Expression, s scope) Context {
	a.expr(left, s)
	a.expr(right, s)
	return Context{typ: reflect.TypeFor[bool]()}
}

func (a *analysis) call(n *jet.CallExprNode, s scope, forced bool) Context {
	fn := a.expr(n.BaseExpr, s)
	for _, arg := range n.Exprs {
		a.expr(arg, s)
	}
	if n.Exprs == nil && !forced {
		return fn
	}
	typ := fn.typ
	if typ != nil && typ.Kind() == reflect.Func && typ.NumOut() > 0 && typ != reflect.TypeFor[jet.Func]() {
		return Context{typ: typ.Out(0)}
	}
	return Context{}
}
