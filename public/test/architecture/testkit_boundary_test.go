package architecture

import (
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// TestProdDoesNotImportTestFramework 守死测试套件的边界：pkg/test 只服务测试，
// 生产代码（cmd / config / internal / pkg 的非 testkit 部分）不得打进发布二进制。
func TestProdDoesNotImportTestFramework(t *testing.T) {
	root := repoRoot(t)
	const target = "go_wp/pkg/test"

	// 只放行测试代码：testkit 自身、public/test 夹具，以及任意包里的 *_test.go。
	// 判据是「会不会进发布二进制」——`_test.go` 不参与构建，与 public/test 同性质。
	allowedPrefix := func(rel string) bool {
		return strings.HasPrefix(rel, "pkg/test/") || strings.HasPrefix(rel, "public/test/") || strings.HasSuffix(rel, "_test.go")
	}

	seen := 0
	var problems []string
	for _, dir := range []string{"cmd", "config", "internal", "pkg", "public"} {
		hits, err := scanImports(filepath.Join(root, dir), func(importPath string) bool {
			return importPath == target || strings.HasPrefix(importPath, target+"/")
		})
		if err != nil {
			t.Fatalf("扫描 %s 失败：%v", dir, err)
		}
		for _, hit := range hits {
			file, _, _ := strings.Cut(hit, " -> ")
			if allowedPrefix(filepath.ToSlash(file)) {
				seen++
				continue
			}
			problems = append(problems, hit)
		}
	}

	if seen == 0 {
		problems = append(problems, "没有任何测试夹具引入 go_wp/pkg/test —— 门禁形同虚设")
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		t.Fatalf("生产代码引入了测试套件（共 %d 处）—— pkg/test 只允许测试代码 import：\n  %s",
			len(problems), strings.Join(problems, "\n  "))
	}
}

// TestTestFrameworkDoesNotImportProductionApplication 守依赖方向：testkit 是通用夹具，
// 不得反向依赖业务模块、路由或 public/test 夹具（后者反过来 import 了它）。
func TestTestFrameworkDoesNotImportProductionApplication(t *testing.T) {
	root := repoRoot(t)

	forbidden := []string{
		"go_wp/internal/",
		"go_wp/public/",
	}

	hits, err := scanImports(filepath.Join(root, "pkg/test"), func(importPath string) bool {
		for _, prefix := range forbidden {
			if strings.HasPrefix(importPath, prefix) {
				return true
			}
		}
		return false
	})
	if err != nil {
		t.Fatalf("扫描 pkg/test 失败：%v", err)
	}
	if len(hits) > 0 {
		sort.Strings(hits)
		t.Fatalf("pkg/test 出现反向依赖（共 %d 处）：\n  %s", len(hits), strings.Join(hits, "\n  "))
	}
}
