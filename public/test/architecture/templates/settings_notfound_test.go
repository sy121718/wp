package templates

import (
	"os"
	"strings"
	"testing"
)

func TestAdminSettingsHasNotFoundHTMLEditor(t *testing.T) {
	src, err := os.ReadFile("admin/project/settings.html")
	if err != nil {
		t.Fatalf("读取模板失败: %v", err)
	}
	body := string(src)
	for _, want := range []string{
		`name="notFoundHtml"`,
		`{{.NotFoundHTML}}`,
		`maxlength="32768"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("站点设置页缺少 %q", want)
		}
	}
}
