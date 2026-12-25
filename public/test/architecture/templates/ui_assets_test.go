package templates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 声明式微控件（T54-B）：四个属性各自一个脚本，必须经公共入口加载且排在扫描入口之前，
// 产物必须真实存在 —— 只登记脚本却没构建，会在运行期静默 404，属性全部失效。
func TestUIMicroControlsLoaded(t *testing.T) {
	bundlePath := filepath.Join("..", "..", "internal/templates/static/js/ui/admin-ui.bundle.min.js")
	info, err := os.Stat(bundlePath)
	if err != nil || info.Size() == 0 {
		t.Fatal("admin-ui bundle 未生成或为空")
	}
	entry := string([]byte(layeredTemplateSource(t, "partials/ui_scripts.html")))
	if !strings.Contains(entry, "/static/js/ui/admin-ui.bundle.min.js") {
		t.Fatal("入口未加载 admin-ui bundle")
	}
	bundle, err := os.ReadFile(bundlePath)
	if err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{"dirty-guard", "data-toggle-target", "data-check-count", "data-copy"} {
		if !strings.Contains(string(bundle), marker) {
			t.Errorf("bundle 缺少微控件实现 %q", marker)
		}
	}
}
