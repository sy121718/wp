package test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

// InstallNamedRoutePort 从模块路由源码解析 `pages.GET("/path", ...).Name("名")` 声明，
// 按 prefix 注册进 router 并装配模板 route() 的反查端口。
//
// 测试里渲染出的链接因此与生产完全一致，而名字表不用手抄：路由改名或新增后测试自动跟随。
// 只沿同一条路由调用链查找名称，跳过消息、协议等不影响路径的声明。
func InstallNamedRoutePort(t testing.TB, router *web.Router, prefix string, files ...string) {
	t.Helper()
	if router == nil {
		t.Fatal("InstallNamedRoutePort 需要非 nil router")
	}
	if err := registerNamedRoutes(router, prefix, files...); err != nil {
		t.Fatalf("解析路由源码失败：%v", err)
	}
	previous, strict := jet.RoutePort()
	jet.SetRoutePort(router.URL, false)
	t.Cleanup(func() { jet.SetRoutePort(previous, strict) })
}

// InstallNamedRoutePortForPackage 供 TestMain 使用：装配包级模板 route() 端口。
//
// 包内所有渲染测试共享同一份反查表，不必每个 helper 重复装配；端口只读，无并发风险。
func InstallNamedRoutePortForPackage(prefix string, files ...string) error {
	router := web.New(nil)
	if err := registerNamedRoutes(router, prefix, files...); err != nil {
		return err
	}
	jet.SetRoutePort(router.URL, false)
	return nil
}

func registerNamedRoutes(router *web.Router, prefix string, files ...string) error {
	for _, file := range files {
		// 允许 glob：`*_router.go` 之类，新增模块路由文件时测试不用逐个补名字。
		paths := []string{file}
		if strings.ContainsAny(file, "*?[") {
			matched, err := filepath.Glob(file)
			if err != nil {
				return err
			}
			if len(matched) > 0 {
				paths = matched
			}
		}
		for _, p := range paths {
			if err := registerNamedRoutesFromFile(router, prefix, p); err != nil {
				return err
			}
		}
	}
	return nil
}

func registerNamedRoutesFromFile(router *web.Router, prefix, file string) error {
	src, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
	if err != nil {
		return err
	}
	admin := router.Group(prefix)
	ast.Inspect(src, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok || len(call.Args) != 1 {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Name" {
			return true
		}
		if name := routeLiteral(call.Args[0]); name != "" {
			if route := namedRoute(admin, sel.X); route != nil {
				route.Name(name)
			}
		}
		return true
	})
	return nil
}

// 只沿 Name 接收者反查本条调用链，避免将前一条未命名路由、注释或参数中的调用串入。
func namedRoute(router *web.Router, expr ast.Expr) *web.RouteHandle {
	var method, path string
	var groups []string
	for {
		switch n := ast.Unparen(expr).(type) {
		case *ast.CallExpr:
			sel, ok := n.Fun.(*ast.SelectorExpr)
			if !ok {
				return nil
			}
			switch sel.Sel.Name {
			case "GET", "POST":
				if method != "" || len(n.Args) < 2 {
					return nil
				}
				method, path = sel.Sel.Name, routeLiteral(n.Args[0])
				if path == "" {
					return nil
				}
			case "Group":
				if method == "" || len(n.Args) == 0 {
					return nil
				}
				group, ok := n.Args[0].(*ast.BasicLit)
				if !ok || group.Kind != token.STRING {
					return nil
				}
				groups = append(groups, routeLiteral(group))
			case "Page", "Fragment", "Action", "JSON", "Stream", "Scene", "SuccessFragment", "OnSuccess", "WithMeta", "Use", "SetMeta", "OpenAPI":
				// 协议和场景不改变反查路径，参数可以是常量或模板字面量。
			default:
				return nil
			}
			expr = sel.X
		case *ast.SelectorExpr:
			expr = n.Sel
		case *ast.Ident:
			switch n.Name {
			case "pages", "adminPages", "AdminPages", "g":
				for _, group := range slices.Backward(groups) {
					router = router.Group(group)
				}
				switch method {
				case "GET":
					return router.GET(path, func(*web.Ctx) {})
				case "POST":
					return router.POST(path, func(*web.Ctx) {})
				}
			}
			return nil
		default:
			return nil
		}
	}
}

func routeLiteral(expr ast.Expr) string {
	lit, ok := expr.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return ""
	}
	value, _ := strconv.Unquote(lit.Value)
	return value
}
