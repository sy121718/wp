package image

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestImageCompiledBrowser 将真实发布产物的三端浏览器回归接入默认组件测试。
func TestImageCompiledBrowser(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("未安装 Node.js 浏览器测试运行时")
	}
	chrome := os.Getenv("GOWP_CHROME")
	if chrome == "" {
		chrome, err = exec.LookPath("google-chrome")
		if err != nil {
			t.Skip("未安装独立 Chromium")
		}
	}
	probe := exec.Command(node, "-e", `const os=require("node:os"), path=require("node:path"); require(process.env.GOWP_PUPPETEER_MODULE || require.resolve("puppeteer-core", {paths:[process.cwd(),path.join(os.homedir(),".dsh/profiles/desktop")]}));`)
	if out, err := probe.CombinedOutput(); err != nil {
		t.Skipf("未安装 Chromium 驱动: %s", out)
	}
	cmd := exec.Command(node, "--test", "image_browser_test.cjs")
	cmd.Env = append(os.Environ(), "GOWP_CHROME="+chrome, "GOWP_IMAGE_BROWSER_OUTPUT="+filepath.Join(t.TempDir(), "screenshots"))
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	if err != nil {
		t.Fatalf("真实 image 产物三端 Chromium 回归失败: %v", err)
	}
}
