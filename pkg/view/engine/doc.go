// Package engine 是本仓内化的 Jet 模板引擎（上游基线 v6.3.3，见 UPSTREAM.md）。
//
// 它是纯 Go 通用模板引擎：不认识 HTMX、浏览器 DOM、业务表单或任何前端交互语义，
// 也不依赖 internal/**。上层渲染接线在 pkg/view/jet。
package engine
