package templates

import (
	"os"
	"testing"

	"go_wp/pkg/testkit"
)

// TestMain 装配包级模板 route() 端口：模板契约测试渲染出的链接与生产同源。
//
// 名字表由全部后台路由文件的 .Name(...) 声明解析而来，新增页面或改名后测试自动跟随；
// 未命名模块的模板仍用手写路径，不受影响。
func TestMain(m *testing.M) {
	if err := testkit.InstallNamedRoutePortForPackage("/admin", "../module/*/inbound/http/*_router.go"); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}
