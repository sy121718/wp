package support

import (
	"errors"
	"path/filepath"
	"runtime"
	"sync"

	"go_wp/pkg/testkit"
)

var routePortOnce sync.Once

// init 装一次模板 route() 反查端口：后台整页渲染要生成真实链接，
// 各 feature 包不必各自装配；装配失败时不阻断测试（链接降级为 #）。
//
// 源码路径由 runtime.Caller 推出仓库根，不依赖测试进程的工作目录。
func init() {
	routePortOnce.Do(func() {
		root, err := repoRootForRoutePort()
		if err != nil {
			return
		}
		glob := filepath.Join(root, "internal", "module", "*", "inbound", "http", "*_router.go")
		_ = testkit.InstallNamedRoutePortForPackage("/admin", glob)
	})
}

// repoRootForRoutePort 由本文件源码路径上溯到仓库根（.../<root>/public/test/support/route_port.go）。
func repoRootForRoutePort() (string, error) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "", errors.New("无法定位 support 包源码路径")
	}
	return filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(file)))), nil
}
