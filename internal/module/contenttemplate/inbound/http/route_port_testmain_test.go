package contenttemplatehttp

import (
	"os"
	"testing"

	"go_wp/pkg/testkit"
)

// TestMain 装配包级模板 route() 端口：渲染测试里的链接与生产同源，
// 名字表由本包的 *_router.go 声明解析而来，路由改名后自动跟随。
func TestMain(m *testing.M) {
	if err := testkit.InstallNamedRoutePortForPackage("/admin", "../../../*/inbound/http/*_router.go"); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}
