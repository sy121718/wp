package gallery

import (
	"os"
	"os/exec"
	"testing"
)

// TestGalleryLightboxBrowser 在具备 Chromium 的环境默认验证真实焦点与滚动闭环。
func TestGalleryLightboxBrowser(t *testing.T) {
	required := os.Getenv("GOWP_EDITOR_BROWSER") == "1"
	if _, err := exec.LookPath("node"); err != nil {
		if required {
			t.Fatal(err)
		}
		t.Skip("未安装 node，跳过 Chromium 灯箱测试")
	}
	chrome := os.Getenv("GOWP_CHROME")
	if chrome == "" {
		chrome = "/usr/bin/google-chrome"
	}
	if _, err := os.Stat(chrome); err != nil {
		if required {
			t.Fatal(err)
		}
		t.Skip("未安装 Chromium，跳过灯箱测试")
	}
	module := os.Getenv("GOWP_PUPPETEER_MODULE")
	if module == "" {
		module = "/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core"
	}
	if _, err := os.Stat(module); err != nil {
		if required {
			t.Fatal(err)
		}
		t.Skip("未安装 puppeteer-core，跳过灯箱测试")
	}
	cmd := exec.CommandContext(t.Context(), "node", "--test", "gallery_lightbox_browser_test.cjs")
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	if err != nil {
		t.Fatalf("Chromium 灯箱闭环失败: %v", err)
	}
}
