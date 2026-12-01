package infoboxcarousel_test

import (
	json "go_wp/pkg/jsonx"
	"html"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"go_wp/internal/templates"
	"go_wp/pkg/builder"
)

// infoBoxHarness 渲染一个四张卡的信息框轮播，并在三个相位（第 1/2/4 张）量箭头与圆点。
func infoBoxHarness(t *testing.T) string {
	t.Helper()
	set, err := templates.NewComponentSet("../../../../internal/templates/components")
	if err != nil {
		t.Fatalf("NewComponentSet: %v", err)
	}
	js, err := templates.StaticJS("enhance.js")
	if err != nil {
		t.Fatalf("StaticJS: %v", err)
	}
	doc := `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"ifc","type":"core.infoboxcarousel","props":{"items":[
		{"visualType":"number","iconText":"01.","title":"第一张"},
		{"visualType":"number","iconText":"02.","title":"第二张"},
		{"visualType":"number","iconText":"03.","title":"第三张"},
		{"visualType":"number","iconText":"04.","title":"第四张"}],"perView":1,"showArrows":true,"showDots":true}}]}`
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

	driver := `<style>.sky-slide{min-height:140px}</style>
<script>
document.addEventListener("DOMContentLoaded", function () {
  function rect(el) { var b = el.getBoundingClientRect(); return { l: b.left, r: b.right }; }
  var root = document.querySelector("[data-slider]");
  var vp = root.querySelector("[data-viewport]") || root;
  var slides = root.querySelectorAll(".sky-slide");
  var next = root.querySelector("[data-next]");
  var prev = root.querySelector("[data-prev]");
  var dots = root.querySelectorAll(".sky-slider-dot");
  vp.style.scrollBehavior = "auto";
  var out = [];
  var phases = [0, 1, 3];
  function activeDotIndex() {
    for (var d = 0; d < dots.length; d++) {
      if (dots[d].classList.contains("is-active")) { return d; }
    }
    return -1;
  }
  (function step(i) {
    if (i >= phases.length) {
      var pre = document.createElement("pre");
      pre.id = "out";
      pre.textContent = JSON.stringify(out);
      document.body.appendChild(pre);
      return;
    }
    var w = slides[0] ? slides[0].offsetWidth : 0;
    vp.scrollLeft = w * phases[i];
    // headless 里用脚本改 scrollLeft 不会稳定派发 scroll 事件（触摸/滚轮等真实滚动会），
    // 这里手动补一次，否则圆点同步逻辑根本不会被触发。
    vp.dispatchEvent(new Event("scroll"));
    var tries = 0;
    function checkDot() {
      var active = activeDotIndex();
      if (active === phases[i] || tries >= 40) {
        out.push({
          k: phases[i],
          slides: slides.length,
          dotCount: dots.length,
          activeDot: active,
          activeClass: dots[0] ? dots[0].className : "",
          secondClass: dots[1] ? dots[1].className : "",
          slideW: w,
          scrollLeft: vp.scrollLeft,
          next: rect(next),
          prev: rect(prev),
          root: rect(root)
        });
        step(i + 1);
        return;
      }
      tries++;
      setTimeout(checkDot, 50);
    }
    setTimeout(checkDot, 100);
  })(0);
});
</script>`
	i := strings.LastIndex(htmlDoc, "</body>")
	if i < 0 {
		t.Fatalf("产物没有 body 闭合标签")
	}
	return htmlDoc[:i] + driver + htmlDoc[i:]
}

type infoBoxSample struct {
	K           int     `json:"k"`
	Slides      int     `json:"slides"`
	DotCount    int     `json:"dotCount"`
	ActiveDot   int     `json:"activeDot"`
	ActiveClass string  `json:"activeClass"`
	SecondClass string  `json:"secondClass"`
	SlideW      float64 `json:"slideW"`
	ScrollLeft  float64 `json:"scrollLeft"`
	Next        struct {
		L float64 `json:"l"`
		R float64 `json:"r"`
	} `json:"next"`
	Prev struct {
		L float64 `json:"l"`
		R float64 `json:"r"`
	} `json:"prev"`
	Root struct {
		L float64 `json:"l"`
		R float64 `json:"r"`
	} `json:"root"`
}

// TestInfoBoxCarouselArrowsAndDotsStillWork 守结构改动没有破坏四张卡的切换：
// 箭头在三个相位都不随内容位移，圆点高亮跟着当前张走。
func TestInfoBoxCarouselArrowsAndDotsStillWork(t *testing.T) {
	chrome, err := exec.LookPath("google-chrome")
	if err != nil {
		chromium, err2 := exec.LookPath("chromium")
		if err2 != nil {
			t.Skip("没有 Chromium：跳过信息框轮播的浏览器验证")
		}
		chrome = chromium
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(infoBoxHarness(t)))
	}))
	defer server.Close()

	out, err := exec.Command(chrome, "--headless=new", "--disable-gpu", "--no-sandbox",
		"--window-size=1000,900", "--virtual-time-budget=10000", "--dump-dom", server.URL).Output()
	if err != nil {
		t.Fatalf("Chromium 执行失败: %v", err)
	}
	m := regexp.MustCompile(`<pre[^>]*id="out"[^>]*>([\s\S]*?)</pre>`).FindStringSubmatch(string(out))
	if m == nil {
		t.Fatalf("页面没有输出容器：\n%s", string(out))
	}
	var got []infoBoxSample
	if err := json.Unmarshal([]byte(html.UnescapeString(strings.TrimSpace(m[1]))), &got); err != nil {
		t.Fatalf("解析浏览器输出失败: %v\n%s", err, m[1])
	}
	if len(got) != 3 {
		t.Fatalf("只量到 %d 个相位（预期 3）：%+v", len(got), got)
	}
	for _, s := range got {
		if s.Slides != 4 || s.DotCount != 4 {
			t.Fatalf("四张卡的前提不成立：slides=%d dots=%d", s.Slides, s.DotCount)
		}
	}
	base := got[0]
	for _, s := range got[1:] {
		if s.ScrollLeft < 1 {
			t.Fatalf("第 %d 张没有滚动（scrollLeft=%v, slideW=%v, activeDot=%d）", s.K+1, s.ScrollLeft, s.SlideW, s.ActiveDot)
		}
		t.Logf("第 %d 张 next=[%.1f,%.1f] prev=[%.1f,%.1f] root=[%.1f,%.1f] activeDot=%d scrollLeft=%.0f slideW=%.0f dot0=%q dot1=%q",
			s.K+1, s.Next.L, s.Next.R, s.Prev.L, s.Prev.R, s.Root.L, s.Root.R, s.ActiveDot, s.ScrollLeft, s.SlideW, s.ActiveClass, s.SecondClass)
		if d := s.Next.L - base.Next.L; d > 1.5 || d < -1.5 {
			t.Errorf("第 %d 张的右箭头随内容位移了 %.1fpx", s.K+1, d)
		}
		if d := s.Prev.L - base.Prev.L; d > 1.5 || d < -1.5 {
			t.Errorf("第 %d 张的左箭头随内容位移了 %.1fpx", s.K+1, d)
		}
		if s.Next.L <= 0 || s.Prev.R >= s.Root.R {
			t.Errorf("第 %d 张的箭头跑出容器：next.L=%v prev.R=%v root.R=%v", s.K+1, s.Next.L, s.Prev.R, s.Root.R)
		}
		if s.ActiveDot != s.K {
			t.Errorf("第 %d 张的圆点高亮错了：activeDot=%d", s.K+1, s.ActiveDot)
		}
	}
}
