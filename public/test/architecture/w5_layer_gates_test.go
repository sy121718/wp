package architecture

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// serviceRenderImportRe 匹配模块内 render 子包的直接 import：service 必须依赖自己声明的渲染端口接口，
// 由组合根注入 render 实现，不能绕过端口直接把展示层包当依赖。
var serviceRenderImportRe = regexp.MustCompile(`"go_wp/internal/module/[^"]+/render"`)

func TestServiceMustNotNewlyImportTemplates(t *testing.T) {
	root := repoRoot(t)
	matches, err := filepath.Glob(filepath.Join(root, "internal/module/*/service/*.go"))
	if err != nil {
		t.Fatalf("glob: %v", err)
	}
	for _, path := range matches {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		content := string(raw)
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if strings.Contains(content, `"go_wp/internal/templates"`) {
			t.Errorf("service 不得直接 import internal/templates：%s", rel)
		}
		if serviceRenderImportRe.MatchString(content) {
			t.Errorf("service 不得直接 import 模块 render 子包（应声明渲染端口接口、由组合根注入实现）：%s", rel)
		}
	}
}
