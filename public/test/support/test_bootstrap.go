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
			config.ResetForTest()
			return nil, nil, fmt.Errorf("初始化组件失败: %w", err)
		}
		componentsInited = true
	}

	// 组合根改写进程级模板端口，失败与正常退出都要恢复原来的配置。
	routeResolve, routeStrict := jet.RoutePort()
	var assembly *routers.Assembly
	var once sync.Once
	var closeErr error
	cleanup := func() error {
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
	assembled := false
	defer func() {
		if !assembled {
			_ = cleanup()
		}
	}()

	engine := web.New(nil)
	middleware.Setup(engine)
	if options.UseDefaultRoute || options.RouteRegistrar == nil {
		assembly = routers.StartAssembly(context.Background(), engine, config.ValidateReady)
	}
	if options.RouteRegistrar != nil {
		options.RouteRegistrar(engine)
	}
	assembled = true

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
