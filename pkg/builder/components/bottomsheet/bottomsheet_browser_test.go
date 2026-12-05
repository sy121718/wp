package bottomsheet

import (
	"os"
	"os/exec"
	"testing"
)

// TestBottomSheetBrowser 在具备 Chromium 的环境验证原生 <dialog> 的打开与关闭闭环。
func TestBottomSheetBrowser(t *testing.T) {
	required := os.Getenv("GOWP_EDITOR_BROWSER") == "1"
	skipOrFail := func(message string) {
		if required {
			t.Fatal(message)
		}
		t.Skip(message)
	}
	if _, err := exec.LookPath("node"); err != nil {
		skipOrFail("未安装 node，跳过底部弹出浏览器测试")
	}
	chrome := os.Getenv("GOWP_CHROME")
	if chrome == "" {
		chrome = "/usr/bin/google-chrome"
	}
	if _, err := os.Stat(chrome); err != nil {
		skipOrFail("未安装 Chromium，跳过底部弹出浏览器测试")
	}
	module := os.Getenv("GOWP_PUPPETEER_MODULE")
	if module == "" {
		module = "/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core"
	}
	if _, err := os.Stat(module); err != nil {
		skipOrFail("未安装 puppeteer-core，跳过底部弹出浏览器测试")
	}
	cmd := exec.CommandContext(t.Context(), "node", "--test", "bottomsheet_browser_test.cjs")
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	if err != nil {
		t.Fatalf("底部弹出浏览器闭环失败: %v", err)
	}
}
