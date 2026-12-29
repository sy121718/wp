package engine

import "reflect"

// 与 iter.Seq / Seq2 在同一个调用栈中逐项渲染。模板异常时先向生产者返回 false，
// 待其完成清理后再把异常交回模板的 try 或调用方。无需收集切片或额外的 goroutine。
// 仅此分支的循环状态会被反射回调捕获。
func (l rangeLoop) sequence(v reflect.Value) (bool, reflect.Value) {
	var interrupted any
	// 即使生产者保存了回调，返回后也不应再引用已回池的 Runtime。
	defer func() {
		l = rangeLoop{}
		interrupted = nil
	}()
	yes := []reflect.Value{reflect.ValueOf(true)}
	no := []reflect.Value{reflect.ValueOf(false)}
	yield := reflect.MakeFunc(v.Type().In(0), func(args []reflect.Value) (out []reflect.Value) {
		if l.st == nil || interrupted != nil {
			return no
		}
		defer func() {
			if r := recover(); r != nil {
				interrupted = r
				out = no
			}
		}()
		l.st.checkCanceled()
		var key reflect.Value
		if len(args) == 2 {
			key = args[0]
		}
		if !l.step(key, args[len(args)-1]) {
			return no
		}
		return yes
	})
	v.Call([]reflect.Value{yield})
	if interrupted != nil {
		panic(interrupted)
	}
	return l.seen, l.result
}
