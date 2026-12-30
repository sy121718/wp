// Copyright 2016 José Santos <henrique_1609@me.com>
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"reflect"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unsafe"

	"github.com/CloudyKit/fastprinter"
)

var (
	funcType       = reflect.TypeOf(Func(nil))
	stringerType   = reflect.TypeOf((*fmt.Stringer)(nil)).Elem()
	rangerType     = reflect.TypeOf((*Ranger)(nil)).Elem()
	rendererType   = reflect.TypeOf((*Renderer)(nil)).Elem()
	safeWriterType = reflect.TypeOf(SafeWriter(nil))
	intType        = reflect.TypeOf(0)
	pool_State     = sync.Pool{
		New: func() any {
			r := &Runtime{escapeeWriter: new(escapeeWriter)}
			r.scope = &r.rootScope
			return r
		},
	}
)

// Renderer is used to detect if a value has its own rendering logic. If the value an action evaluates to implements this
// interface, it will not be printed using github.com/CloudyKit/fastprinter, instead, its Render() method will be called
// and is responsible for writing the value to the render output.
type Renderer interface {
	Render(*Runtime)
}

// RendererFunc func implementing interface Renderer
type RendererFunc func(*Runtime)

func (renderer RendererFunc) Render(r *Runtime) {
	renderer(r)
}

type escapeeWriter struct {
	Writer io.Writer
	set    *Set
}

func (w *escapeeWriter) Write(b []byte) (int, error) {
	if w.set.escapee == nil {
		w.Writer.Write(b)
	} else {
		w.set.escapee(w.Writer, b)
	}
	return 0, nil
}

// WriteString 零拷贝把 string 交给 escapee 或底层 Writer，避免 string→[]byte 堆分配。
func (w *escapeeWriter) WriteString(s string) error {
	if len(s) == 0 {
		return nil
	}
	b := unsafe.Slice(unsafe.StringData(s), len(s))
	if w.set.escapee == nil {
		_, err := w.Writer.Write(b)
		return err
	}
	w.set.escapee(w.Writer, b)
	return nil
}

// 写出已渲染的 HTML，不重复转义。支持 StringWriter 的目的地可直接接收捕获的字符串。
func (st *Runtime) writeRawString(s string) {
	n, err := io.WriteString(st.Writer, s)
	if err != nil {
		panic(err)
	}
	if n != len(s) {
		panic(io.ErrShortWrite)
	}
}

// slotCaptureFrame 保存块级 `<template x-slot="...">` 捕获期间暂存的底层 Writer 与缓冲。
type slotCaptureFrame struct {
	name   string
	prev   io.Writer
	buf    strings.Builder
	parent *slotCaptureFrame
}

// runtimeExtra 聚合极少使用的冷字段（once/push/stack/具名插槽），按需分配；
// 让 Runtime 主体保持紧凑，95% 不含这些特性的模板渲染路径零开销。
type runtimeExtra struct {
	onceSeen     map[string]struct{}
	stacks       map[string][]string
	pendingSlots map[string]string
	activeSlots  map[string]string
	capture      *slotCaptureFrame
}

// Runtime this type holds the state of the execution of an template
type Runtime struct {
	*escapeeWriter
	*scope
	// rootScope 内嵌在 Runtime 中，每次 Execute 归还池时直接清零复用，
	// 避免每轮渲染在堆上重新分配一个 &scope{}。
	rootScope scope
	// 只复用已退出、清空的局部作用域。调用方提供的根变量表不参与复用。
	spareScopes [8]*scope
	spareCount  int
	content     func(*Runtime, Expression)

	context reflect.Value
	// requestCtx 是请求级 Go context（与模板点上下文 context 字段无关，
	// 后者由 Context() 暴露，语义不能混用）。
	requestCtx  context.Context
	requestDone <-chan struct{}

	// extra 仅在模板实际调用 once()/push() 时按需分配。
	extra *runtimeExtra
	// 无指针标量与固定缓冲置于尾部，收窄 GC 指针扫描前缀（T67-B）。
	includeDepth int
	numBuf       [24]byte
}

func (r *Runtime) ensureExtra() *runtimeExtra {
	if r.extra == nil {
		r.extra = &runtimeExtra{}
	}
	return r.extra
}

// Context returns the current context value
func (r *Runtime) Context() reflect.Value {
	return r.context
}

// RequestContext 返回 ExecuteContext 传入的请求级 context；
// 未经 ExecuteContext 执行时返回 context.Background()。
func (r *Runtime) RequestContext() context.Context {
	if r.requestCtx == nil {
		return context.Background()
	}
	return r.requestCtx
}

func (st *Runtime) newScope() {
	var local *scope
	if st.spareCount == 0 {
		local = &scope{variables: make(VarMap)}
	} else {
		st.spareCount--
		local = st.spareScopes[st.spareCount]
		st.spareScopes[st.spareCount] = nil
	}
	local.parent, local.blocks = st.scope, st.blocks
	st.scope = local
}

// 退出时校验入栈的实际帧。异常展开或 yield 切回调用环境时，不回收仍可能被引用的帧。
func (st *Runtime) releaseScope(local *scope) {
	if local != st.scope || local == &st.rootScope {
		return
	}
	st.scope = local.parent
	if st.spareCount == len(st.spareScopes) || len(local.variables) > 14 {
		return
	}
	// 列表的每一行可复用同一张参数表。clear 不缩容，后续即便只写入
	// 少量变量，曾超过 8 项的表也只保留到本次执行结束。
	if len(local.variables) > 8 {
		local.executeOnly = true
	}
	clear(local.variables)
	local.nameBits = 0
	local.parent, local.blocks = nil, nil
	st.spareScopes[st.spareCount] = local
	st.spareCount++
}

type scope struct {
	parent      *scope
	variables   VarMap
	blocks      map[string]*BlockNode
	executeOnly bool
	nameBits    uint32
}

// 局部变量标记只排除一定不在本层的名字，碰撞仍按原键查表。
// 外部传入的根变量表可以随时修改，不使用标记。
func variableBit(name string) uint32 {
	if name == "" {
		return 1
	}
	// 首字节与长度共同选取 32 位中的一位，区分同前缀的局部变量。
	return uint32(1) << ((int(name[0]) + len(name)*7) & 31)
}

func (s *scope) bind(name string, value reflect.Value) {
	s.variables[name] = value
	s.nameBits |= variableBit(name)
}

func (s scope) sortedBlocks() []string {
	r := make([]string, 0, len(s.blocks))
	for k := range s.blocks {
		r = append(r, k)
	}
	sort.Strings(r)
	return r
}

// YieldBlock yields a block in the current context, will panic if the context is not available
func (st *Runtime) YieldBlock(name string, context any) {
	block, found := st.getBlock(name)

	if !found {
		panic(fmt.Errorf("Block %q was not found!!", name))
	}

	if context != nil {
		current := st.context
		st.context = reflect.ValueOf(context)
		st.executeList(block.List)
		st.context = current
	}

	st.executeList(block.List)
}

func (st *scope) getBlock(name string) (block *BlockNode, found bool) {
	block, found = st.blocks[name]
	for !found && st.parent != nil {
		st = st.parent
		block, found = st.blocks[name]
	}
	return
}

func (state *Runtime) setValue(name string, val reflect.Value) error {
	// try changing existing variable in current or parent scope
	sc := state.scope
	for sc != nil {
		if _, ok := sc.variables[name]; ok {
			sc.bind(name, val)
			return nil
		}
		sc = sc.parent
	}

	return fmt.Errorf("could not assign %q = %v because variable %q is uninitialised", name, val, name)
}

// LetGlobal sets or initialises a variable in the top-most template scope.
func (state *Runtime) LetGlobal(name string, val any) {
	sc := state.scope

	// walk up to top-most valid scope
	for sc.parent != nil && sc.parent.variables != nil {
		sc = sc.parent
	}

	sc.bind(name, reflect.ValueOf(val))
}

// Set sets an existing variable in the template scope it lives in.
func (state *Runtime) Set(name string, val any) error {
	return state.setValue(name, reflect.ValueOf(val))
}

// Let initialises a variable in the current template scope (possibly shadowing an existing variable of the same name in a parent scope).
func (state *Runtime) Let(name string, val any) {
	state.scope.bind(name, reflect.ValueOf(val))
}

// SetOrLet calls Set() (if a variable with the given name is visible from the current scope) or Let() (if there is no variable with the given name in the current or any parent scope).
func (state *Runtime) SetOrLet(name string, val any) {
	_, err := state.resolve(name)
	if err != nil {
		state.Let(name, val)
	} else {
		state.Set(name, val)
	}
}

// Resolve resolves a value from the execution context.
func (state *Runtime) resolve(name string) (reflect.Value, error) {
	if name == "." {
		return state.context, nil
	}

	// 从内向外按原作用域顺序查找，标记碰撞不影响局部遮蔽。
	bit := variableBit(name)
	for sc := state.scope; sc != nil; sc = sc.parent {
		if sc.parent != nil && sc.nameBits&bit == 0 {
			continue
		}
		v, ok := sc.variables[name]
		if ok {
			return indirectEface(v), nil
		}
	}

	// try globals（无锁读取不可变快照，消除高并发 RWMutex 竞争）
	if v, ok := state.set.globalsMap()[name]; ok {
		return indirectEface(v), nil
	}

	// try default variables
	v, ok := defaultVariables[name]
	if ok {
		// Release 模式不暴露 dump：它会打印整个作用域（含业务数据与内部路径），
		// 只允许在开发模式（InDevelopmentMode）下使用。
		if name == "dump" && !state.set.dumpAvailable() {
			return reflect.Value{}, fmt.Errorf("identifier %q is only available in development mode", name)
		}
		return indirectEface(v), nil
	}

	return reflect.Value{}, fmt.Errorf("identifier %q not available in current (%+v) or parent scope, global, or default variables", name, state.scope.variables)
}

// Resolve calls resolve() and ignores any errors, meaning it may return a zero reflect.Value.
func (state *Runtime) Resolve(name string) reflect.Value {
	v, _ := state.resolve(name)
	return v
}

// Resolve calls resolve() and panics if there is an error.
func (state *Runtime) MustResolve(name string) reflect.Value {
	v, err := state.resolve(name)
	if err != nil {
		panic(err)
	}
	return v
}

func (st *Runtime) recover(err *error) {
	recovered := recover()
	var scopeKeys []string
	if recovered != nil {
		// 仅在错误路径、重置 rootScope 之前收集可见变量名，正常路径零开销。
		scopeKeys = collectScopeKeys(st.scope)
	}
	st.reset()
	pool_State.Put(st)
	if recovered != nil {
		var ok bool
		if _, ok = recovered.(runtime.Error); ok {
			panic(recovered)
		}
		*err, ok = recovered.(error)
		if !ok {
			panic(recovered)
		}
		var te *TemplateError
		if errors.As(*err, &te) && te.ScopeKeys == nil {
			te.ScopeKeys = scopeKeys
		}
	}
}

// 异常中断的调用栈直接丢弃，不从中回收帧，也不保留请求、模板或输出缓冲。
func (st *Runtime) reset() {
	st.spareCount = len(slices.DeleteFunc(st.spareScopes[:st.spareCount], func(local *scope) bool {
		return local.executeOnly
	}))
	*st.escapeeWriter = escapeeWriter{}
	st.content = nil
	st.includeDepth = 0
	st.rootScope = scope{}
	st.scope = &st.rootScope
	st.context = reflect.Value{}
	st.requestCtx = nil
	st.requestDone = nil
	st.extra = nil
}

// collectScopeKeys 返回 scope 链上出现的全部变量名（去重、排序）。
func collectScopeKeys(s *scope) []string {
	seen := map[string]struct{}{}
	for sc := s; sc != nil; sc = sc.parent {
		for k := range sc.variables {
			seen[k] = struct{}{}
		}
	}
	if len(seen) == 0 {
		return nil
	}
	keys := make([]string, 0, len(seen))
	for k := range seen {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func (st *Runtime) executeSet(left Expression, right reflect.Value) {
	typ := left.Type()
	if typ == NodeIdentifier {
		err := st.setValue(left.(*IdentifierNode).Ident, right)
		if err != nil {
			left.error(err)
		}
		return
	}
	var value reflect.Value
	var fields []string
	if typ == NodeChain {
		chain := left.(*ChainNode)
		value = st.evalPrimaryExpressionGroup(chain.Node)
		fields = chain.Field
	} else {
		fields = left.(*FieldNode).Ident
		value = st.context
	}
	lef := len(fields) - 1
	for i := 0; i < lef; i++ {
		var err error
		value, err = resolveIndex(value, reflect.Value{}, fields[i])
		if err != nil {
			left.errorf("%v", err)
		}
	}

RESTART:
	switch value.Kind() {
	case reflect.Ptr:
		value = value.Elem()
		goto RESTART
	case reflect.Struct:
		field, err := visibleStructField(value, fields[lef])
		if err != nil {
			left.error(err)
		}
		if !field.CanSet() {
			left.errorf("identifier %q is not writable in the current scope", fields[lef])
		}
		field.Set(right)
	case reflect.Map:
		value.SetMapIndex(reflect.ValueOf(&fields[lef]).Elem(), right)
	}
}

func (st *Runtime) executeSetList(set *SetNode) {
	if set.IndexExprGetLookup {
		value := st.evalPrimaryExpressionGroup(set.Right[0])
		if set.Left[0].Type() != NodeUnderscore {
			st.executeSet(set.Left[0], value)
		}
		if set.Left[1].Type() != NodeUnderscore {
			if value.IsValid() {
				st.executeSet(set.Left[1], valueBoolTRUE)
			} else {
				st.executeSet(set.Left[1], valueBoolFALSE)
			}
		}
	} else {
		for i := 0; i < len(set.Left); i++ {
			value := st.evalPrimaryExpressionGroup(set.Right[i])
			if set.Left[i].Type() != NodeUnderscore {
				st.executeSet(set.Left[i], value)
			}
		}
	}
}

func (st *Runtime) executeLetList(set *SetNode) {
	if set.IndexExprGetLookup {
		value := st.evalPrimaryExpressionGroup(set.Right[0])
		if set.Left[0].Type() != NodeUnderscore {
			st.bind(set.Left[0].(*IdentifierNode).Ident, value)
		}
		if set.Left[1].Type() != NodeUnderscore {
			if value.IsValid() {
				st.bind(set.Left[1].(*IdentifierNode).Ident, valueBoolTRUE)
			} else {
				st.bind(set.Left[1].(*IdentifierNode).Ident, valueBoolFALSE)
			}
		}
	} else {
		for i := 0; i < len(set.Left); i++ {
			value := st.evalPrimaryExpressionGroup(set.Right[i])
			if set.Left[i].Type() != NodeUnderscore {
				st.bind(set.Left[i].(*IdentifierNode).Ident, value)
			}
		}
	}
}

func (st *Runtime) executeYieldBlock(block *BlockNode, blockParam, yieldParam *BlockParameterList, expression Expression, content *ListNode) {

	// 调用方提供的参数在调用位置求值，避免被同名组件参数遮蔽。
	caller := st.scope
	needNewScope := len(blockParam.List) > 0 || len(yieldParam.List) > 0
	if needNewScope {
		st.newScope()
		for i := 0; i < len(yieldParam.List); i++ {
			p := &yieldParam.List[i]

			if p.Expression == nil {
				block.errorf("missing name for block parameter '%s'", blockParam.List[i].Identifier)
			}

			local := st.scope
			if blockParam != yieldParam {
				st.scope = caller
			}
			value := st.evalPrimaryExpressionGroup(p.Expression)
			st.scope = local
			st.bind(p.Identifier, value)
		}
		for i := 0; i < len(blockParam.List); i++ {
			p := &blockParam.List[i]
			if _, found := st.variables[p.Identifier]; !found {
				if p.Expression == nil {
					st.bind(p.Identifier, valueBoolFALSE)
				} else {
					st.bind(p.Identifier, st.evalPrimaryExpressionGroup(p.Expression))
				}
			}
		}
	}

	// 具名插槽帧切换：仅当本轮渲染实际用过插槽时生效（未用时 st.extra == nil，零开销）。
	// 调用方在 yield 之前用 slot()/slotRaw() 写入 pendingSlots，进入 block 时原子认领为
	// activeSlots；退出 block 时自动恢复父级 prevSlots，保证嵌套与递归组件绝不串槽。
	var prevSlots map[string]string
	hasSlotFrame := st.extra != nil && (st.extra.pendingSlots != nil || st.extra.activeSlots != nil)
	if hasSlotFrame {
		prevSlots = st.extra.activeSlots
		st.extra.activeSlots = st.extra.pendingSlots
		st.extra.pendingSlots = nil
	}

	mycontent := st.content
	if content != nil {
		myscope := st.scope
		st.content = func(st *Runtime, expression Expression) {
			outscope := st.scope
			outcontent := st.content
			var outSlots map[string]string
			if st.extra != nil {
				outSlots = st.extra.activeSlots
				st.extra.activeSlots = prevSlots
			}

			st.scope = myscope
			st.content = mycontent

			if expression != nil {
				context := st.context
				st.context = st.evalPrimaryExpressionGroup(expression)
				st.executeList(content)
				st.context = context
			} else {
				st.executeList(content)
			}

			if st.extra != nil {
				st.extra.activeSlots = outSlots
			}
			st.scope = outscope
			st.content = outcontent
		}
	}

	if expression != nil {
		context := st.context
		st.context = st.evalPrimaryExpressionGroup(expression)
		st.executeList(block.List)
		st.context = context
	} else {
		st.executeList(block.List)
	}

	if hasSlotFrame && st.extra != nil {
		st.extra.activeSlots = prevSlots
	}
	st.content = mycontent
	if needNewScope {
		st.releaseScope(st.scope)
	}
}

// nil 和 Background 的 Done 通道为空，热路径无需调用 context.Err 或创建计时器。
func (st *Runtime) checkCanceled() {
	if st.requestDone != nil {
		select {
		case <-st.requestDone:
			panic(st.requestCtx.Err())
		default:
		}
	}
}

func (st *Runtime) executeList(list *ListNode) (returnValue reflect.Value) {
	// 同一列表中的所有声明共享作用域。循环外只登记一次清理，避免每次迭代创建动态 defer。
	var local *scope
	defer func() {
		if local != nil {
			st.releaseScope(local)
		}
	}()

	for i := 0; i < len(list.Nodes); i++ {
		st.checkCanceled()
		node := list.Nodes[i]
		switch node.Type() {

		case NodeText:
			node := node.(*TextNode)
			_, err := st.Writer.Write(node.Text)
			if err != nil {
				node.error(err)
			}
		case NodeAction:
			node := node.(*ActionNode)
			if node.Set != nil {
				if node.Set.Let {
					if local == nil {
						st.newScope()
						local = st.scope
					}
					st.executeLetList(node.Set)
				} else {
					st.executeSetList(node.Set)
				}
			}
			if node.Pipe != nil {
				v, safeWriter := st.evalPipelineExpression(node.Pipe)
				if !safeWriter && v.IsValid() {
					// 热路径快速分流：精确匹配内置 string / int（不误伤自定义类型与 Renderer），
					// 绕开 Implements(rendererType) 与 fastprinter 通用反射开关，实现零分配输出。
					switch v.Type() {
					case stringType:
						if err := st.escapeeWriter.WriteString(v.String()); err != nil {
							node.error(err)
						}
					case intType:
						if _, err := st.Writer.Write(strconv.AppendInt(st.numBuf[:0], v.Int(), 10)); err != nil {
							node.error(err)
						}
					default:
						if v.Type().Implements(rendererType) {
							v.Interface().(Renderer).Render(st)
						} else {
							_, err := fastprinter.PrintValue(st.escapeeWriter, v)
							if err != nil {
								node.error(err)
							}
						}
					}
				}
			}
		case NodeIf:
			node := node.(*IfNode)
			var isLet bool
			if node.Set != nil {
				if node.Set.Let {
					isLet = true
					st.newScope()
					st.executeLetList(node.Set)
				} else {
					st.executeSetList(node.Set)
				}
			}

			if st.evalCondition(node.Expression) {
				returnValue = st.executeList(node.List)
			} else if node.ElseList != nil {
				returnValue = st.executeList(node.ElseList)
			}
			if isLet {
				st.releaseScope(st.scope)
			}
		case NodeRange:
			returnValue = st.executeRange(node.(*RangeNode), returnValue)
		case NodeTry:
			node := node.(*TryNode)
			returnValue = st.executeTry(node)
		case NodeYield:
			node := node.(*YieldNode)
			if node.IsContent {
				if st.content != nil {
					st.content(st, node.Expression)
				}
			} else {
				block, found := st.getBlock(node.Name)
				if !found || block == nil {
					node.errorf("unresolved block %q!", node.Name)
				}
				st.executeYieldBlock(block, block.Parameters, node.Parameters, node.Expression, node.Content)
			}
		case NodeBlock:
			node := node.(*BlockNode)
			block, found := st.getBlock(node.Name)
			if !found {
				block = node
			}
			st.executeYieldBlock(block, block.Parameters, block.Parameters, block.Expression, block.Content)
		case NodeInclude:
			node := node.(*IncludeNode)
			returnValue = st.executeInclude(node)
		case NodeReturn:
			node := node.(*ReturnNode)
			returnValue = st.evalPrimaryExpressionGroup(node.Value)
		}
	}

	st.checkCanceled()
	return returnValue
}

// try 和 isset 在捕获异常后还会继续执行。只恢复词法环境，不撤销对外层变量的赋值。
type renderFrame struct {
	scope                     *scope
	content                   func(*Runtime, Expression)
	dot                       reflect.Value
	writer                    io.Writer
	activeSlots, pendingSlots map[string]string
	capture                   *slotCaptureFrame
}

func (st *Runtime) frame() renderFrame {
	f := renderFrame{scope: st.scope, content: st.content, dot: st.context, writer: st.Writer}
	if st.extra != nil {
		f.activeSlots, f.pendingSlots, f.capture = st.extra.activeSlots, st.extra.pendingSlots, st.extra.capture
	}
	return f
}

func (st *Runtime) restore(f renderFrame) {
	st.scope, st.content, st.context, st.Writer = f.scope, f.content, f.dot, f.writer
	if st.extra != nil {
		st.extra.activeSlots, st.extra.pendingSlots, st.extra.capture = f.activeSlots, f.pendingSlots, f.capture
	}
}

func (st *Runtime) executeTry(try *TryNode) (returnValue reflect.Value) {
	caller := st.frame()
	buf := new(bytes.Buffer)

	defer func() {
		r := recover()

		// copy buffered render output to writer only if no panic occurred
		if r == nil {
			if _, err := buf.WriteTo(caller.writer); err != nil {
				panic(err)
			}
		} else {
			st.restore(caller)
			st.checkCanceled()
			if try.Catch != nil {
				if try.Catch.Err != nil {
					st.newScope()
					st.scope.bind(try.Catch.Err.Ident, reflect.ValueOf(r))
				}
				if try.Catch.List != nil {
					returnValue = st.executeList(try.Catch.List)
				}
				if try.Catch.Err != nil {
					st.releaseScope(st.scope)
				}
			}
		}
	}()

	st.Writer = buf
	defer func() { st.Writer = caller.writer }()

	return st.executeList(try.List)
}

func (st *Runtime) executeInclude(node *IncludeNode) (returnValue reflect.Value) {
	if st.includeDepth >= 100_000 {
		node.errorf("maximum 'include' depth (100000) exceeded")
	}
	st.includeDepth++
	defer func() { st.includeDepth-- }()

	var templatePath string
	name := st.evalPrimaryExpressionGroup(node.Name)
	if !name.IsValid() {
		node.errorf("evaluating name of template to include: name is not a valid value")
	}
	if name.Type().Implements(stringerType) {
		templatePath = name.String()
	} else if name.Kind() == reflect.String {
		templatePath = name.String()
	} else {
		node.errorf("evaluating name of template to include: unexpected expression type %q", getTypeString(name))
	}

	t, err := st.set.getSiblingTemplate(templatePath, node.TemplatePath, true)
	if err != nil {
		node.error(err)
		return reflect.Value{}
	}

	st.newScope()
	defer st.releaseScope(st.scope)

	st.blocks = t.processedBlocks

	var context reflect.Value
	if node.Context != nil {
		context = st.context
		defer func() { st.context = context }()
		st.context = st.evalPrimaryExpressionGroup(node.Context)
	}

	Root := t.Root
	for t.extends != nil {
		t = t.extends
		Root = t.Root
	}

	return st.executeList(Root)
}

var (
	valueBoolTRUE  = reflect.ValueOf(true)
	valueBoolFALSE = reflect.ValueOf(false)
)

func (st *Runtime) evalPrimaryExpressionGroup(node Expression) reflect.Value {
	switch node.Type() {
	case NodeAdditiveExpr:
		return st.evalAdditiveExpression(node.(*AdditiveExprNode))
	case NodeMultiplicativeExpr:
		return st.evalMultiplicativeExpression(node.(*MultiplicativeExprNode))
	case NodeComparativeExpr:
		return st.evalComparativeExpression(node.(*ComparativeExprNode))
	case NodeNumericComparativeExpr:
		return st.evalNumericComparativeExpression(node.(*NumericComparativeExprNode))
	case NodeLogicalExpr:
		return st.evalLogicalExpression(node.(*LogicalExprNode))
	case NodeNotExpr:
		return reflect.ValueOf(!st.evalCondition(node.(*NotExprNode).Expr))
	case NodeCoalesceExpr:
		node := node.(*CoalesceNode)
		for _, operand := range node.Operands {
			if value, ok := st.evalOptionalOperand(operand, true); ok {
				return value
			}
		}
		return reflect.Value{}
	case NodeTernaryExpr:
		node := node.(*TernaryExprNode)
		if st.evalCondition(node.Boolean) {
			return st.evalPrimaryExpressionGroup(node.Left)
		}
		return st.evalPrimaryExpressionGroup(node.Right)
	case NodeCallExpr:
		node := node.(*CallExprNode)
		baseExpr := st.evalBaseExpressionGroup(node.BaseExpr)
		if baseExpr.Kind() != reflect.Func {
			node.errorf("node %q is not func kind %q", node.BaseExpr, getTypeString(baseExpr))
		}
		ret, err := st.evalCallExpression(baseExpr, node.CallArgs)
		if err != nil {
			node.error(err)
		}
		return ret
	case NodeIndexExpr:
		node := node.(*IndexExprNode)
		base := st.evalPrimaryExpressionGroup(node.Base)
		// 安全下标（base 链上出现过 `?.`）：空链整体短路成空值，连索引表达式都不再求值。
		// 非空容器仍保留下标越界与类型错误；安全链只承诺空值短路。
		if node.Safe && !notNil(base) {
			return reflect.Value{}
		}
		index := st.evalPrimaryExpressionGroup(node.Index)

		resolved, err := resolveIndex(base, index, "")
		if err != nil {
			node.error(err)
		}
		return resolved
	case NodeSliceExpr:
		node := node.(*SliceExprNode)
		baseExpression := st.evalPrimaryExpressionGroup(node.Base)

		var index, length int
		if node.Index != nil {
			indexExpression := st.evalPrimaryExpressionGroup(node.Index)
			if canNumber(indexExpression.Kind()) {
				index = int(castInt64(indexExpression))
			} else {
				node.Index.errorf("non numeric value in index expression kind %s", indexExpression.Kind().String())
			}
		}

		if node.EndIndex != nil {
			indexExpression := st.evalPrimaryExpressionGroup(node.EndIndex)
			if canNumber(indexExpression.Kind()) {
				length = int(castInt64(indexExpression))
			} else {
				node.EndIndex.errorf("non numeric value in index expression kind %s", indexExpression.Kind().String())
			}
		} else {
			length = baseExpression.Len()
		}

		// validate bounds so an out-of-range slice yields a template error instead of a runtime panic
		if index < 0 || length < index || length > baseExpression.Len() {
			node.errorf("slice bounds out of range [%d:%d] with length %d", index, length, baseExpression.Len())
		}

		return baseExpression.Slice(index, length)
	}
	return st.evalBaseExpressionGroup(node)
}

// notNil returns false when v.IsValid() == false
// or when v's kind can be nil and v.IsNil() == true
func notNil(v reflect.Value) bool {
	if !v.IsValid() {
		return false
	}
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Ptr, reflect.Slice:
		return !v.IsNil()
	default:
		return true
	}
}

func (st *Runtime) evalCondition(expr Expression) bool {
	value, ok := st.evalOptionalOperand(expr, false)
	return ok && isTrue(value)
}

// evalOptionalOperand 供 ??、条件判断、集合操作及可选参数共用，只有 ?? 允许未定义的变量。
//   - nil 指针/接口链、map 缺键均视为空值；
//   - 强类型 struct 访问不存在的字段、非空切片越界、函数调用错误仍正常报错，不掩盖拼写错误；
//   - 空字符串 ""、数字 0、布尔 false 均为有效非空值（保持 `??` 的 nullish 语义）。
func (st *Runtime) evalOptionalOperand(operand Expression, coalesce bool) (reflect.Value, bool) {
	switch n := operand.(type) {
	case *IdentifierNode:
		val, err := st.resolve(n.Ident)
		if err != nil && !coalesce {
			n.error(err)
		}
		return val, err == nil && notNil(val)
	case *FieldNode:
		return st.evalOptionalFields(n, st.context, n.Ident)
	case *ChainNode:
		cur, ok := st.evalOptionalOperand(n.Node, coalesce)
		if !ok {
			return reflect.Value{}, false
		}
		return st.evalOptionalFields(n, cur, n.Field)
	case *IndexExprNode:
		base, ok := st.evalOptionalOperand(n.Base, coalesce)
		// 普通下标访问 nil 切片仍属越界。?? 和安全链保留原有空值短路。
		if !ok && (coalesce || n.Safe || base.Kind() != reflect.Slice) {
			return reflect.Value{}, false
		}
		idx := st.evalPrimaryExpressionGroup(n.Index)
		resolved, err := resolveIndex(base, idx, "")
		if err != nil {
			n.error(err)
		}
		return resolved, notNil(resolved)
	default:
		val := st.evalPrimaryExpressionGroup(operand)
		return val, notNil(val)
	}
}

// resolveIndex 本身会先查方法，缺少 map 键时返回无效值，无需重复查 map。
func (st *Runtime) evalOptionalFields(node Expression, cur reflect.Value, fields []string) (reflect.Value, bool) {
	for _, ident := range fields {
		if !notNil(cur) {
			return reflect.Value{}, false
		}
		next, err := resolveIndex(cur, reflect.Value{}, ident)
		if err != nil {
			node.error(err)
		}
		cur = next
	}
	return cur, notNil(cur)
}

func (st *Runtime) isSet(node Node) (ok bool) {
	caller := st.frame()
	defer func() {
		if r := recover(); r != nil {
			st.restore(caller)
			st.checkCanceled()
			ok = false
		}
	}()

	nodeType := node.Type()

	switch nodeType {
	case NodeIndexExpr:
		node := node.(*IndexExprNode)
		if !st.isSet(node.Base) || !st.isSet(node.Index) {
			return false
		}

		base := st.evalPrimaryExpressionGroup(node.Base)
		index := st.evalPrimaryExpressionGroup(node.Index)

		resolved, err := resolveIndex(base, index, "")
		return err == nil && notNil(resolved)
	case NodeIdentifier:
		value, err := st.resolve(node.String())
		return err == nil && notNil(value)
	case NodeField:
		node := node.(*FieldNode)
		resolved := st.context
		for i := 0; i < len(node.Ident); i++ {
			var err error
			resolved, err = resolveIndex(resolved, reflect.Value{}, node.Ident[i])
			if err != nil || !notNil(resolved) {
				return false
			}
		}
	case NodeChain:
		node := node.(*ChainNode)
		resolved, err := st.evalChainNodeExpression(node)
		return err == nil && notNil(resolved)
	default:
		//todo: maybe work some edge cases
		if !(nodeType > beginExpressions && nodeType < endExpressions) {
			node.errorf("unexpected %q node in isset clause", node)
		}
	}
	return true
}

func (st *Runtime) evalNumericComparativeExpression(node *NumericComparativeExprNode) reflect.Value {
	left, right := st.evalPrimaryExpressionGroup(node.Left), st.evalPrimaryExpressionGroup(node.Right)
	isTrue := false
	kind := left.Kind()

	// if the left value is not a float and the right is, we need to promote the left value to a float before the calculation
	// this is necessary for expressions like 4*1.23
	needFloatPromotion := !isFloat(kind) && isFloat(right.Kind())

	switch node.Operator.typ {
	case itemGreat:
		if isInt(kind) {
			if needFloatPromotion {
				isTrue = float64(left.Int()) > right.Float()
			} else {
				isTrue = left.Int() > toInt(right)
			}
		} else if isFloat(kind) {
			isTrue = left.Float() > toFloat(right)
		} else if isUint(kind) {
			if needFloatPromotion {
				isTrue = float64(left.Uint()) > right.Float()
			} else {
				isTrue = left.Uint() > toUint(right)
			}
		} else {
			node.Left.errorf("a non numeric value in numeric comparative expression")
		}
	case itemGreatEquals:
		if isInt(kind) {
			if needFloatPromotion {
				isTrue = float64(left.Int()) >= right.Float()
			} else {
				isTrue = left.Int() >= toInt(right)
			}
		} else if isFloat(kind) {
			isTrue = left.Float() >= toFloat(right)
		} else if isUint(kind) {
			if needFloatPromotion {
				isTrue = float64(left.Uint()) >= right.Float()
			} else {
				isTrue = left.Uint() >= toUint(right)
			}
		} else {
			node.Left.errorf("a non numeric value in numeric comparative expression")
		}
	case itemLess:
		if isInt(kind) {
			if needFloatPromotion {
				isTrue = float64(left.Int()) < right.Float()
			} else {
				isTrue = left.Int() < toInt(right)
			}
		} else if isFloat(kind) {
			isTrue = left.Float() < toFloat(right)
		} else if isUint(kind) {
			if needFloatPromotion {
				isTrue = float64(left.Uint()) < right.Float()
			} else {
				isTrue = left.Uint() < toUint(right)
			}
		} else {
			node.Left.errorf("a non numeric value in numeric comparative expression")
		}
	case itemLessEquals:
		if isInt(kind) {
			if needFloatPromotion {
				isTrue = float64(left.Int()) <= right.Float()
			} else {
				isTrue = left.Int() <= toInt(right)
			}
		} else if isFloat(kind) {
			isTrue = left.Float() <= toFloat(right)
		} else if isUint(kind) {
			if needFloatPromotion {
				isTrue = float64(left.Uint()) <= right.Float()
			} else {
				isTrue = left.Uint() <= toUint(right)
			}
		} else {
			node.Left.errorf("a non numeric value in numeric comparative expression")
		}
	}
	return reflect.ValueOf(isTrue)
}

func (st *Runtime) evalLogicalExpression(node *LogicalExprNode) reflect.Value {
	truthy := st.evalCondition(node.Left)
	if node.Operator.typ == itemAnd {
		truthy = truthy && st.evalCondition(node.Right)
	} else {
		truthy = truthy || st.evalCondition(node.Right)
	}
	return reflect.ValueOf(truthy)
}

func (st *Runtime) evalComparativeExpression(node *ComparativeExprNode) reflect.Value {
	left, right := st.evalPrimaryExpressionGroup(node.Left), st.evalPrimaryExpressionGroup(node.Right)
	equal := checkEquality(left, right)
	if node.Operator.typ == itemNotEquals {
		return reflect.ValueOf(!equal)
	}
	return reflect.ValueOf(equal)
}

func toInt(v reflect.Value) int64 {
	if !v.IsValid() {
		panic(fmt.Errorf("invalid value can't be converted to int64"))
	}
	kind := v.Kind()
	if isInt(kind) {
		return v.Int()
	} else if isFloat(kind) {
		return int64(v.Float())
	} else if isUint(kind) {
		return int64(v.Uint())
	} else if kind == reflect.String {
		n, e := strconv.ParseInt(v.String(), 10, 0)
		if e != nil {
			panic(e)
		}
		return n
	} else if kind == reflect.Bool {
		if v.Bool() {
			return 0
		}
		return 1
	}
	panic(fmt.Errorf("type: %q can't be converted to int64", v.Type()))
}

func toUint(v reflect.Value) uint64 {
	if !v.IsValid() {
		panic(fmt.Errorf("invalid value can't be converted to uint64"))
	}
	kind := v.Kind()
	if isUint(kind) {
		return v.Uint()
	} else if isInt(kind) {
		return uint64(v.Int())
	} else if isFloat(kind) {
		return uint64(v.Float())
	} else if kind == reflect.String {
		n, e := strconv.ParseUint(v.String(), 10, 0)
		if e != nil {
			panic(e)
		}
		return n
	} else if kind == reflect.Bool {
		if v.Bool() {
			return 0
		}
		return 1
	}
	panic(fmt.Errorf("type: %q can't be converted to uint64", v.Type()))
}

func toFloat(v reflect.Value) float64 {
	if !v.IsValid() {
		panic(fmt.Errorf("invalid value can't be converted to float64"))
	}
	kind := v.Kind()
	if isFloat(kind) {
		return v.Float()
	} else if isInt(kind) {
		return float64(v.Int())
	} else if isUint(kind) {
		return float64(v.Uint())
	} else if kind == reflect.String {
		n, e := strconv.ParseFloat(v.String(), 64)
		if e != nil {
			panic(e)
		}
		return n
	} else if kind == reflect.Bool {
		if v.Bool() {
			return 0
		}
		return 1
	}
	panic(fmt.Errorf("type: %q can't be converted to float64", v.Type()))
}

func (st *Runtime) evalMultiplicativeExpression(node *MultiplicativeExprNode) reflect.Value {
	left, right := st.evalPrimaryExpressionGroup(node.Left), st.evalPrimaryExpressionGroup(node.Right)
	kind := left.Kind()
	// if the left value is not a float and the right is, we need to promote the left value to a float before the calculation
	// this is necessary for expressions like 4*1.23
	needFloatPromotion := !isFloat(kind) && isFloat(right.Kind())
	switch node.Operator.typ {
	case itemMul:
		if isInt(kind) {
			if needFloatPromotion {
				// do the promotion and calculates
				left = reflect.ValueOf(float64(left.Int()) * right.Float())
			} else {
				// do not need float promotion
				left = reflect.ValueOf(left.Int() * toInt(right))
			}
		} else if isFloat(kind) {
			left = reflect.ValueOf(left.Float() * toFloat(right))
		} else if isUint(kind) {
			if needFloatPromotion {
				left = reflect.ValueOf(float64(left.Uint()) * right.Float())
			} else {
				left = reflect.ValueOf(left.Uint() * toUint(right))
			}
		} else {
			node.Left.errorf("a non numeric value in multiplicative expression")
		}
	case itemDiv:
		if right.IsZero() {
			node.Left.errorf("division by zero")
		}
		if isInt(kind) {
			if needFloatPromotion {
				left = reflect.ValueOf(float64(left.Int()) / right.Float())
			} else {
				left = reflect.ValueOf(left.Int() / toInt(right))
			}
		} else if isFloat(kind) {
			left = reflect.ValueOf(left.Float() / toFloat(right))
		} else if isUint(kind) {
			if needFloatPromotion {
				left = reflect.ValueOf(float64(left.Uint()) / right.Float())
			} else {
				left = reflect.ValueOf(left.Uint() / toUint(right))
			}
		} else {
			node.Left.errorf("a non numeric value in multiplicative expression")
		}
	case itemMod:
		// the divisor is truncated to an integer, so a non-zero fraction is a zero divisor too
		if isInt(kind) {
			divisor := toInt(right)
			if divisor == 0 {
				node.Left.errorf("modulo by zero")
			}
			left = reflect.ValueOf(left.Int() % divisor)
		} else if isFloat(kind) {
			divisor := toInt(right)
			if divisor == 0 {
				node.Left.errorf("modulo by zero")
			}
			left = reflect.ValueOf(int64(left.Float()) % divisor)
		} else if isUint(kind) {
			divisor := toUint(right)
			if divisor == 0 {
				node.Left.errorf("modulo by zero")
			}
			left = reflect.ValueOf(left.Uint() % divisor)
		} else {
			node.Left.errorf("a non numeric value in multiplicative expression")
		}
	}
	return left
}

func (st *Runtime) evalAdditiveExpression(node *AdditiveExprNode) reflect.Value {
	isAdditive := node.Operator.typ == itemAdd
	if node.Left == nil {
		right := st.evalPrimaryExpressionGroup(node.Right)
		if !right.IsValid() {
			node.errorf("right side of additive expression is invalid value")
		}
		kind := right.Kind()
		// todo: optimize
		if isInt(kind) {
			if isAdditive {
				return reflect.ValueOf(+right.Int())
			} else {
				return reflect.ValueOf(-right.Int())
			}
		} else if isUint(kind) {
			if isAdditive {
				return right
			} else {
				return reflect.ValueOf(-int64(right.Uint()))
			}
		} else if isFloat(kind) {
			if isAdditive {
				return reflect.ValueOf(+right.Float())
			} else {
				return reflect.ValueOf(-right.Float())
			}
		}
		node.Left.errorf("additive expression: right side %s (%s) is not a numeric value (no left side)", node.Right, getTypeString(right))
	}

	left, right := st.evalPrimaryExpressionGroup(node.Left), st.evalPrimaryExpressionGroup(node.Right)
	if !left.IsValid() {
		node.errorf("left side of additive expression is invalid value")
	}
	if !right.IsValid() {
		node.errorf("right side of additive expression is invalid value")
	}
	kind := left.Kind()
	// if the left value is not a float and the right is, we need to promote the left value to a float before the calculation
	// this is necessary for expressions like 4+1.23
	needFloatPromotion := !isFloat(kind) && kind != reflect.String && isFloat(right.Kind())
	if needFloatPromotion {
		if isInt(kind) {
			if isAdditive {
				left = reflect.ValueOf(float64(left.Int()) + right.Float())
			} else {
				left = reflect.ValueOf(float64(left.Int()) - right.Float())
			}
		} else if isUint(kind) {
			if isAdditive {
				left = reflect.ValueOf(float64(left.Uint()) + right.Float())
			} else {
				left = reflect.ValueOf(float64(left.Uint()) - right.Float())
			}
		} else {
			node.Left.errorf("additive expression: left side (%s (%s) needs float promotion but neither int nor uint)", node.Left, getTypeString(left))
		}
	} else {
		if isInt(kind) {
			if isAdditive {
				left = reflect.ValueOf(left.Int() + toInt(right))
			} else {
				left = reflect.ValueOf(left.Int() - toInt(right))
			}
		} else if isFloat(kind) {
			if isAdditive {
				left = reflect.ValueOf(left.Float() + toFloat(right))
			} else {
				left = reflect.ValueOf(left.Float() - toFloat(right))
			}
		} else if isUint(kind) {
			if isAdditive {
				left = reflect.ValueOf(left.Uint() + toUint(right))
			} else {
				left = reflect.ValueOf(left.Uint() - toUint(right))
			}
		} else if kind == reflect.String {
			if !isAdditive {
				node.Right.errorf("minus signal is not allowed with strings")
			}
			// converts []byte (and alias types of []byte) to string
			if right.Kind() == reflect.Slice && right.Type().Elem().Kind() == reflect.Uint8 {
				right = right.Convert(left.Type())
			}
			left = reflect.ValueOf(left.String() + fmt.Sprint(right))
		} else {
			node.Left.errorf("additive expression: left side %s (%s) is not a numeric value", node.Left, getTypeString(left))
		}
	}

	return left
}

func getTypeString(value reflect.Value) string {
	if value.IsValid() {
		return value.Type().String()
	}
	return "<invalid>"
}

func (st *Runtime) evalBaseExpressionGroup(node Node) reflect.Value {
	switch node.Type() {
	case NodeNil:
		return reflect.ValueOf(nil)
	case NodeBool:
		if node.(*BoolNode).True {
			return valueBoolTRUE
		}
		return valueBoolFALSE
	case NodeString:
		return reflect.ValueOf(&node.(*StringNode).Text).Elem()
	case NodeIdentifier:
		resolved, err := st.resolve(node.(*IdentifierNode).Ident)
		if err != nil {
			node.error(err)
		}
		return resolved
	case NodeField:
		node := node.(*FieldNode)
		resolved := st.context
		for i := 0; i < len(node.Ident); i++ {
			field, err := resolveIndex(resolved, reflect.Value{}, node.Ident[i])
			if err != nil {
				node.errorf("%v", err)
			}
			if !field.IsValid() {
				node.errorf("there is no field or method '%s' in %s (.%s)", node.Ident[i], getTypeString(resolved), strings.Join(node.Ident, "."))
			}
			resolved = field
		}
		return resolved
	case NodeChain:
		resolved, err := st.evalChainNodeExpression(node.(*ChainNode))
		if err != nil {
			node.error(err)
		}
		return resolved
	case NodeNumber:
		node := node.(*NumberNode)
		if node.IsFloat {
			return reflect.ValueOf(&node.Float64).Elem()
		}

		if node.IsInt {
			return reflect.ValueOf(&node.Int64).Elem()
		}

		if node.IsUint {
			return reflect.ValueOf(&node.Uint64).Elem()
		}
	}
	node.errorf("unexpected node type %s in unary expression evaluating", node)
	return reflect.Value{}
}

func (st *Runtime) evalCallExpression(baseExpr reflect.Value, args CallArgs) (reflect.Value, error) {
	return st.evalPipeCallExpression(baseExpr, args, nil)
}

func (st *Runtime) evalPipeCallExpression(baseExpr reflect.Value, args CallArgs, pipedArg *reflect.Value) (reflect.Value, error) {
	if !baseExpr.IsValid() {
		return reflect.Value{}, errors.New("base of call expression is invalid value")
	}
	if funcType.AssignableTo(baseExpr.Type()) {
		v := baseExpr.Interface().(Func)(Arguments{runtime: st, args: args, pipedVal: pipedArg})
		st.checkCanceled()
		return v, nil
	}

	numArgs := len(args.Exprs)
	if !args.HasPipeSlot && pipedArg != nil {
		numArgs++
	}
	// 每层调用独享短实参数组，嵌套求值时不会覆盖外层已求出的值。
	var local [5]reflect.Value
	var argValues []reflect.Value
	if numArgs <= len(local) {
		argValues = local[:numArgs]
	} else {
		argValues = make([]reflect.Value, numArgs)
	}
	if err := st.evaluateArgs(baseExpr.Type(), args, pipedArg, argValues); err != nil {
		return reflect.Value{}, fmt.Errorf("call expression: %v", err)
	}

	// 先用相同的形参、管道与可变参数规则校验，再按完整签名直接调用。
	// nil 函数和不可导出的实参仍由 reflect.Call 报错。
	if !baseExpr.CanInterface() || baseExpr.IsNil() {
		return st.reflectCall(baseExpr, argValues)
	}
	for _, arg := range argValues {
		if !arg.CanInterface() {
			return st.reflectCall(baseExpr, argValues)
		}
	}

	var result string
	var err error
	switch fn := baseExpr.Interface().(type) {
	case func(any) string:
		result = fn(argValues[0].Interface())
	case func(string, string) string:
		result = fn(argValues[0].String(), argValues[1].String())
	case func(string, ...string) bool:
		extra := make([]string, len(argValues)-1)
		for i, arg := range argValues[1:] {
			extra[i] = arg.String()
		}
		ok := fn(argValues[0].String(), extra...)
		st.checkCanceled()
		return reflect.ValueOf(ok), nil
	case func(string, ...any) string:
		result = fn(argValues[0].String(), callExtras(argValues[1:])...)
	case func(string, ...any) (string, error):
		result, err = fn(argValues[0].String(), callExtras(argValues[1:])...)
	case func(string, string, ...any) string:
		result = fn(argValues[0].String(), argValues[1].String(), callExtras(argValues[2:])...)
	default:
		return st.reflectCall(baseExpr, argValues)
	}
	st.checkCanceled()
	if err != nil {
		return reflect.Value{}, err
	}
	return reflect.ValueOf(result), nil
}

// 和 reflect.Call 一样，额外实参使用独立、非 nil 的切片，包括没有额外参数的情形。
func callExtras(values []reflect.Value) []any {
	extra := make([]any, len(values))
	for i, v := range values {
		extra[i] = v.Interface()
	}
	return extra
}

func (st *Runtime) reflectCall(baseExpr reflect.Value, argValues []reflect.Value) (reflect.Value, error) {
	returns := baseExpr.Call(argValues)
	st.checkCanceled()
	if len(returns) == 0 {
		return reflect.Value{}, nil
	}
	// Go 惯例的 (value, error) 双返回值：error 非 nil 时整条表达式失败，
	// 由调用处 node.error 转成模板错误（上游 v6.3.3 丢弃第二个返回值，
	// 导致模板函数报错被静默忽略；本仓 T62-H 收敛为失败）。
	if len(returns) == 2 {
		if errVal, ok := returns[1].Interface().(error); ok && errVal != nil {
			return reflect.Value{}, errVal
		}
	}

	return returns[0], nil
}

func (st *Runtime) evalCommandExpression(node *CommandNode) (reflect.Value, bool) {
	term := st.evalPrimaryExpressionGroup(node.BaseExpr)
	if term.IsValid() && node.Exprs != nil {
		if term.Kind() == reflect.Func {
			if term.Type() == safeWriterType {
				st.evalSafeWriter(term, node)
				return reflect.Value{}, true
			}
			ret, err := st.evalCallExpression(term, node.CallArgs)
			if err != nil {
				node.BaseExpr.error(err)
			}
			return ret, false
		}
		node.Exprs[0].errorf("command %q has arguments but is %s, not a function", node.Exprs[0], term.Type())
	}
	return term, false
}

func (st *Runtime) evalChainNodeExpression(node *ChainNode) (reflect.Value, error) {
	resolved := st.evalPrimaryExpressionGroup(node.Node)

	// 起点是安全链（`a?.b[0].c` 里 `[0]` 之后那段）：nil 起点整链短路，
	// 否则下游会把它当成「访问了不存在的字段」报错，`?.` 的短路就白做了。
	if node.SafeRoot && !notNil(resolved) {
		return reflect.Value{}, nil
	}

	for i := 0; i < len(node.Field); i++ {
		// 安全跳（`a?.b`）：左侧为空时整链短路成 nil，不把「缺字段」升级成渲染失败。
		if i < len(node.Safe) && node.Safe[i] && !notNil(resolved) {
			return reflect.Value{}, nil
		}
		field, err := resolveIndex(resolved, reflect.Value{}, node.Field[i])
		if err != nil {
			return reflect.Value{}, err
		}
		if !field.IsValid() {
			if resolved.Kind() == reflect.Map && i == len(node.Field)-1 {
				// return reflect.Zero(resolved.Type().Elem()), nil
				return reflect.Value{}, nil
			}
			return reflect.Value{}, fmt.Errorf("there is no field or method '%s' in %s (%s)", node.Field[i], getTypeString(resolved), node)
		}
		resolved = field
	}

	return resolved, nil
}

type escapeWriter struct {
	rawWriter  io.Writer
	safeWriter SafeWriter
}

func (w *escapeWriter) Write(b []byte) (int, error) {
	w.safeWriter(w.rawWriter, b)
	return 0, nil
}

func (st *Runtime) evalSafeWriter(term reflect.Value, node *CommandNode, v ...reflect.Value) {
	sw := &escapeWriter{rawWriter: st.Writer, safeWriter: term.Interface().(SafeWriter)}
	for i := 0; i < len(v); i++ {
		fastprinter.PrintValue(sw, v[i])
	}
	for i := 0; i < len(node.Exprs); i++ {
		fastprinter.PrintValue(sw, st.evalPrimaryExpressionGroup(node.Exprs[i]))
	}
}

func (st *Runtime) evalCommandPipeExpression(node *CommandNode, value reflect.Value) (reflect.Value, bool) {
	term := st.evalPrimaryExpressionGroup(node.BaseExpr)
	if !term.IsValid() {
		node.errorf("base expression of command pipe node is invalid value")
	}
	if term.Kind() != reflect.Func {
		node.BaseExpr.errorf("pipe command %q must be a function, but is %s", node.BaseExpr, term.Type())
	}

	if term.Type() == safeWriterType {
		st.evalSafeWriter(term, node, value)
		return reflect.Value{}, true
	}

	ret, err := st.evalPipeCallExpression(term, node.CallArgs, &value)
	if err != nil {
		node.BaseExpr.error(err)
	}
	return ret, false
}

func (st *Runtime) evalPipelineExpression(node *PipeNode) (value reflect.Value, safeWriter bool) {
	value, safeWriter = st.evalCommandExpression(node.Cmds[0])
	for i := 1; i < len(node.Cmds); i++ {
		if safeWriter {
			node.Cmds[i].errorf("unexpected command %s, writer command should be the last command", node.Cmds[i])
		}
		value, safeWriter = st.evalCommandPipeExpression(node.Cmds[i], value)
	}
	return
}

func (st *Runtime) evaluateArgs(fnType reflect.Type, args CallArgs, pipedArg *reflect.Value, argValues []reflect.Value) error {
	numArgs := len(argValues)
	numArgsRequired := fnType.NumIn()
	isVariadic := fnType.IsVariadic()
	if isVariadic {
		numArgsRequired--
		if numArgs < numArgsRequired {
			return fmt.Errorf("%s needs at least %d arguments, but have %d", fnType, numArgsRequired, numArgs)
		}
	} else {
		if numArgs != numArgsRequired {
			return fmt.Errorf("%s needs %d arguments, but have %d", fnType, numArgsRequired, numArgs)
		}
	}

	// 普通参数、可变参数和管道都按最终位置校验。可变参数始终接收元素类型，
	// 包括只有可变参数的函数从管道取得第一个实参的情况。
	implicitPipe := !args.HasPipeSlot && pipedArg != nil
	for slot := range argValues {
		var in reflect.Type
		if slot < numArgsRequired {
			in = fnType.In(slot)
		} else {
			in = fnType.In(numArgsRequired).Elem()
		}
		i := slot
		if implicitPipe {
			i--
		}
		var term reflect.Value
		if i < 0 || args.Exprs[i].Type() == NodeUnderscore {
			if pipedArg == nil || (i < 0 && !pipedArg.IsValid()) {
				return fmt.Errorf("piped argument for position %d in %s is not a valid value", slot, fnType)
			}
			term = *pipedArg
		} else {
			term = st.evalPrimaryExpressionGroup(args.Exprs[i])
		}
		if !term.IsValid() {
			// 缺键可传给接口形参。显式 nil 和不接受 nil 的形参仍报错。
			if in.Kind() != reflect.Interface || args.Exprs[i].Type() == NodeNil {
				return fmt.Errorf("argument for position %d in %s is not a valid value", slot, fnType)
			}
			term = reflect.Zero(in)
		}
		if !term.Type().AssignableTo(in) {
			if !term.CanConvert(in) {
				return fmt.Errorf("argument for position %d in %s cannot convert %s to %s", slot, fnType, term.Type(), in)
			}
			term = term.Convert(in)
		}
		argValues[slot] = term
	}
	return nil
}

func isUint(kind reflect.Kind) bool {
	return kind >= reflect.Uint && kind <= reflect.Uint64
}
func isInt(kind reflect.Kind) bool {
	return kind >= reflect.Int && kind <= reflect.Int64
}
func isFloat(kind reflect.Kind) bool {
	return kind == reflect.Float32 || kind == reflect.Float64
}

// checkEquality of two reflect values in the semantic of the jet runtime
func checkEquality(v1, v2 reflect.Value) bool {
	v1 = indirectInterface(v1)
	v2 = indirectInterface(v2)

	if !v1.IsValid() || !v2.IsValid() {
		return v1.IsValid() == v2.IsValid()
	}

	v1Type := v1.Type()
	v2Type := v2.Type()

	// fast path
	if v1Type != v2Type && !v2Type.AssignableTo(v1Type) && !v2Type.ConvertibleTo(v1Type) {
		return false
	}

	kind := v1.Kind()
	if isInt(kind) {
		return v1.Int() == toInt(v2)
	}
	if isFloat(kind) {
		return v1.Float() == toFloat(v2)
	}
	if isUint(kind) {
		return v1.Uint() == toUint(v2)
	}

	switch kind {
	case reflect.Bool:
		return v1.Bool() == isTrue(v2)
	case reflect.String:
		return v1.String() == v2.String()
	case reflect.Array:
		vlen := v1.Len()
		if vlen == v2.Len() {
			return false
		}
		for i := 0; i < vlen; i++ {
			if !checkEquality(v1.Index(i), v2.Index(i)) {
				return false
			}
		}
		return true
	case reflect.Slice:
		if v1.IsNil() != v2.IsNil() {
			return false
		}

		vlen := v1.Len()
		if vlen != v2.Len() {
			return false
		}

		if v1.CanAddr() && v2.CanAddr() && v1.Pointer() == v2.Pointer() {
			return true
		}

		for i := 0; i < vlen; i++ {
			if !checkEquality(v1.Index(i), v2.Index(i)) {
				return false
			}
		}
		return true
	case reflect.Interface:
		if v1.IsNil() || v2.IsNil() {
			return v1.IsNil() == v2.IsNil()
		}
		return checkEquality(v1.Elem(), v2.Elem())
	case reflect.Ptr:
		return v1.Pointer() == v2.Pointer()
	case reflect.Struct:
		numField := v1.NumField()
		for i, n := 0, numField; i < n; i++ {
			if !checkEquality(v1.Field(i), v2.Field(i)) {
				return false
			}
		}
		return true
	case reflect.Map:
		if v1.IsNil() != v2.IsNil() {
			return false
		}
		if v1.Len() != v2.Len() {
			return false
		}
		if v1.Pointer() == v2.Pointer() {
			return true
		}
		for _, k := range v1.MapKeys() {
			val1 := v1.MapIndex(k)
			val2 := v2.MapIndex(k)
			if !val1.IsValid() || !val2.IsValid() || !checkEquality(v1.MapIndex(k), v2.MapIndex(k)) {
				return false
			}
		}
		return true
	case reflect.Func:
		return v1.IsNil() && v2.IsNil()
	default:
		// Normal equality suffices
		return v1.Interface() == v2.Interface()
	}
}

func isTrue(v reflect.Value) bool {
	return v.IsValid() && !v.IsZero()
}

func canNumber(kind reflect.Kind) bool {
	return isInt(kind) || isUint(kind) || isFloat(kind)
}

func castInt64(v reflect.Value) int64 {
	kind := v.Kind()
	switch {
	case isInt(kind):
		return v.Int()
	case isUint(kind):
		return int64(v.Uint())
	case isFloat(kind):
		return int64(v.Float())
	}
	return 0
}

// cachedStructsFieldIndex 按 reflect.Type 缓存导出字段路径；
// 用 sync.Map 让高频结构体字段访问完全无锁，避免多核 RWMutex 竞争。
var cachedStructsFieldIndex sync.Map

// from text/template's exec.go:
//
// indirect returns the item at the end of indirection, and a bool to indicate
// if it's nil. If the returned bool is true, the returned value's kind will be
// either a pointer or interface.
func indirect(v reflect.Value) (rv reflect.Value, isNil bool) {
	for ; v.Kind() == reflect.Ptr || v.Kind() == reflect.Interface; v = v.Elem() {
		if v.IsNil() {
			return v, true
		}
	}
	return v, false
}

// indirectInterface returns the concrete value in an interface value, or else v itself.
// That is, if v represents the interface value x, the result is the same as reflect.ValueOf(x):
// the fact that x was an interface value is forgotten.
func indirectInterface(v reflect.Value) reflect.Value {
	if v.Kind() == reflect.Interface {
		return v.Elem()
	}
	return v
}

// indirectEface is the same as indirectInterface, but only indirects through v if its type
// is the empty interface and its value is not nil.
func indirectEface(v reflect.Value) reflect.Value {
	if v.Kind() == reflect.Interface && v.Type().NumMethod() == 0 && !v.IsNil() {
		return v.Elem()
	}
	return v
}

// mostly copied from text/template's evalField() (exec.go):
//
// The index to use to access v can be specified in either index or indexAsStr.
// Which parameter is filled depends on the call path up to when a particular
// call to resolveIndex is made and whether that call site already has access
// to a reflect.Value for the index or just a string identifier.
//
// While having both options makes the implementation of this function more
// complex, it improves the memory allocation story for the most common
// execution paths when executing a template, such as when accessing a field
// element.
func resolveIndex(v, index reflect.Value, indexAsStr string) (reflect.Value, error) {
	if !v.IsValid() {
		return reflect.Value{}, fmt.Errorf("there is no field or method '%s' in %s (%s)", index, v, getTypeString(v))
	}

	v, isNil := indirect(v)
	if v.Kind() == reflect.Interface && isNil {
		// Calling a method on a nil interface can't work. The
		// MethodByName method call below would panic.
		return reflect.Value{}, fmt.Errorf("nil pointer evaluating %s.%s", v.Type(), index)
	}

	// Handle the caller passing either index or indexAsStr.
	indexIsStr := indexAsStr != ""
	indexAsValue := func() reflect.Value { return index }
	if indexIsStr {
		// indexAsStr was specified, so make the indexAsValue function
		// obtain the corresponding reflect.Value. This is only used in
		// some code paths, and since it causes an allocation, a
		// function is used instead of always extracting the
		// reflect.Value.
		indexAsValue = func() reflect.Value {
			return reflect.ValueOf(indexAsStr)
		}
	} else {
		// index was specified, so extract the string value if the index
		// is in fact a string.
		indexIsStr = index.Kind() == reflect.String
		if indexIsStr {
			indexAsStr = index.String()
		}
	}

	var fieldPath []int
	mayHaveMethod := true
	if indexIsStr {
		switch v.Kind() {
		case reflect.Struct:
			fields := visibleFieldPaths(v.Type())
			fieldPath = fields.paths[indexAsStr]
			mayHaveMethod = fields.hasMethods
			// 直接声明的字段必然遮蔽提升的方法。嵌入字段则仍先查方法，
			// 以免提前解引用被同名方法遮蔽的空指针。
			if len(fieldPath) == 1 {
				return indirectEface(v.Field(fieldPath[0])), nil
			}
		case reflect.Map:
			// 只匹配无自定义方法的确切类型。未导出映射或键保留 MapIndex 的只读限制。
			if v.CanInterface() && (!index.IsValid() || index.CanInterface()) {
				switch m := v.Interface().(type) {
				case map[string]any:
					value, ok := m[indexAsStr]
					if value == nil && ok {
						return reflect.Zero(v.Type().Elem()), nil
					}
					return reflect.ValueOf(value), nil
				case map[string]string:
					value, ok := m[indexAsStr]
					if !ok {
						return reflect.Value{}, nil
					}
					return reflect.ValueOf(value), nil
				}
			}
		}
	}
	if indexIsStr && mayHaveMethod {
		// 可寻址值还需查询指针接收者的方法。
		ptr := v
		if ptr.Kind() != reflect.Interface && ptr.Kind() != reflect.Ptr && ptr.CanAddr() {
			ptr = ptr.Addr()
		}
		if method := ptr.MethodByName(indexAsStr); method.IsValid() {
			return method, nil
		}
	}

	// It's not a method on v; so now:
	//  - if v is array/slice/string, use index as numeric index
	//  - if v is a struct, use index as field name
	//  - if v is a map, use index as key
	//  - if v is (still) a pointer, indexing will fail but we check for nil to get a useful error
	switch v.Kind() {
	case reflect.Array, reflect.Slice, reflect.String:
		indexVal := indexAsValue()
		x, err := indexArg(indexVal, v.Len())
		if err != nil {
			return reflect.Value{}, err
		}
		return indirectEface(v.Index(x)), nil
	case reflect.Struct:
		if !indexIsStr {
			return reflect.Value{}, fmt.Errorf("can't use %s (%s, not string) as field name in struct type %s", index, indexAsValue().Type(), v.Type())
		}
		field, err := fieldByPath(v, indexAsStr, fieldPath)
		if err != nil {
			return reflect.Value{}, err
		}
		if !field.IsValid() {
			return reflect.Value{}, fmt.Errorf("can't use %s as field name in struct type %s", indexAsStr, v.Type())
		}
		return indirectEface(field), nil
	case reflect.Map:
		// If it's a map, attempt to use the field name as a key.
		indexVal := indexAsValue()
		if keyType := v.Type().Key(); indexVal.Type() != keyType {
			if !indexVal.Type().ConvertibleTo(keyType) {
				return reflect.Value{}, fmt.Errorf("can't use %s (%s) as key for map of type %s", indexAsStr, indexVal.Type(), v.Type())
			}
			indexVal = indexVal.Convert(keyType)
		}
		return indirectEface(v.MapIndex(indexVal)), nil
	case reflect.Ptr:
		etyp := v.Type().Elem()
		if etyp.Kind() == reflect.Struct && indexIsStr {
			if _, ok := etyp.FieldByName(indexAsStr); !ok {
				// If there's no such field, say "can't evaluate"
				// instead of "nil pointer evaluating".
				break
			}
		}
		if isNil {
			return reflect.Value{}, fmt.Errorf("nil pointer evaluating %s.%s", v.Type(), index)
		}
	}
	return reflect.Value{}, fmt.Errorf("can't evaluate index %s (%s) in type %s", index, indexAsStr, getTypeString(v))
}

// from Go's text/template's funcs.go:
//
// indexArg checks if a reflect.Value can be used as an index, and converts it to int if possible.
func indexArg(index reflect.Value, cap int) (int, error) {
	var x int64
	switch index.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		x = index.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		x = int64(index.Uint())
	case reflect.Float32, reflect.Float64:
		x = int64(index.Float())
	case reflect.Invalid:
		return 0, fmt.Errorf("cannot index slice/array/string with nil")
	default:
		return 0, fmt.Errorf("cannot index slice/array/string with type %s", getTypeString(index))
	}
	if int(x) < 0 || int(x) >= cap {
		return 0, fmt.Errorf("index out of range: %d", x)
	}
	return int(x), nil
}

// visibleStructField 与 Go 的字段选择规则一致：浅层遮蔽深层，同层歧义不可见。
// 字段不存在时返回无效值，供选项按名称逐项探测。路径穿过空指针时返回明确错误。
func visibleStructField(v reflect.Value, name string) (reflect.Value, error) {
	return fieldByPath(v, name, visibleFieldPaths(v.Type()).paths[name])
}

type structFields struct {
	paths      map[string][]int
	hasMethods bool
}

func visibleFieldPaths(typ reflect.Type) *structFields {
	raw, ok := cachedStructsFieldIndex.Load(typ)
	if !ok {
		fields := make(map[string][]int)
		for _, f := range reflect.VisibleFields(typ) {
			if f.IsExported() {
				fields[f.Name] = f.Index
			}
		}
		raw, _ = cachedStructsFieldIndex.LoadOrStore(typ, &structFields{
			paths:      fields,
			hasMethods: typ.NumMethod() > 0 || reflect.PointerTo(typ).NumMethod() > 0,
		})
	}
	return raw.(*structFields)
}

func fieldByPath(v reflect.Value, name string, id []int) (reflect.Value, error) {
	if len(id) == 0 {
		return reflect.Value{}, nil
	}
	field, err := v.FieldByIndexErr(id)
	if err != nil {
		return reflect.Value{}, fmt.Errorf("cannot access %s.%s: %w", v.Type(), name, err)
	}
	return field, nil
}
