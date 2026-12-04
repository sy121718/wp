package engine

import "reflect"

// seqRanger 支持 Go 1.23+ 的 iter.Seq / iter.Seq2（形如 func(yield func(V) bool)
// 与 func(yield func(K, V) bool)）。
//
// 语义说明：模板 range 本身就是一次完整遍历，因此这里在 getRanger 阶段把序列
// 一次性收集成键值切片，而不是用 goroutine 桥接推/拉模型——后者在模板出错
// panic 的路径上没有可靠的停止点，会泄漏 goroutine。代价是内存 O(n)，与上游
// 对 slice/map 的处理一致；无限序列不支持（上游对无限 channel 同样跑不完）。
type seqRanger struct {
	keys  []reflect.Value
	vals  []reflect.Value
	i     int
	index bool
}

var _ Ranger = &seqRanger{}

func (r *seqRanger) Range() (index, value reflect.Value, end bool) {
	if r.i >= len(r.vals) {
		return reflect.Value{}, reflect.Value{}, true
	}
	if r.index && len(r.keys) > r.i {
		index = r.keys[r.i]
	}
	value = r.vals[r.i]
	r.i++
	return index, value, false
}

func (r *seqRanger) ProvidesIndex() bool { return r.index }

// newSeqRanger 判断 v 是否是 iter.Seq / iter.Seq2，是则收集并返回 ranger。
func newSeqRanger(v reflect.Value) (Ranger, bool) {
	t := v.Type()
	if t.Kind() != reflect.Func || t.NumIn() != 1 || t.NumOut() != 0 {
		return nil, false
	}
	yieldType := t.In(0)
	if yieldType.Kind() != reflect.Func || yieldType.NumOut() != 1 || yieldType.Out(0).Kind() != reflect.Bool {
		return nil, false
	}
	arity := yieldType.NumIn()
	if arity != 1 && arity != 2 {
		return nil, false
	}

	r := &seqRanger{index: arity == 2}
	yield := reflect.MakeFunc(yieldType, func(args []reflect.Value) []reflect.Value {
		if arity == 2 {
			r.keys = append(r.keys, args[0])
			r.vals = append(r.vals, args[1])
		} else {
			r.vals = append(r.vals, args[0])
		}
		return []reflect.Value{reflect.ValueOf(true)}
	})
	v.Call([]reflect.Value{yield})
	return r, true
}
