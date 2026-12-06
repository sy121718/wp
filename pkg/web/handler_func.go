package web

// handlerFunc 把「无返回值、自己写响应」的处理函数包成 Handler。
//
// 存量处理器逐个改写成返回 Result 的形态属于重写业务出口，与底座本身无关；
// 这里只负责把这样的函数接进链里，不改变它的写出行为。写完之后返回 nil 表示
// 「没有额外结果」—— dispatch 会因为 c.Written() 为真而不再渲染。
func handlerFunc(fn func(*Ctx)) Handler {
	return func(c *Ctx) Result {
		fn(c)
		return nil
	}
}
