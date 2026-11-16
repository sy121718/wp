package architecture

import (
	"path/filepath"
	"strings"
	"testing"
)

// routers 是装配层：它只做两件事——装平台基础、按清单调用各模块的装配入口。
// 因此它对业务模块只允许两种依赖：模块的 contract（接口与不可变形状）与
// inbound/http（那个模块自己的装配入口 Assemble）。
//
// 一旦装配层 import 了别人的 dto / service / model，跨模块接线细节就回流到装配层，
// 模块边界漂移，加一个模块又要改总路由。
func TestRouterLayerOnlyImportsContractsAndAssembleEntries(t *testing.T) {
	root := repoRoot(t)
	hits, err := scanImports(filepath.Join(root, "internal", "routers"), func(importPath string) bool {
		if !strings.HasPrefix(importPath, "go_wp/internal/module/") {
			return false
		}
		return !strings.HasSuffix(importPath, "/contract") &&
			!strings.HasSuffix(importPath, "/inbound/http")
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
		t.Fatalf("装配层只能依赖模块 contract 与 inbound/http 装配入口，实际：\n  %s",
			strings.Join(offenders, "\n  "))
	}
}