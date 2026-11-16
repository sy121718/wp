package architecture

import (
	"path/filepath"
	"strings"
	"testing"
)

// routers 是装配层：跨模块的请求 / 响应形状必须经各模块 contract 重导出，
// 装配层直接依赖别人的 dto，模块改形状时装配层跟着编译失败——接口归属就漂到装配层了。
func TestRouterLayerUsesContractsNotModuleDTO(t *testing.T) {
	root := repoRoot(t)
	hits, err := scanImports(filepath.Join(root, "internal", "routers"), func(importPath string) bool {
		return strings.HasPrefix(importPath, "go_wp/internal/module/") &&
			strings.Contains(importPath, "/dto")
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
		t.Fatalf("装配层直接依赖模块 dto（应改用该模块 contract 重导出的形状）：\n  %s",
			strings.Join(offenders, "\n  "))
	}
}
