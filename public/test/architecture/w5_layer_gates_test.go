package architecture

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// allowedTemplateImportServices 是存量放行基线：8 个 service 已全部迁出模板渲染到各模块 render 子包，
// 现在为空；任何 service 再直接 import internal/templates 都会被门禁拦下。
var allowedTemplateImportServices = map[string]bool{}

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
		if !strings.Contains(string(raw), `"go_wp/internal/templates"`) {
			continue
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if !allowedTemplateImportServices[rel] {
			t.Errorf("service 直接 import internal/templates 的存量基线不允许新增：%s", rel)
		}
	}
}
