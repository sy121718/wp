package workbenchhttp

import (
	"os"
	"testing"

	"go_wp/internal/pipeline"
)

// 预览校验与编译依赖业务组件视图已登记；生产由 routers 装配统一登记，
// 这里显式做一次，避免测试依赖“某个 middleware 恰好 import 了 pipeline”的副作用。
func TestMain(m *testing.M) {
	pipeline.RegisterBusinessViews()
	os.Exit(m.Run())
}
