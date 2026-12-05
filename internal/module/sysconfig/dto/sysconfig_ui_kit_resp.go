package sysconfigdto

// UIKitPageResp 是开发用组件陈列页的渲染数据。
//
// 只带页面需要的事实（SSE 演示端点地址），组件演示自身是纯静态结构：
// 陈列页展示的是「模板契约」，不该有业务数据。
type UIKitPageResp struct {
	// StreamURL 是 SSE 演示端点；页面把它写进 data-sse-zone。
	StreamURL string
}
