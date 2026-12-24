package test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

var (
	// 只认后台页面组：pages / adminPages / g。workbenchPages 与其它组不参与。
	// 组变量后面可以直接接 GET/POST，也可以先声明协议/场景再注册：
	// `pages.Page().GET(...)`、`g.Scene("x").Fragment().POST(...)`。
	routeDeclPattern = regexp.MustCompile(`\b(?:pages|adminPages|AdminPages|g)(?:\.(?:Group\(\s*"[^"]*"\s*\)|Scene\(\s*"[^"]*"\s*\)|Page\(\)|Fragment\(\)|Action\(\)|JSON\(\)|Stream\(\)))*\.(?:GET|POST)\(\s*"([^"]+)"`)
	routeNamePattern = regexp.MustCompile(`^(?:\s*\.(?:Page|Fragment|Action|JSON|Stream)\(\s*\)|\s*\.Scene\(\s*"[^"]*"\s*\))*\s*\.Name\(\s*"([^"]+)"\s*\)`)
)

// InstallNamedRoutePort 从模块路由源码解析 `pages.GET("/path", ...).Name("名")` 声明，
// 按 prefix 注册进 router 并装配模板 route() 的反查端口。
//
// 测试里渲染出的链接因此与生产完全一致，而名字表不用手抄：路由改名或新增后测试自动跟随。
// 只认紧跟在本次调用结束括号之后的 `.Name(...)`，不做窗口模糊匹配。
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
	src, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	text := string(src)
	for _, loc := range routeDeclPattern.FindAllStringSubmatchIndex(text, -1) {
		path := text[loc[2]:loc[3]]
		// 匹配尾部是注册方法本身（`.GET("path"`）；链式前缀在前，不能拿
		// segment 里第一个 `(` 当注册调用的左括号。
		segment := text[loc[0]:loc[1]]
		marker := ".GET("
		if strings.Contains(segment, ".POST(") {
			marker = ".POST("
		}
		open := loc[0] + strings.LastIndex(segment, marker) + len(marker) - 1
		closeIdx, ok := matchParen(text, open)
		if !ok {
			continue
		}
		tailEnd := closeIdx + 120
		if tailEnd > len(text) {
			tailEnd = len(text)
		}
		name := routeNamePattern.FindStringSubmatch(strings.TrimSpace(text[closeIdx+1 : tailEnd]))
		if name == nil {
			continue
		}
		router.GET(prefix+path, func(*web.Ctx) {}).Name(name[1])
	}
	return nil
}

// matchParen 返回与 open 处 '(' 配对的 ')' 下标。
func matchParen(text string, open int) (int, bool) {
	if open < 0 || open >= len(text) || text[open] != '(' {
		return 0, false
	}
	depth := 0
	for i := open; i < len(text); i++ {
		switch text[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i, true
			}
		}
	}
	return 0, false
}
