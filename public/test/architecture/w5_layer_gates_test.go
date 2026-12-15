package architecture

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// allowedTemplateImportServices 是 W5-02 门禁锁定的存量基线（只减不增）：
// service 直接 import internal/templates 的 8 个模块，后续迁移经 pkg/view 窄端口收回。
var allowedTemplateImportServices = map[string]bool{
	"internal/module/mail/service/mail_tracking.go":              true,
	"internal/module/mail/service/mail_send.go":                  true,
	"internal/module/mail/service/template_compile.go":           true,
	"internal/module/mail/service/mail_account.go":               true,
	"internal/module/mail/service/mail_template_product_card.go": true,
	"internal/module/media/service/media_export_text.go":         true,
	"internal/module/navigation/service/navigation.go":           true,
	"internal/module/workbench/service/workbench.go":             true,
}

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
