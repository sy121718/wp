package routers

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"go_wp/config"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/web"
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
	// 审计装配跳过 seed：seed 会把被删掉的授权资源补回来，
	// 「目录里根本没有这条权限点」就会被自动修复掩盖，漂移永远看不见。
	if strings.EqualFold(strings.TrimSpace(os.Getenv("WP_AUDIT_NO_SEED")), "1") {
		config.DisableMigrations()
	}
	if err := config.InitComponents(); err != nil {
		return nil, nil, fmt.Errorf("组件初始化失败: %w", err)
	}
	router := web.New(nil)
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
		if r.Name != "" {
			handlers = append(handlers, fmt.Sprintf("NAMED %s %s %s", r.Method, r.Path, r.Name))
		}
		handlers = append(handlers, fmt.Sprintf("HANDLER %s %s %v", r.Method, r.Path, r.Handler))
		handlers = append(handlers, fmt.Sprintf("PROTOCOL %s %s %s", r.Method, r.Path, r.Protocol))
		if rawMeta, ok := router.RouteMeta(r.Method, r.Path, mw.RouteAuthzMetaKey); ok {
			if target, ok := rawMeta.(mw.AuthzTarget); ok && target.Obj != "" {
				handlers = append(handlers, fmt.Sprintf("AUTHZ %s %s %s %s", r.Method, r.Path, target.Obj, target.Act))
			}
		}
	}
	for _, r := range resourceRoutes(router) {
		handlers = append(handlers, fmt.Sprintf("RESOURCE %s %s %s %s %t", r.Method, r.Path, r.APIMethod, r.APIPath, r.Navigable))
	}
	return lines, handlers, nil
}
