package engine

import (
	"errors"
	"reflect"
)

// Ranger describes an interface for types that iterate over something.
// Implementing this interface means the ranger will be used when it's
// encountered on the right hand side of a range's "let" expression.
type Ranger interface {
	// Range calls should return a key, a value and a done bool to indicate
	// whether there are more values to be generated.
	//
	// When the done flag is true, then the loop ends.
	Range() (reflect.Value, reflect.Value, bool)

	// ProvidesIndex should return true if keys are produced during Range()
	// calls. This call should be idempotent across Range() calls (i.e.
	// its return value must not change during an iteration).
	ProvidesIndex() bool
}

type intsRanger struct {
	i, val, to int64
}

var _ Ranger = &intsRanger{}

func (r *intsRanger) Range() (index, value reflect.Value, end bool) {
	r.i++
	r.val++
	end = r.val == r.to

	// The indirection in the ValueOf calls avoids an allocation versus
	// using the concrete value of 'i' and 'val'. The downside is having
	// to interpret 'r.i' as "the current value" after Range() returns,
	// and so it needs to be initialized as -1.
	index = reflect.ValueOf(&r.i).Elem()
	value = reflect.ValueOf(&r.val).Elem()
	return
}

func (r *intsRanger) ProvidesIndex() bool { return true }

func newIntsRanger(from, to int64) *intsRanger {
	r := &intsRanger{
		to:  to,
		i:   -1,
		val: from - 1,
	}
	return r
}

// 内置集合仅在本次调用中持有反射值和迭代器，避免池中的反射字段延长整个请求的生命周期。
type rangeLoop struct {
	st         *Runtime
	node       *RangeNode
	key, value Expression
	dot, seen  bool
	result     reflect.Value
}

// 只有一个变量时，有索引的集合绑定键并切换点值，其他集合绑定值并保留外层点值。
func (l *rangeLoop) bind(indexed bool) {
	set := l.node.Set
	l.dot = set == nil
	if set == nil {
		return
	}
	if indexed {
		l.key = set.Left[0]
		l.dot = len(set.Left) == 1
		if !l.dot {
			l.value = set.Left[1]
		}
	} else {
		if len(set.Left) > 1 {
			l.node.error(errors.New("two-var range over ranger that does not provide an index"))
		}
		l.value = set.Left[0]
	}
	if l.key != nil && l.key.Type() == NodeUnderscore {
		l.key = nil
	}
	if l.value != nil && l.value.Type() == NodeUnderscore {
		l.value = nil
	}
}

func (l *rangeLoop) assign(left Expression, v reflect.Value) {
	if l.node.Set.Let {
		l.st.variables[left.String()] = v
	} else {
		l.st.executeSet(left, v)
	}
}

func (l *rangeLoop) step(key, value reflect.Value) bool {
	l.seen = true
	if l.result.IsValid() {
		return false
	}
	if l.key != nil {
		l.assign(l.key, key)
	}
	if l.value != nil {
		l.assign(l.value, value)
	}
	if l.dot {
		l.st.context = value
	}
	l.result = l.st.executeList(l.node.List)
	return !l.result.IsValid()
}

func (st *Runtime) executeRange(node *RangeNode, previous reflect.Value) reflect.Value {
	dot := st.context
	expr := node.Expression
	if node.Set != nil {
		expr = node.Set.Right[0]
	}
	v, _ := st.evalOptionalOperand(expr, false)
	if node.Set != nil && node.Set.Let {
		st.newScope()
	}
	loop := rangeLoop{st: st, node: node, result: previous}
	data, _ := indirect(v)
	if notNil(data) {
		switch {
		case v.Type().Implements(rangerType):
			r := v.Interface().(Ranger)
			loop.bind(r.ProvidesIndex())
			for {
				st.checkCanceled()
				key, value, end := r.Range()
				if end || !loop.step(key, value) {
					break
				}
			}
		case data.Kind() == reflect.Slice || data.Kind() == reflect.Array:
			loop.bind(true)
			for i := 0; i < data.Len(); i++ {
				var key reflect.Value
				if loop.key != nil {
					key = reflect.ValueOf(i)
				}
				if !loop.step(key, data.Index(i)) {
					break
				}
			}
		case data.Kind() == reflect.Map:
			loop.bind(true)
			iter := data.MapRange()
			for more := iter.Next(); more; {
				var key, value reflect.Value
				if loop.key != nil {
					key = iter.Key()
				}
				if loop.dot || loop.value != nil {
					value = iter.Value()
				}
				// 与原有 mapRanger 一样，执行模板体前预取下一项。
				more = iter.Next()
				if !loop.step(key, value) {
					break
				}
			}
		case data.Kind() == reflect.Chan:
			loop.bind(false)
			loop.channel(data)
		case v.Kind() == reflect.Func && (v.Type().CanSeq() || v.Type().CanSeq2()):
			loop.bind(v.Type().CanSeq2())
			loop.seen, loop.result = loop.sequence(v)
		default:
			node.errorf("value %v (type %s) is not rangeable", v, v.Type())
		}
	}
	st.checkCanceled()
	if !loop.seen && node.ElseList != nil {
		loop.result = st.executeList(node.ElseList)
	}
	st.context = dot
	if node.Set != nil && node.Set.Let {
		st.releaseScope(st.scope)
	}
	return loop.result
}

func (l *rangeLoop) channel(ch reflect.Value) {
	if ch.Type().ChanDir() == reflect.SendDir {
		l.node.errorf("cannot receive from send-only channel %s", ch.Type())
	}
	if l.st.requestDone == nil {
		for {
			value, ok := ch.Recv()
			if !ok || !l.step(reflect.Value{}, value) {
				return
			}
		}
	}
	cases := []reflect.SelectCase{
		{Dir: reflect.SelectRecv, Chan: ch},
		{Dir: reflect.SelectRecv, Chan: reflect.ValueOf(l.st.requestDone)},
	}
	for {
		l.st.checkCanceled()
		i, value, ok := reflect.Select(cases)
		if i == 1 {
			panic(l.st.requestCtx.Err())
		}
		if !ok || !l.step(reflect.Value{}, value) {
			return
		}
	}
}
