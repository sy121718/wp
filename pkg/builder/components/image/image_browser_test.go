package image_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	pipeline "go_wp/internal/builder/publish"
	"go_wp/internal/templates"
	"go_wp/pkg/builder"
)

func imageMotionFixture(t *testing.T, dir string) {
	t.Helper()
	doc, err := builder.ParsePage([]byte(`{"settings":{"layout":{"mode":"full"}},"root":[
		{"id":"bare","type":"core.image","props":{"src":"https://fixture.test/photo.svg","advanced":{"width":"100%","height":"170px","interaction":{"hoverEffect":"img-zoom-out"}}}},
		{"id":"framed","type":"core.image","props":{"src":{"desktop":"https://fixture.test/photo.svg","tablet":"https://fixture.test/tablet.svg"},"clickAction":"lightbox","caption":"山坡上的陶窑","advanced":{"width":"100%","height":"220px","interaction":{"hoverEffect":"img-zoom"}}}},
		{"id":"scaled","type":"core.image","props":{"src":"https://fixture.test/photo.svg","hover":{"scale":"1.1"},"advanced":{"width":"100%","height":"170px"}}}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	opts := append(pipeline.ClientAssetOptions(), builder.WithComponentSet(set), builder.WithCompileMode(builder.CompileModePublish))
	result, err := builder.Compile(doc, opts...)
	if err != nil {
		t.Fatal(err)
	}
	html, err := builder.RenderDocument(result)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "motion.html"), []byte(html), 0600); err != nil {
		t.Fatal(err)
	}
}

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
	dir := t.TempDir()
	imageMotionFixture(t, dir)
	cmd := exec.Command(node, "--test", "image_browser_test.cjs")
	env := append(os.Environ(), "GOWP_CHROME="+chrome, "GOWP_IMAGE_BROWSER_OUTPUT="+dir)
	// Linux 无头模式可能没有悬停能力。使用隔离显示器验证真实的鼠标样式。
	if xvfb, err := exec.LookPath("xvfb-run"); err == nil {
		cmd = exec.Command(xvfb, "-a", node, "--test", "image_browser_test.cjs")
		env = append(env, "GOWP_IMAGE_DISPLAY=1")
	}
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	if err != nil {
		t.Fatalf("真实 image 产物三端 Chromium 回归失败: %v", err)
	}
}
