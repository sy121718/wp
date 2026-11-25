// Package jettest 提供测试期的 Jet 字段检查，不执行模板或业务函数。
package jettest

import (
	"errors"
	"fmt"
	"maps"
	"path"
	"reflect"

	"github.com/CloudyKit/jet/v6"
)

// Context 是一个已知 Go 类型及其明确提供的字段类型；零值表示未知。
type Context struct {
	typ      reflect.Type
	fields   *map[string]reflect.Type
	complete bool
}

// GoValue 从真实夹具取点上下文。只细化指定的接口字段，不从空列表或单个元素猜测其余类型。
func GoValue(sample any, concreteFields ...string) Context {
	ctx := Context{typ: reflect.TypeOf(sample)}
	if len(concreteFields) == 0 {
		return ctx
	}
	v := reflect.Indirect(reflect.ValueOf(sample))
	if v.Kind() != reflect.Struct {
		return ctx
	}
	fields := make(map[string]reflect.Type, len(concreteFields))
	for _, key := range concreteFields {
		f := v.FieldByName(key)
		if f.IsValid() && f.CanInterface() {
			fields[key] = reflect.TypeOf(f.Interface())
		}
	}
	ctx.fields = &fields
	return ctx
}

// ViewMap 取渲染 map 的已知键。只有调用方确认 data 是完整投影时才拒绝缺失根键；嵌套 map 仍开放。
func ViewMap(data map[string]any, complete bool) Context {
	fields := make(map[string]reflect.Type, len(data))
	for key, value := range data {
		fields[key] = reflect.TypeOf(value)
	}
	return Context{typ: reflect.TypeFor[map[string]any](), fields: &fields, complete: complete}
}

// Checker 记录解析入口、已确认的字段和需要执行期验证的动态位置。
type Checker struct {
	set     *jet.Set
	Parsed  map[string]bool
	Checked map[string]int
	Dynamic map[string]map[string]bool
}

// New 使用调用方实际的加载器和模板键，不维护第二套模板源。
func New(set *jet.Set) *Checker {
	return &Checker{set: set, Parsed: map[string]bool{}, Checked: map[string]int{}, Dynamic: map[string]map[string]bool{}}
}

// Check 解析并检查入口与静态 include。Jet 不公开继承/导入后的块表；相关块仅从明确指定的模板提供。
func (c *Checker) Check(name string, dot Context, related ...string) error {
	a := analysis{checker: c, loaded: map[string]*jet.Template{}, problems: map[string]bool{}}
	env := scope{dot: dot, vars: map[string]Context{}, blocks: map[string]*jet.BlockNode{}}
	for _, name := range related {
		if tpl := a.load(name); tpl != nil {
			addBlocks(env.blocks, tpl.Root)
		}
	}
	if tpl := a.load(name); tpl != nil {
		addBlocks(env.blocks, tpl.Root)
		a.enter(tpl.Root, env, tpl.Root)
	}
	return errors.Join(a.errors...)
}

type analysis struct {
	checker  *Checker
	stack    []frame
	loaded   map[string]*jet.Template
	problems map[string]bool
	errors   []error
}

type frame struct {
	node jet.Node
	env  scope
}

type scope struct {
	dot    Context
	vars   map[string]Context
	blocks map[string]*jet.BlockNode
	writes map[string]bool
}

func (s scope) fork() scope {
	return scope{dot: s.dot, vars: maps.Clone(s.vars), blocks: s.blocks, writes: map[string]bool{}}
}

// 子分支可能重赋值外层变量；未确定走哪一支，不把分支前的变量类型当作事实。
func (s scope) forgetWrites(child scope) {
	for key := range child.writes {
		if _, ok := s.vars[key]; ok {
			s.vars[key] = Context{}
			s.writes[key] = true
		}
	}
}

func (a *analysis) load(name string) *jet.Template {
	key := path.Join("/", name)
	if tpl := a.loaded[key]; tpl != nil {
		return tpl
	}
	tpl, err := a.checker.set.GetTemplate(key)
	if err != nil {
		a.problem(fmt.Errorf("%s：%w", name, err))
		return nil
	}
	a.loaded[key] = tpl
	a.checker.Parsed[tpl.ParseName] = true
	return tpl
}

func (a *analysis) problem(err error) {
	if !a.problems[err.Error()] {
		a.problems[err.Error()] = true
		a.errors = append(a.errors, err)
	}
}

func (a *analysis) dynamic(at jet.NodeBase, what string) {
	locations := a.checker.Dynamic[at.TemplatePath]
	if locations == nil {
		locations = map[string]bool{}
		a.checker.Dynamic[at.TemplatePath] = locations
	}
	locations[fmt.Sprintf("%d: %s", at.Line, what)] = true
}

func addBlocks(blocks map[string]*jet.BlockNode, list *jet.ListNode) {
	for _, node := range list.Nodes {
		if block, ok := node.(*jet.BlockNode); ok {
			blocks[block.Name] = block
		}
	}
}

func (a *analysis) enter(node jet.Node, env scope, list *jet.ListNode) {
	for _, active := range a.stack {
		if active.node == node && active.env.dot == env.dot && maps.Equal(active.env.vars, env.vars) && maps.Equal(active.env.blocks, env.blocks) {
			return
		}
	}
	a.stack = append(a.stack, frame{node, env.fork()})
	a.list(list, env)
	a.stack = a.stack[:len(a.stack)-1]
}

func (a *analysis) list(list *jet.ListNode, env scope) {
	if list == nil {
		return
	}
	s := env.fork()
	for _, node := range list.Nodes {
		switch n := node.(type) {
		case *jet.ActionNode:
			a.assign(n.Set, s)
			a.expr(n.Pipe, s)
		case *jet.IfNode:
			cond := s.fork()
			a.assign(n.Set, cond)
			a.expr(n.Expression, cond)
			a.branches(n.List, n.ElseList, cond, cond, s)
			s.forgetWrites(cond)
		case *jet.RangeNode:
			a.loop(n, s)
		case *jet.IncludeNode:
			a.include(n, s)
		case *jet.YieldNode:
			a.yield(n, s)
		case *jet.BlockNode:
			a.block(s.blocks[n.Name], n.Parameters, n.Expression, s)
			if n.Content != nil {
				body := s.fork()
				body.dot = Context{}
				a.list(n.Content, body)
				s.forgetWrites(body)
			}
		case *jet.TryNode:
			fallback := s.fork()
			var onError *jet.ListNode
			if n.Catch != nil {
				onError = n.Catch.List
				if n.Catch.Err != nil {
					fallback.vars[n.Catch.Err.Ident] = Context{}
				}
			}
			a.branches(n.List, onError, s, fallback, s)
		case *jet.ReturnNode:
			a.expr(n.Value, s)
		}
	}
	// 只有 = 可能写回外层；:= 的局部绑定随列表退出。
	for key := range s.writes {
		if _, ok := env.vars[key]; ok {
			env.vars[key] = s.vars[key]
			if env.writes != nil {
				env.writes[key] = true
			}
		}
	}
}

func (a *analysis) branches(yes, no *jet.ListNode, yesScope, noScope, outer scope) {
	left, right := yesScope.fork(), noScope.fork()
	a.list(yes, left)
	a.list(no, right)
	outer.forgetWrites(left)
	outer.forgetWrites(right)
}

func (a *analysis) assign(set *jet.SetNode, s scope) {
	if set == nil {
		return
	}
	for i, lhs := range set.Left {
		var rhs Context
		if i < len(set.Right) {
			rhs = a.expr(set.Right[i], s)
		} else if set.IndexExprGetLookup {
			rhs.typ = reflect.TypeFor[bool]()
		}
		if id, ok := lhs.(*jet.IdentifierNode); ok {
			if !set.Let && rhs != s.vars[id.Ident] {
				s.writes[id.Ident] = true
			}
			s.vars[id.Ident] = rhs
		} else {
			a.expr(lhs, s)
		}
	}
}

func (a *analysis) loop(n *jet.RangeNode, s scope) {
	source := n.Expression
	if n.Set != nil {
		source = n.Set.Right[0]
	}
	t := a.expr(source, s).typ
	key, elem := rangeTypes(t)
	body := s.fork()
	if n.Set == nil || (len(n.Set.Left) == 1 && key != nil) {
		body.dot = Context{typ: elem}
	} else if n.Set != nil && len(n.Set.Left) == 1 && elem == nil {
		// 不知道 Ranger 是否提供索引，不能沿用外层 dot。
		body.dot = Context{}
	}
	if n.Set != nil {
		for i, lhs := range n.Set.Left {
			typ := key
			if i == 1 || key == nil {
				typ = elem
			}
			if id, ok := lhs.(*jet.IdentifierNode); ok {
				body.vars[id.Ident] = Context{typ: typ}
				if !n.Set.Let {
					body.writes[id.Ident] = true
				}
			} else {
				a.expr(lhs, s)
			}
		}
	}
	a.branches(n.List, n.ElseList, body, s, s)
	s.forgetWrites(body)
}

func rangeTypes(t reflect.Type) (key, elem reflect.Type) {
	if t == nil || t.Implements(reflect.TypeFor[jet.Ranger]()) {
		return nil, nil
	}
	switch t = indirect(t); t.Kind() {
	case reflect.Array, reflect.Slice:
		return reflect.TypeFor[int](), t.Elem()
	case reflect.Map:
		return t.Key(), t.Elem()
	case reflect.Chan:
		return nil, t.Elem()
	}
	return nil, nil
}

func (a *analysis) include(n *jet.IncludeNode, s scope) {
	a.expr(n.Name, s)
	child := s.fork()
	if n.Context != nil {
		child.dot = a.expr(n.Context, s)
	}
	name, ok := n.Name.(*jet.StringNode)
	if !ok {
		a.dynamic(n.NodeBase, "动态 include "+n.Name.String())
		return
	}
	key := name.Text
	if !path.IsAbs(key) {
		key = path.Join(path.Dir(n.TemplatePath), key)
	}
	if tpl := a.load(key); tpl != nil {
		child.blocks = maps.Clone(s.blocks)
		addBlocks(child.blocks, tpl.Root)
		a.enter(tpl.Root, child, tpl.Root)
		s.forgetWrites(child)
	}
}

func (a *analysis) yield(n *jet.YieldNode, s scope) {
	if n.IsContent {
		a.expr(n.Expression, s)
		a.dynamic(n.NodeBase, "yield content 的调用点上下文")
		return
	}
	block := s.blocks[n.Name]
	if block == nil {
		a.dynamic(n.NodeBase, "未提供块 "+n.Name+" 的来源")
	}
	called := a.block(block, n.Parameters, n.Expression, s)
	if n.Content != nil {
		// 块可另传点上下文。未知其真实调用时仍检查 content 捕获的局部变量。
		called.dot = Context{}
		a.list(n.Content, called)
		s.forgetWrites(called)
	}
}

func (a *analysis) block(block *jet.BlockNode, params *jet.BlockParameterList, dot jet.Expression, s scope) scope {
	called := s.fork()
	if params != nil {
		for _, param := range params.List {
			called.vars[param.Identifier] = a.expr(param.Expression, called)
		}
	}
	if block != nil && block.Parameters != nil {
		for _, param := range block.Parameters.List {
			if params != nil {
				if _, index := params.Param(param.Identifier); index >= 0 {
					continue
				}
			}
			called.vars[param.Identifier] = a.expr(param.Expression, called)
		}
	}
	if dot != nil {
		called.dot = a.expr(dot, called)
	}
	if block != nil {
		a.enter(block, called, block.List)
		s.forgetWrites(called)
	}
	return called
}
