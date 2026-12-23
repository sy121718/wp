package web

import (
	"reflect"
	"sync"
)

// protocolMarkers 记录「哪个中间件代表哪种协议」。
//
// 路由可以用一个中间件声明自己是 HTML 页面还是局部片段（view.HTMLPage /
// view.HTMLFragment）；注册期靠函数身份换成协议常量，请求期便把协议放进
// Ctx，于是提前拒绝（还没跑路由级中间件）也能落到正确的失败出口。
//
// 用函数身份而不是运行时名字：名字会被包装闭包改掉，也不该成为跨包约定。
var (
	protocolMarkersMu sync.RWMutex
	protocolMarkers   = map[uintptr]Protocol{}
)

// MarkProtocol 把一个中间件登记为某种协议的声明者（装配期调用一次）。
func MarkProtocol(mw Middleware, p Protocol) {
	if mw == nil {
		return
	}
	v := reflect.ValueOf(mw)
	if v.Kind() != reflect.Func || v.IsNil() {
		return
	}
	protocolMarkersMu.Lock()
	protocolMarkers[v.Pointer()] = p
	protocolMarkersMu.Unlock()
}

// protocolOf 返回中间件声明的协议。
func protocolOf(mw Middleware) (Protocol, bool) {
	if mw == nil {
		return 0, false
	}
	v := reflect.ValueOf(mw)
	if v.Kind() != reflect.Func || v.IsNil() {
		return 0, false
	}
	protocolMarkersMu.RLock()
	p, ok := protocolMarkers[v.Pointer()]
	protocolMarkersMu.RUnlock()
	return p, ok
}
