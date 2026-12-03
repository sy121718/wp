package routers

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"go_wp/config"
)

// TestDumpRoutesForAudit 是写端点契约工具的路由导出入口。
//
// 它只在 WP_DUMP_ROUTES=1 时运行，需要数据库与完整组件装配；输出格式由
// cmd/write-contracts 解析。不是业务测试，也不进入默认测试执行。
func TestDumpRoutesForAudit(t *testing.T) {
	if strings.TrimSpace(os.Getenv("WP_DUMP_ROUTES")) != "1" {
		t.Skip("设置 WP_DUMP_ROUTES=1 才运行（需要数据库与完整组件装配）")
	}
	lines, handlers, err := assembleRouteDump()
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range lines {
		fmt.Println(line)
	}
	for _, handler := range handlers {
		fmt.Println(handler)
	}
}

func assembleRouteDump() ([]string, []string, error) {
	configPath := strings.TrimSpace(os.Getenv("GOWP_AUDIT_CONFIG"))
	if configPath == "" {
		configPath = "../../config.yaml"
	}
	if err := config.Init(configPath); err != nil {
		return nil, nil, fmt.Errorf("配置加载失败: %w", err)
	}
	if _, err := config.GetServer(); err != nil {
		return nil, nil, fmt.Errorf("server 配置解析失败: %w", err)
	}
	// 路由审计使用真实发布模板；go test 的包工作目录不是开发模板根。
	previousMode := gin.Mode()
	gin.SetMode(gin.ReleaseMode)
	defer gin.SetMode(previousMode)
	// 审计装配跳过 seed：seed 会把被删掉的权限码补回来，
	// 「目录里根本没有这条权限点」就会被自动修复掩盖，漂移永远看不见。
	if strings.EqualFold(strings.TrimSpace(os.Getenv("WP_AUDIT_NO_SEED")), "1") {
		if v, verr := config.GetViper(); verr == nil && v != nil {
			databaseConfig := v.GetStringMap("database")
			databaseConfig["run_migrations"] = false
			v.Set("database", databaseConfig)
		}
	}
	if err := config.InitComponents(); err != nil {
		return nil, nil, fmt.Errorf("组件初始化失败: %w", err)
	}
	router := gin.New()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	asm := newAssembly(ctx, router)
	if err := runAssembly(asm, func() error { return nil }, false); err != nil {
		return nil, nil, err
	}

	lines := make([]string, 0, 512)
	handlers := make([]string, 0, 512)
	for _, r := range router.Routes() {
		lines = append(lines, r.Method+" "+r.Path)
		handlers = append(handlers, "HANDLER "+r.Method+" "+r.Path+" "+r.Handler)
	}
	return lines, handlers, nil
}
