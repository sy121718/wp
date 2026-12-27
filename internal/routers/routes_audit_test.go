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
	defer cancel()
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
	delegated, err := delegationAuditLines(router)
	if err != nil {
		return nil, nil, err
	}
	return lines, append(handlers, delegated...), nil
}

// 每条代办依赖逐一导出，检查原后台授权对象存在。普通双授权路由仍核对自身策略。
func delegationAuditLines(router *web.Router) ([]string, error) {
	targets := map[web.APITarget]bool{}
	for _, r := range resourceRoutes(router) {
		targets[web.APITarget{Method: r.APIMethod, Path: r.APIPath}] = true
	}
	var lines []string
	for _, r := range router.APIEntries() {
		if !r.Meta.ActingAsOnly {
			continue
		}
		meta, _ := router.RouteMeta(r.Method, r.Pattern, mw.RouteAuthzMetaKey)
		if _, ok := meta.(mw.AuthzTarget); !ok || len(r.Meta.ActingAs) == 0 {
			return nil, fmt.Errorf("代调入口 %s %s 缺少鉴权守卫或目标", r.Method, r.Pattern)
		}
		for _, target := range r.Meta.ActingAs {
			if !targets[target] || target.Method == r.Method && target.Path == r.Pattern {
				return nil, fmt.Errorf("代调入口 %s %s 引用了无效的后台鉴权目标 %s %s", r.Method, r.Pattern, target.Method, target.Path)
			}
			lines = append(lines, fmt.Sprintf("DELEGATE %s %s %s %s", r.Method, r.Pattern, target.Method, target.Path))
		}
	}
	return lines, nil
}

func TestAuditDelegatedRoutes(t *testing.T) {
	read := web.APITarget{Path: "/api/read", Method: "GET"}
	save := web.APITarget{Path: "/api/save", Method: "POST"}
	for _, tc := range []struct {
		name    string
		targets []web.APITarget
		valid   bool
	}{
		{"全量守卫", []web.APITarget{read, save}, true},
		{"没有目标", nil, false},
		{"错误方法", []web.APITarget{read, {Path: "/api/save", Method: "GET"}}, false},
		{"无后台守卫", []web.APITarget{{Path: "/api/free", Method: "GET"}}, false},
		{"自引用", []web.APITarget{{Path: "/api/v1/changes", Method: "POST"}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := web.New(nil)
			handler := func(c *web.Ctx) {}
			r.GET("/api/free", handler)
			protected := r.Group("/api", mw.CasbinMiddleware()).WithMeta(mw.RouteAuthzMetaKey, mw.AuthzTarget{}).JSON()
			protected.GET("/read", handler)
			protected.POST("/save", handler)
			protected.POST("/v1/changes", handler).OpenAPI(web.APIMeta{Domain: "demo", ActingAsOnly: true, ActingAs: tc.targets})
			protected.GET("/v1/regular", handler).OpenAPI(web.APIMeta{Domain: "demo", ActingAs: []web.APITarget{read}})
			seenRegular := false
			for _, route := range resourceRoutes(r) {
				if route.Path == "/api/v1/changes" {
					t.Fatal("仅限代调的操作出现在直授权目录")
				}
				if route.Path == "/api/v1/regular" {
					seenRegular = true
				}
			}
			if !seenRegular {
				t.Fatal("普通双授权入口丢失")
			}
			lines, err := delegationAuditLines(r)
			if (err == nil) != tc.valid {
				t.Fatalf("核验目标 %v %v", lines, err)
			}
			if tc.valid && strings.Join(lines, "\n") != "DELEGATE POST /api/v1/changes GET /api/read\nDELEGATE POST /api/v1/changes POST /api/save" {
				t.Fatalf("未按顺序导出全部后台权限 %v", lines)
			}
		})
	}
}
