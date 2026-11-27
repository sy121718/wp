package infoboxcarousel_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"go_wp/internal/templates"
	"go_wp/pkg/builder"
)

// infoBoxShot 渲染信息框轮播并起一个只服务这一页的服务器（截图用）。
func infoBoxShot(t *testing.T, props string) string {
	t.Helper()
	set, err := templates.NewComponentSet("../../../../internal/templates/components")
	if err != nil {
		t.Fatalf("NewComponentSet: %v", err)
	}
	js, err := templates.StaticJS("enhance.js")
	if err != nil {
		t.Fatalf("StaticJS: %v", err)
	}
	tail := ""
	if strings.TrimSpace(props) != "" {
		tail = "," + props
	}
	doc := `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"ifc","type":"core.infoboxcarousel","props":{"items":[
		{"visualType":"number","iconText":"01.","title":"全程陪跑","subtitle":"服务流程","content":"从需求梳理到上线复盘，每个环节都有专人对接。","buttonText":"了解详情","link":"/about"},
		{"visualType":"icon","image":"https://example.com/icon.png","title":"快速交付","subtitle":"交付节奏","content":"标准模板加组件化拼装，常规页面按天交付。"},
		{"visualType":"number","iconText":"03.","title":"随手可改","subtitle":"编辑体验","content":"画布上直接改文字，改完即发布。"}
	],"perView":1,"showArrows":true,"showDots":true` + tail + `}}]}`
	page, err := builder.ParsePage([]byte(doc))
	if err != nil {
		t.Fatalf("ParsePage: %v", err)
	}
	cp, err := builder.Compile(page, builder.WithComponentSet(set), builder.WithEnhanceSource(js))
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	htmlDoc, err := builder.RenderDocument(cp)
	if err != nil {
		t.Fatalf("RenderDocument: %v", err)
	}
	i := strings.LastIndex(htmlDoc, "</body>")
	if i < 0 {
		t.Fatalf("产物没有 body 闭合标签")
	}
	return htmlDoc[:i] + `<style>*{transition:none!important;animation:none!important}body{margin:72px 96px;background:#f3f4f6}</style>` + htmlDoc[i:]
}

func chromeBin(t *testing.T) string {
	t.Helper()
	if p, err := exec.LookPath("google-chrome"); err == nil {
		return p
	}
	if p, err := exec.LookPath("chromium"); err == nil {
		return p
	}
	t.Skip("没有 Chromium：跳过截图")
	return ""
}

// TestInfoBoxCarouselScreenshots 生成两组截图：默认档与夸张配置（outside + ghost + bar + 自定义色）。
func TestInfoBoxCarouselScreenshots(t *testing.T) {
	chrome := chromeBin(t)
	dir := "/tmp/ifc-shots"
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("创建截图目录: %v", err)
	}
	cases := []struct {
		name  string
		props string
	}{
		{"ifc-default", ""},
		{"ifc-loud", `"arrowPosition":"outside","arrowStyle":"ghost","arrowSize":64,"arrowColor":"#f59e0b","arrowRadius":0,"dotStyle":"bar","dotSize":14,"dotGap":20,"dotColor":"rgba(0,0,0,0.3)","dotActiveColor":"#2563eb"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			page := infoBoxShot(t, c.props)
			file := filepath.Join(dir, c.name+".png")
			cmd := exec.Command(chrome, "--headless=new", "--disable-gpu", "--no-sandbox",
				"--window-size=1000,760", "--virtual-time-budget=6000",
				"--screenshot="+file, "data:text/html;charset=utf-8,"+urlEncode(page))
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("Chromium 截图失败: %v\n%s", err, out)
			}
			if st, err := os.Stat(file); err != nil || st.Size() == 0 {
				t.Fatalf("截图没有生成: %v", err)
			}
			t.Logf("截图: %s", file)
		})
	}
}

// urlEncode 只做 data URL 需要的最小转义（页面体积不大，用 %23 换掉 # 即可）。
func urlEncode(s string) string {
	return strings.NewReplacer("%", "%25", "#", "%23", "\n", "%0A", "?", "%3F").Replace(s)
}
