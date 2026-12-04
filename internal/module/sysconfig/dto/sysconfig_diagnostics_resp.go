package sysconfigdto

// DiagnosticsMetric 是诊断页上的一条指标。
//
// Label 用技术名词原文（Goroutines、InUse、WaitCount 等），面向开发者，不做语言切换。
type DiagnosticsMetric struct {
	Label string
	Value string
}

// DiagnosticsSection 是一组指标；Status 取值 ok / warn / not_enabled。
//
// 未启用或无法采集的组件一律 not_enabled，页面照常渲染，不报 500。
type DiagnosticsSection struct {
	Title   string
	Status  string
	Metrics []DiagnosticsMetric
}

// DiagnosticsPageResp 是只读诊断页的渲染数据。
type DiagnosticsPageResp struct {
	Sections []DiagnosticsSection
}
