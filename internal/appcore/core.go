package appcore

import (
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/platform"
)

// Core 是应用启动期共享的基础依赖：一份平台句柄加全仓通用的只读工程读口。
// 准入规则见 AGENTS.md 不变量 8，并由 public/test/architecture/appcore_core_test.go 守卫。
type Core struct {
	*platform.Platform
	Projects projectcontract.ProjectReader
}
