package workbenchcontract

import "go_wp/pkg/wiring"

// 本模块提供给装配期其他模块的能力键。
const (
	// CapWorkbenchHandle 是工作台句柄：预览、检查器、画布与概览端口都挂在它上面，
	// 端口由其他模块在 Resolve 阶段注入。
	CapWorkbenchHandle wiring.Key = "workbench.WorkbenchHandle"
)
