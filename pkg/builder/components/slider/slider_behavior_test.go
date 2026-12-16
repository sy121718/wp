package slider_test

import (
	json "go_wp/pkg/jsonx"
	"html"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

func sliderBehaviorHarness(t *testing.T) string {
	t.Helper()
	site, err := os.ReadFile("../../../../internal/templates/static/js/enhance.js")
	if err != nil {
		t.Fatalf("读取站点 enhance.js: %v", err)
	}
	data, err := os.ReadFile("assets/enhance.js")
	if err != nil {
		t.Fatalf("读取 slider enhance.js: %v", err)
	}
	// 生产产物里站点增强源与组件内联脚本在同一作用域，共享控制器由前者提供。
	js := string(site) + "\n" + string(data)
	return `<!doctype html>
<style>
[data-viewport]{width:400px;overflow-x:auto;}
[data-track]{display:flex;width:max-content;}
.sky-slide{width:200px;min-width:200px;height:20px;}
#auto [data-viewport]{width:200px;}
</style>
<div id="multi" data-slider="multi" data-loop="1" tabindex="0">
  <div data-viewport><div data-track>
    <div class="sky-slide">1</div><div class="sky-slide">2</div>
    <div class="sky-slide">3</div><div class="sky-slide">4</div>
  </div></div>
  <button data-prev>prev</button><button data-next>next</button>
  <a class="sky-slider-dot" href="#1">1</a><a class="sky-slider-dot" href="#2">2</a>
  <a class="sky-slider-dot" href="#3">3</a><a class="sky-slider-dot" href="#4">4</a>
</div>
<div id="auto" data-slider="auto" data-autoplay="0.05" tabindex="0">
  <div data-viewport><div data-track>
    <div class="sky-slide">a</div><div class="sky-slide">b</div>
  </div></div>
</div>
<script>` + js + `
document.addEventListener("DOMContentLoaded", function () {
  document.querySelectorAll("[data-viewport]").forEach(function (vp) {
    vp.scrollTo = function (opts) { this.scrollLeft = opts.left; this.dispatchEvent(new Event("scroll")); };
  });
  initSliders();
  var multi = document.getElementById("multi");
  var auto = document.getElementById("auto");
  var mvp = multi.querySelector("[data-viewport]");
  var out = [];
  function sample(label) {
    var active = multi.querySelector(".sky-slider-dot.is-active");
    out.push({label: label, left: mvp.scrollLeft, active: active ? active.textContent : ""});
  }
  sample("start");
  multi.querySelector("[data-next]").click(); sample("next-1");
  multi.querySelector("[data-next]").click(); sample("next-2");
  multi.querySelector("[data-next]").click(); sample("next-wrap");
  multi.querySelector("[data-prev]").click(); sample("prev-wrap");
  setTimeout(function () {
    var avp = auto.querySelector("[data-viewport]");
    var beforeFocus = avp.scrollLeft;
    auto.dispatchEvent(new FocusEvent("focusin", {bubbles:true}));
    setTimeout(function () {
      var paused = avp.scrollLeft;
      auto.dispatchEvent(new FocusEvent("focusout", {bubbles:true, relatedTarget: document.body}));
      setTimeout(function () {
        var resumed = avp.scrollLeft;
        out.push({label:"focus", beforeFocus:beforeFocus, paused:paused, resumed:resumed});
        var pre = document.createElement("pre"); pre.id="out"; pre.textContent=JSON.stringify(out); document.body.appendChild(pre);
      }, 120);
    }, 120);
  }, 20);
});</script>`
}

func TestSliderLoopMultiCardAndFocusAutoplay(t *testing.T) {
	chrome, err := exec.LookPath("google-chrome")
	if err != nil {
		chrome, err = exec.LookPath("chromium")
	}
	if err != nil {
		t.Skip("没有 Chromium：跳过轮播行为验证")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(sliderBehaviorHarness(t)))
	}))
	defer server.Close()
	out, err := exec.Command(chrome, "--headless=new", "--disable-gpu", "--no-sandbox", "--window-size=1000,900", "--virtual-time-budget=3000", "--dump-dom", server.URL).CombinedOutput()
	if err != nil {
		t.Fatalf("Chromium 执行失败: %v", err)
	}
	m := regexp.MustCompile("<pre[^>]*id=\"out\"[^>]*>([\\s\\S]*?)</pre>").FindStringSubmatch(string(out))
	if m == nil {
		t.Fatalf("页面没有输出行为采样：\n%s", string(out))
	}
	var got []struct {
		Label       string  `json:"label"`
		Left        float64 `json:"left"`
		Active      string  `json:"active"`
		BeforeFocus float64 `json:"beforeFocus"`
		Paused      float64 `json:"paused"`
		Resumed     float64 `json:"resumed"`
	}
	if err := json.Unmarshal([]byte(html.UnescapeString(strings.TrimSpace(m[1]))), &got); err != nil {
		t.Fatalf("解析行为采样失败: %v", err)
	}
	want := map[string]float64{"start": 0, "next-1": 200, "next-2": 400, "next-wrap": 0, "prev-wrap": 400}
	for _, sample := range got {
		if expected, ok := want[sample.Label]; ok && sample.Left != expected {
			t.Errorf("%s 物理起点=%v，预期=%v（多卡 loop 应在 total-perView=2 收敛并双向循环）", sample.Label, sample.Left, expected)
		}
		if sample.Label == "focus" {
			if sample.Paused != sample.BeforeFocus {
				t.Errorf("focusin 后 autoplay 未暂停：before=%v paused=%v", sample.BeforeFocus, sample.Paused)
			}
			if sample.Resumed == sample.Paused {
				t.Errorf("focusout 离开组件后 autoplay 未恢复：paused=%v resumed=%v", sample.Paused, sample.Resumed)
			}
		}
	}
}
