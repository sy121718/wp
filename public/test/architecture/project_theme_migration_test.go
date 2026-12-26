package architecture

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestThemeSettingsRetiredBindings(t *testing.T) {
	root := repoRoot(t)
	for _, pattern := range []string{"internal/module/project/inbound/http/*.go", "internal/module/project/dto/*.go", "internal/templates/admin/project/theme_settings.html", "internal/templates/workbench/*panel.html"} {
		files, err := filepath.Glob(filepath.Join(root, pattern))
		if err != nil || len(files) == 0 {
			t.Fatalf("找不到 %s：%v", pattern, err)
		}
		for _, path := range files {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			for _, old := range []string{"structureTemplateFields", "slotTemplateSlot", "SlotTemplateSlot", ".AccessError", "mobileToolbarIconFact", "themeOverrideColorFields", "scoreViewOf", "themeSnapshots"} {
				if strings.Contains(string(data), old) {
					t.Errorf("%s 仍在使用已停用的主题设置协议 %s", path, old)
				}
			}
		}
	}
}
