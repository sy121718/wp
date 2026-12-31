package workbenchhttp

import (
	json "go_wp/pkg/jsonx"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"golang.org/x/net/html"

	"go_wp/internal/templates"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
)

// canvasEnhanceDriver 在画布文档里点一次图片轮播的右箭头，并观察自动播放是否被静默。
const canvasEnhanceDriver = `window.__msgs = [];
localStorage.setItem('canvas-consent', 'reject');
window.addEventListener("message", function (e) {
  var d = e.data;
  if (!d) return;
  if (d.type === "wb-bridge-hello") { window.postMessage({wb: "editor-bridge", v: 1, token: "test-token", type: "wb-bridge-init"}, "*"); return; }
  if (d.type === "wb-bridge-ready" || d.type === "wb-bridge-init") return;
  if (d.wb === "editor-bridge" && d.type === "wb-select") window.__msgs.push(d.id);
});
window.postMessage({wb: "editor-bridge", v: 1, token: "test-token", type: "wb-bridge-init"}, "*");
window.addEventListener("load", function () {
try {
  var root = document.querySelector("[data-imgcarousel]");
  var header = document.querySelector("[data-sky-header]");
  var out = { sticky: header.dataset.headerSticky, overlap: header.style.getPropertyValue("--sky-hdr-height"), autoplay: root.getAttribute("data-autoplay"), start: root.dataset.page };
  var startPage = root.dataset.page;
  var waited = 0;
  root.querySelector("[data-next]").click();
  out.instant = root.querySelector('.sky-ifc-viewport').scrollLeft > 0;
  // 翻页断言是「点了会前进」，不是「900ms 内必须前进」：并行跑时合成帧会被挤压，
  // 固定等待会把慢机器判成功能回归。这里轮询到页面变化或 3s 上限，再等 2.6s 看自动播放。
  (function poll() {
    var now = root.dataset.page;
    if (now !== startPage || waited >= 3000) {
      out.afterClick = now;
      setTimeout(function () {
        out.afterWait = root.dataset.page;
        out.sel = window.__msgs.slice();
        var banner = document.querySelector('[data-cookie-banner]');
        if (banner) {
          // 切到沉浸预览，让点击到达组件本身。旧同意记录不应隐藏组件，点击也不能改写记录。
          window.dispatchEvent(new MessageEvent('message', {source:window, origin:location.origin,
            data:{wb:'editor-bridge',v:1,token:'test-token',type:'wb-editor-state',nodes:[],preview:true}}));
          var accept = banner.querySelector('[data-cookie-choice="accept"]');
          var clicked = false;
          accept.addEventListener('click', function(){ clicked = true; });
          accept.click();
          out.cookieSafe = clicked && document.documentElement.hasAttribute('data-wb-preview') && banner.isConnected && localStorage.getItem('canvas-consent') === 'reject';
        }
        document.getElementById("out").textContent = JSON.stringify(out);
      }, 2600);
      return;
    }
    waited += 100;
    setTimeout(poll, 100);
  })();
} catch (err) {
  document.getElementById("out").textContent = "ERR:" + (err && err.message ? err.message : String(err));
}
});`

// canvasEnhanceHarness 编译一份带站点增强脚本的画布产物，并按真实顺序注入桥接与驱动。
//
// 与 fieldBrowserHarness 的差别只有一处：多传 builder.WithEnhanceSource(enhance.js)。
// 没有它，产物里根本没有 initImageCarousels —— 那样测的就不是「画布内箭头能不能用」。
func canvasEnhanceHarness(t *testing.T, doc, driver string) string {
	t.Helper()
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	enhance, err := templates.StaticJS("enhance.js")
	if err != nil {
		t.Fatalf("读取 enhance.js 失败: %v", err)
	}
	page, err := builder.ParsePage([]byte(doc))
	if err != nil {
		t.Fatalf("解析草稿失败: %v", err)
	}
	blocks := globalrefPolishBlocks{"header": {{ID: "brand", Type: "core.text", Props: json.RawMessage(`{"text":"站点名称"}`)}}}
	compiled, err := builder.Compile(page, builder.WithComponentSet(set), builder.WithEnhanceSource(enhance),
		builder.WithCompileMode(builder.CompileModePreview), builder.WithCanvasSlotFrames(), builder.WithBlockResolver(blocks),
		builder.WithStructureSlots(builder.StructureSlot{Slot: builder.SlotHeader, BlockID: "header", Header: &core.HeaderBehavior{StickyMode: "smart", Overlap: true}}))
	if err != nil {
		t.Fatalf("编译草稿失败: %v", err)
	}
	rendered, err := builder.RenderDocument(compiled)
	if err != nil {
		t.Fatalf("渲染草稿失败: %v", err)
	}
	bridge := editorBridgeScriptTag(editorBridgeScriptFor(func(_, fallback string) string { return fallback }))
	inject := "<pre id=\"out\"></pre>" + bridge + "<script>" + driver + "</script>"
	idx := strings.LastIndex(rendered, "</body>")
	if idx < 0 {
		t.Fatalf("渲染产物没有 </body>：%s", rendered)
	}
	return rendered[:idx] + inject + rendered[idx:]
}

// TestCanvasEnhanceCarouselArrowInBrowser 守「画布里的轮播箭头真的能翻页」。
//
// 覆盖两个真实缺陷：
//  1. 桥接的 document click 监听在 capture 阶段就 preventDefault + stopPropagation，
//     组件自己的 click 永远收不到 —— 箭头点了没反应。修法是对交互控件放行（CANVAS_INTERACTIVE）。
//  2. 自动播放会在作者编辑时自己翻页。画布内剥掉 data-autoplay，发布态原样保留。
//
// 用 core.imagecarousel 而不是 core.slider：两者的箭头都走 data-next、增强脚本都由
// 同一套 runSiteEnhancements 初始化，而图片轮播的翻页状态落在 data-page 上，
// 不依赖平滑滚动的渲染帧 —— 无头环境里判据更硬。
// dumpCanvasDOM 取页面 DOM：全量并行跑时 Chromium 偶尔因资源竞争起不来，
// 只在执行失败时重试一次；断言失败不重试，真实回归仍然会红。
func dumpCanvasDOM(chrome, url string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		out, err := exec.Command(chrome, "--headless=new", "--disable-gpu", "--no-sandbox",
			"--virtual-time-budget=8000", "--dump-dom", url).Output()
		if err == nil {
			return out, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

func TestCanvasEnhanceCarouselArrowInBrowser(t *testing.T) {
	chrome, err := exec.LookPath("google-chrome")
	if err != nil {
		if chromium, err2 := exec.LookPath("chromium"); err2 == nil {
			chrome = chromium
		} else {
			t.Skip("没有 Chromium：跳过画布增强脚本的浏览器验证")
		}
	}
	// 幻灯片走同源内联图：外链图片在并行跑时可能晚于断言才加载完成，回排会把 scrollLeft 打回 0，
	// 让「等待期间不自动播放」这条断言变成网络抖动检测器。
	// handler 在服务端 goroutine 里读、测试主 goroutine 写，必须走原子指针，否则 -race 判竞态。
	var harness atomic.Pointer[string]
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".svg") {
			w.Header().Set("Content-Type", "image/svg+xml")
			_, _ = w.Write([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1600 900" width="1600" height="900"><rect width="1600" height="900" fill="#d8d8d8"/></svg>`))
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		doc := harness.Load()
		if doc == nil {
			http.Error(w, "harness 未就绪", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(*doc))
	}))
	defer server.Close()
	base := server.URL
	doc := `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"consent","type":"core.cookiebanner","props":{"text":"Cookie","persist":true,"storageKey":"canvas-consent","acceptText":"同意"}},{"id":"imgcT","type":"core.imagecarousel","props":{"items":[{"url":"` + base + `/slide-1.svg","alt":"一","title":"第一张"},{"url":"` + base + `/slide-2.svg","alt":"二","title":"第二张"},{"url":"` + base + `/slide-3.svg","alt":"三","title":"第三张"}],"perView":{"desktop":1},"effect":"slide","slidesToScroll":1,"autoplay":1,"showArrows":true,"showDots":true,"gap":"16px"}}]}`
	harnessDoc := canvasEnhanceHarness(t, doc, canvasEnhanceDriver)
	harness.Store(&harnessDoc)
	// 固定幻灯片宽度：无头环境里图片解码可能晚于脚本初始化，宽度算成 0 时点击后的落位与
	// 滚动同步都会把页序号判回 0。断言的是「箭头能翻页」，不该由解码时序决定。
	patched := strings.Replace(harnessDoc, "</head>",
		`<style>[data-imgcarousel] .sky-ifc-slide{flex:0 0 720px;width:720px}</style></head>`, 1)
	harness.Store(&patched)

	out, err := dumpCanvasDOM(chrome, server.URL)
	if err != nil {
		t.Fatalf("Chromium 执行失败: %v", err)
	}
	m := regexp.MustCompile(`<pre[^>]*id="out"[^>]*>([\s\S]*?)</pre>`).FindStringSubmatch(string(out))
	if m == nil {
		t.Fatalf("页面没有输出容器：\n%s", string(out))
	}
	payload := html.UnescapeString(strings.TrimSpace(m[1]))
	if strings.HasPrefix(payload, "ERR:") {
		t.Fatalf("驱动脚本报错: %s", payload)
	}

	var got struct {
		Instant    bool     `json:"instant"`
		Sticky     string   `json:"sticky"`
		Overlap    string   `json:"overlap"`
		CookieSafe bool     `json:"cookieSafe"`
		Autoplay   *string  `json:"autoplay"`
		Start      string   `json:"start"`
		AfterClick string   `json:"afterClick"`
		AfterWait  string   `json:"afterWait"`
		Sel        []string `json:"sel"`
	}
	if err := json.Unmarshal([]byte(payload), &got); err != nil {
		t.Fatalf("解析浏览器输出失败: %v\n%s", err, payload)
	}

	if !got.Instant || !got.CookieSafe || got.Sticky != "stick" || got.Overlap == "" {
		t.Errorf("画布须立即翻页、保护 Cookie 选择、保留吸顶与页眉高度测量：%s", payload)
	}
	if got.Autoplay != nil {
		t.Errorf("画布内 data-autoplay 仍在（%q）：自动播放会打断编辑", *got.Autoplay)
	}
	if got.Start != "0" {
		t.Errorf("初始页=%q，预期 0", got.Start)
	}
	if got.AfterClick != "1" {
		t.Errorf("点右箭头后页=%q，预期 1（箭头没有翻页：capture 阶段被桥接吃掉了）", got.AfterClick)
	}
	if got.AfterWait != got.AfterClick {
		t.Errorf("等待期间页 %q → %q：画布内不该自动播放 | %s", got.AfterClick, got.AfterWait, payload)
	}
	if len(got.Sel) != 1 || got.Sel[0] != "imgcT" {
		t.Errorf("点箭头应上报选中 imgcT，实际 %v", got.Sel)
	}
}
