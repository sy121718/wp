package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"go_wp/pkg/openapi"
)

type apiPermissionRow struct {
	Code    string
	Summary string
	Path    string
	Method  string
}

var permInsertRowRe = regexp.MustCompile(`\(\s*\d+\s*,\s*'([^']+)'\s*,\s*'([^']+)'\s*,\s*'[^']+'\s*,\s*'(/[^']+)'\s*,\s*'([A-Z]+)'`)

var pathColonParamRe = regexp.MustCompile(`:([A-Za-z0-9_]+)`)

func (d *dispatcher) runOpenAPI(_ context.Context, args []string) int {
	fs := flag.NewFlagSet("openapi", flag.ContinueOnError)
	fs.SetOutput(d.stderr)
	outPath := fs.String("o", "", "输出文件路径（默认打印到标准输出）")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	payload, err := buildOpenAPIJSON(d.root)
	if err != nil {
		fmt.Fprintf(d.stderr, "生成 OpenAPI 文档失败：%v\n", err)
		return 1
	}

	if path := strings.TrimSpace(*outPath); path != "" {
		if dir := filepath.Dir(path); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o750); err != nil {
				fmt.Fprintf(d.stderr, "创建输出目录失败：%v\n", err)
				return 1
			}
		}
		if err := os.WriteFile(path, append(payload, '\n'), 0o644); err != nil {
			fmt.Fprintf(d.stderr, "写入 OpenAPI 文件失败：%v\n", err)
			return 1
		}
		fmt.Fprintf(d.stdout, "✓ 已导出 OpenAPI 3.1 JSON 至 %s\n", path)
		return 0
	}

	_, _ = d.stdout.Write(append(payload, '\n'))
	return 0
}

func buildOpenAPIJSON(root string) ([]byte, error) {
	spec := openapi.New(openapi.Info{
		Title:       "go_wp API (Path Catalog)",
		Version:     "1.0.0",
		Description: "go_wp API 路径目录（由平台固定入口与 public/schema/tables/sys_permission.sql 汇总；不包含完整 DTO/错误码/鉴权契约，统一 {code, message, data} 响应信封）。",
	})

	endpoints := basePlatformOpenAPIEndpoints()
	permFile := filepath.Join(root, "public", "schema", "tables", "sys_permission.sql")
	raw, err := os.ReadFile(permFile)
	if err != nil {
		return nil, fmt.Errorf("读取权限目录 %s 失败（拒绝静默降级输出不完整路径目录）: %w", permFile, err)
	}
	for _, row := range parsePermissionAPIRows(string(raw)) {
		if !strings.HasPrefix(row.Path, "/api/") {
			continue
		}
		endpoints = append(endpoints, openapi.Endpoint{
			Method:  row.Method,
			Path:    normalizeOpenAPIPath(row.Path),
			Summary: row.Summary + " (" + row.Code + ")",
		})
	}

	seen := make(map[string]bool, len(endpoints))
	for _, ep := range endpoints {
		key := strings.ToUpper(ep.Method) + " " + ep.Path
		if seen[key] {
			continue
		}
		seen[key] = true
		if err := spec.Add(ep); err != nil {
			return nil, fmt.Errorf("添加路由 %s 失败: %w", key, err)
		}
	}
	return spec.JSON()
}

func parsePermissionAPIRows(sql string) []apiPermissionRow {
	matches := permInsertRowRe.FindAllStringSubmatch(sql, -1)
	rows := make([]apiPermissionRow, 0, len(matches))
	for _, m := range matches {
		rows = append(rows, apiPermissionRow{
			Code:    m[1],
			Summary: m[2],
			Path:    m[3],
			Method:  m[4],
		})
	}
	return rows
}

func normalizeOpenAPIPath(p string) string {
	return pathColonParamRe.ReplaceAllString(p, "{$1}")
}

func basePlatformOpenAPIEndpoints() []openapi.Endpoint {
	return []openapi.Endpoint{
		{Method: "GET", Path: "/livez", Summary: "存活探针", Errors: []int{500}},
		{Method: "GET", Path: "/readyz", Summary: "就绪探针", Errors: []int{503, 500}},
		{Method: "GET", Path: "/api/captcha", Summary: "获取登录验证码", Errors: []int{429, 500}},
		{Method: "POST", Path: "/api/admin/login", Summary: "管理员登录"},
		{Method: "POST", Path: "/api/admin/logout", Summary: "管理员登出"},
		{Method: "GET", Path: "/api/admin/profile", Summary: "当前管理员资料"},
		{Method: "GET", Path: "/api/site/cart", Summary: "读取访客购物车快照"},
		{Method: "POST", Path: "/api/site/payments/webhook/{projectId}/{channelCode}", Summary: "第三方支付异步回调"},
		{Method: "POST", Path: "/api/site/payments/external/report", Summary: "外部支付状态上报"},
		{Method: "POST", Path: "/analytics/collect", Summary: "访客行为采集信标", Status: 204},
	}
}
