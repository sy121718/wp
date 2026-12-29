package workbenchhttp

import (
	json "go_wp/pkg/jsonx"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// TestEditorBridgeInsertTargetIsVisibleSlide 守「空屏能插进组件」的桥接侧约定。
//
// 用户报「轮播里加了一屏，找不到插入组件的地方，点插入也没反应」。根因之一是
// 「+ 插入组件」浮标的目标是整个轮播（不是 core.container），父窗口据此把组件
// 插到轮播外面。修法在桥接层：选中轮播时把目标改写成当前可见那一屏里的节点。
func TestEditorBridgeInsertTargetIsVisibleSlide(t *testing.T) {
	src := editorBridgeAuthorSource(t)
	for _, want := range []string{
		"function visibleSlideOwner(",
		"visibleSlideOwner(el)",
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("桥接源码缺少 %q：空屏插入链路又断了", want)
		}
	}
	// 浮标的目标必须经过 visibleSlideOwner 改写，不能直接用选中节点 id。
	at := strings.Index(src, "insertBtn.setAttribute('data-target-id'")
	if at < 0 {
		t.Fatal("找不到浮标设置 data-target-id 的位置")
	}
	end := strings.Index(src[at:], ");")
	if end < 0 {
		t.Fatal("浮标目标赋值缺少结束符")
	}
	seg := src[at : at+end]
	if !strings.Contains(seg, "visibleSlideOwner(el)") {
		t.Fatalf("浮标目标没有走 visibleSlideOwner：选中轮播时组件仍会插到轮播外面\n%s", seg)
	}
}

// insertHarness 是一份最小轮播画布：两屏，第二屏在滚动视口之外。
var insertHarness = `<!doctype html><html><head><meta charset="utf-8"><style>
html,body{margin:0;padding:0;font:14px system-ui;}
.wrap{width:400px}
.viewport{overflow-x:auto;overflow-y:hidden;display:block}
.track{display:flex;width:100%}
.sky-slide{flex:0 0 100%;min-width:0}
.box{height:80px;background:#ddd}
</style></head><body>
<div class="sky-slider" data-sky-id="slider">
  <div class="sky-slider-viewport viewport" data-viewport="1">
    <div class="sky-slider-track track" data-track="1">
      <div class="sky-slide"><div class="box" data-sky-id="slide-a">A</div></div>
      <div class="sky-slide"><div class="box" data-sky-id="slide-b">B</div></div>
    </div>
  </div>
</div>
<pre id="out"></pre>` + editorBridgeScriptTag(editorBridgeScriptFor(func(_, fallback string) string { return fallback })) + `<script>
(function () {
  var out = [];
  function pick() {
    var btn = document.querySelector(".wb-bridge-insert");
    var vp = document.querySelector("[data-viewport]");
    return { target: btn ? btn.getAttribute("data-target-id") : null, scrollLeft: vp ? vp.scrollLeft : -1 };
  }
  var token = "test-token";
  window.addEventListener("message", function (e) {
    var d = e.data;
    if (d && d.type === "wb-bridge-hello") {
      window.postMessage({ wb: "editor-bridge", v: 1, token: token, type: "wb-bridge-init" }, "*");
    }
  });
  window.postMessage({ wb: "editor-bridge", v: 1, token: token, type: "wb-bridge-init" }, "*");
  function mark(id) { window.postMessage({ wb: "editor-bridge", v: 1, token: token, type: "wb-mark-selected", id: id }, "*"); }
  function step(n) {
    if (n === 0) { mark("slider"); }
    if (n === 1) { out.push(pick()); mark("slide-b"); }
    if (n === 2) {
      out.push(pick());
      document.getElementById("out").textContent = JSON.stringify(out);
      return;
    }
    setTimeout(function () { step(n + 1); }, 250);
  }
  setTimeout(function () { step(0); }, 300);
})();
</script></body></html>`

type insertSample struct {
	Target     string  `json:"target"`
	ScrollLeft float64 `json:"scrollLeft"`
}

func TestEditorBridgeInsertTargetAndRevealInBrowser(t *testing.T) {
	chrome, err := exec.LookPath("google-chrome")
	if err != nil {
		chromium, err2 := exec.LookPath("chromium")
		if err2 != nil {
			t.Skip("没有 Chromium：跳过空屏插入的浏览器验证")
		}
		chrome = chromium
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(insertHarness))
	}))
	defer server.Close()

	out, err := exec.Command(chrome, "--headless=new", "--disable-gpu", "--no-sandbox",
		"--window-size=900,600", "--virtual-time-budget=8000", "--dump-dom", server.URL).Output()
	if err != nil {
		t.Fatalf("Chromium 执行失败: %v", err)
	}
	m := regexp.MustCompile(`<pre[^>]*id="out"[^>]*>([\s\S]*?)</pre>`).FindStringSubmatch(string(out))
	if m == nil {
		t.Fatalf("页面没有输出容器：\n%s", string(out))
	}
	var got []insertSample
	if err := json.Unmarshal([]byte(html.UnescapeString(strings.TrimSpace(m[1]))), &got); err != nil {
		t.Fatalf("解析浏览器输出失败: %v\n%s", err, m[1])
	}
	if len(got) != 2 {
		t.Fatalf("只量到 %d 条采样：%+v", len(got), got)
	}
	t.Logf("选中轮播 → 插入目标=%q；选中屏外第二屏 → 插入目标=%q scrollLeft=%.0f", got[0].Target, got[1].Target, got[1].ScrollLeft)

	if got[0].Target != "slide-a" {
		t.Errorf("选中轮播时插入目标应改写成可见屏内的节点（slide-a），实际 %q", got[0].Target)
	}
	if got[1].ScrollLeft != 0 {
		t.Errorf("普通选中不应滚动轮播：scrollLeft=%v", got[1].ScrollLeft)
	}
	if got[1].Target != "slide-b" {
		t.Errorf("选中第二屏后插入目标应是 slide-b，实际 %q", got[1].Target)
	}
}
