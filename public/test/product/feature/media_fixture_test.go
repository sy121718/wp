package feature

import (
	"fmt"
	"os"
	"testing"

	"go_wp/pkg/storage/upload"
	"go_wp/pkg/testkit"

	"github.com/spf13/viper"
)

const testMediaBaseURL = "https://media.example.test/storage"

func initFixtureMedia() error {
	cfg := viper.New()
	cfg.Set("upload.default_provider", "local")
	cfg.Set("upload.base_url", testMediaBaseURL)
	return upload.Init(cfg)
}

func TestMain(m *testing.M) {
	if err := initFixtureMedia(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	// 模板里的 route(...) 要能反查到真实路由名，否则链接降级成 #，写操作链路断言会假红。
	if err := testkit.InstallNamedRoutePortForPackage("/admin", "../../../../internal/module/*/inbound/http/*_router.go"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	code := m.Run()
	if err := upload.Close(); err != nil && code == 0 {
		fmt.Fprintln(os.Stderr, err)
		code = 1
	}
	os.Exit(code)
}
