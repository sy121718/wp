package feature

import (
	"os"
	"testing"

	"go_wp/pkg/testkit"
)

// 后台页面模板里的界面链接走 route(name)，渲染测试需要独立的命名路由反查端口。
func TestMain(m *testing.M) {
	if err := testkit.InstallNamedRoutePortForPackage("/admin",
		"../../../../internal/module/*/inbound/http/*_router.go"); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}
