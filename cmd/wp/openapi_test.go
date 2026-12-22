package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	json "go_wp/pkg/jsonx"
)

func TestOpenAPICommandOutputsValid31JSON(t *testing.T) {
	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
	d, err := newDispatcher("", stdout, stderr)
	if err != nil {
		t.Fatalf("构造 dispatcher 失败: %v", err)
	}

	if code := d.Execute(context.Background(), []string{"openapi"}); code != 0 {
		t.Fatalf("wp openapi 失败（code=%d）：%s", code, stderr.String())
	}

	var doc map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("OpenAPI 输出非合法 JSON: %v", err)
	}
	if doc["openapi"] != "3.1.0" {
		t.Fatalf("期望 openapi 3.1.0，实际 %v", doc["openapi"])
	}
	paths, ok := doc["paths"].(map[string]any)
	if !ok || len(paths) < 10 {
		t.Fatalf("期望导出平台与权限路径，实际 paths=%v", doc["paths"])
	}
	for _, wantPath := range []string{"/livez", "/readyz", "/api/admin/login", "/api/page/list"} {
		if _, exists := paths[wantPath]; !exists {
			t.Fatalf("导出文档缺少真实路由 %s", wantPath)
		}
	}

	raw := stdout.String()
	for _, wantField := range []string{`"code"`, `"message"`, `"data"`} {
		if !bytes.Contains(stdout.Bytes(), []byte(wantField)) {
			t.Fatalf("响应信封缺少字段 %s：\n%s", wantField, raw[:min(len(raw), 500)])
		}
	}
}

func TestOpenAPICommandWritesFile(t *testing.T) {
	outFile := filepath.Join(t.TempDir(), "spec", "openapi.json")
	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
	d, err := newDispatcher("", stdout, stderr)
	if err != nil {
		t.Fatalf("构造 dispatcher 失败: %v", err)
	}
	if code := d.Execute(context.Background(), []string{"openapi", "-o", outFile}); code != 0 {
		t.Fatalf("wp openapi -o 失败（code=%d）：%s", code, stderr.String())
	}
	data, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatalf("未写出目标文件 %s: %v", outFile, err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil || doc["openapi"] != "3.1.0" {
		t.Fatalf("导出文件非合法 OpenAPI 3.1 JSON: %v", err)
	}
}

func TestBuildOpenAPIJSONFailsWhenPermissionCatalogMissing(t *testing.T) {
	if _, err := buildOpenAPIJSON(t.TempDir()); err == nil {
		t.Fatal("缺少 sys_permission.sql 时必须明确报错，不得静默输出残缺路径目录")
	}
}
