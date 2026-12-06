package support

import (
	"context"
	"fmt"
	"go_wp/config"
	"go_wp/internal/middleware"
	"go_wp/internal/routers"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

type BootstrapOptions struct {
	ConfigPath      string
	GinMode         string
	InitComponents  bool
	UseDefaultRoute bool
	RouteRegistrar  func(engine *web.Router)
}

func SetupTestBootstrap(options BootstrapOptions) (*web.Router, func() error, error) {
	config.ResetForTest()

	configPath := strings.TrimSpace(options.ConfigPath)
	if configPath == "" {

		if options.InitComponents {
			return nil, nil, fmt.Errorf("初始化外部组件的测试必须显式提供隔离配置")
		}
		example, err := os.ReadFile(resolveConfigPath("config.yaml.example"))
		if err != nil {
			return nil, nil, err
		}

		tmp, err := os.CreateTemp("", "gowp-test-config-*.yaml")
		if err != nil {
			return nil, nil, err
		}
		defer os.Remove(tmp.Name())
		if _, err = tmp.Write(example); err != nil {
			_ = tmp.Close()
			return nil, nil, err
		}
		if err = tmp.Close(); err != nil {
			return nil, nil, err
		}
		configPath = tmp.Name()
	}
	configPath = resolveConfigPath(configPath)

	if err := config.Init(configPath); err != nil {
		return nil, nil, fmt.Errorf("初始化配置失败: %w", err)
	}

	componentsInited := false
	if options.InitComponents {
		if err := config.InitComponents(); err != nil {
			return nil, nil, fmt.Errorf("初始化组件失败: %w", err)
		}
		componentsInited = true
	}

	engine := web.New(nil)
	middleware.Setup(engine)

	useDefaultRoute := options.UseDefaultRoute
	if !useDefaultRoute && options.RouteRegistrar == nil {
		useDefaultRoute = true
	}

	// 组合根装配会把进程级模板 route() 端口指向装配出的 router（debug 下开启严格模式）。
	// 记下装配前的端口，收尾恢复：否则同包后续的页面渲染测试会按这份残缺路由表求值。
	routeResolve, routeStrict := jet.RoutePort()

	var assembly *routers.Assembly
	if useDefaultRoute {
		assembly = routers.StartAssembly(context.Background(), engine, config.ValidateReady)
	}

	if options.RouteRegistrar != nil {
		options.RouteRegistrar(engine)
	}

	var once sync.Once
	cleanup := func() error {
		var closeErr error
		once.Do(func() {
			if assembly != nil {
				assembly.Stop()
			}
			if componentsInited {
				closeErr = config.CloseComponents()
			}
			jet.SetRoutePort(routeResolve, routeStrict)
			config.ResetForTest()
		})
		return closeErr
	}

	return engine, cleanup, nil
}

func resolveConfigPath(configPath string) string {
	if filepath.IsAbs(configPath) {
		return configPath
	}

	if fileExists(configPath) {
		return configPath
	}

	workingDir, err := os.Getwd()
	if err != nil {
		return configPath
	}

	currentDir := workingDir
	for {
		candidate := filepath.Join(currentDir, configPath)
		if fileExists(candidate) {
			return candidate
		}

		parentDir := filepath.Dir(currentDir)
		if parentDir == currentDir {
			break
		}
		currentDir = parentDir
	}

	return configPath
}

func fileExists(path string) bool {
	if path == "" {
		return false
	}

	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return !info.IsDir()
}
