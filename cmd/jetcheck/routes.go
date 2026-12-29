package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// 模板 route("name", ...) 的路由名必须在注册处用 .Name(...) 声明过。
// 拼错的名字在运行期只会降级成 "#"，所以门禁期就要报红。

var routeNamePattern = regexp.MustCompile(`\.Name\(\s*"([^"]+)"\s*\)`)

var templateRoutePattern = regexp.MustCompile(`\broute\(\s*"([^"]*)"`)

// collectRouteNames 扫描 Go 源码里的链式命名：`.Name("admin.product.edit")`。
//
// 只认字符串字面量：注册侧用变量拼名字同样无法在门禁期核对，应当当缺陷处理。
func collectRouteNames(root string) (map[string]struct{}, error) {
	names := map[string]struct{}{}
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			switch info.Name() {
			case ".git", "node_modules":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, m := range routeNamePattern.FindAllStringSubmatch(string(raw), -1) {
			names[m[1]] = struct{}{}
		}
		return nil
	})
	return names, err
}

// checkTemplateRouteNames 校验模板里 route() 的首参是否都注册过。
func checkTemplateRouteNames(rel, content string, names map[string]struct{}) []string {
	var issues []string
	for _, m := range templateRoutePattern.FindAllStringSubmatchIndex(content, -1) {
		name := content[m[2]:m[3]]
		line := 1 + strings.Count(content[:m[0]], "\n")
		if name == "" {
			issues = append(issues, fmt.Sprintf("%s:%d: route() 的路由名不能为空", rel, line))
			continue
		}
		if _, ok := names[name]; ok {
			continue
		}
		issues = append(issues, fmt.Sprintf("%s:%d: route(%q) 引用了未注册的路由名（在路由注册处用 .Name(...) 声明）", rel, line, name))
	}
	return issues
}

// routeNameIssues 是先收集注册名、再逐模板核对的组合入口；routesRoot 为空表示关闭。
func routeNameIssues(dir, routesRoot string, exts []string) ([]string, error) {
	if routesRoot == "" {
		return nil, nil
	}
	names, err := collectRouteNames(routesRoot)
	if err != nil {
		return nil, err
	}
	files, err := collectTemplates(dir, exts, false)
	if err != nil {
		return nil, err
	}
	var issues []string
	for _, file := range files {
		content, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		issues = append(issues, checkTemplateRouteNames(file, stripJetComments(string(content)), names)...)
	}
	return issues, nil
}
