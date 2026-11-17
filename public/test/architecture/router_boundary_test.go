package architecture

import (
	"path/filepath"
	"strings"
	"testing"
)

// routers 是组合根：显式构造服务、连接契约和适配器、挂载入口。
// 组合根不得绕过服务直接依赖模型或请求 DTO。
func TestRouterLayerDoesNotImportModelsOrDTOs(t *testing.T) {
	root := repoRoot(t)
	hits, err := scanImports(filepath.Join(root, "internal", "routers"), func(importPath string) bool {
		if !strings.HasPrefix(importPath, "go_wp/internal/module/") {
			return false
		}
		return strings.Contains(importPath, "/model") || strings.Contains(importPath, "/dto")
	})
	if err != nil {
		t.Fatalf("扫描 internal/routers 失败：%v", err)
	}
	var offenders []string
	for _, hit := range hits {
		file := strings.TrimSpace(strings.SplitN(hit, "->", 2)[0])
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		offenders = append(offenders, hit)
	}
	if len(offenders) > 0 {
		t.Fatalf("组合根不得直接依赖模块 model 或 dto，实际：\n  %s",
			strings.Join(offenders, "\n  "))
	}
}
