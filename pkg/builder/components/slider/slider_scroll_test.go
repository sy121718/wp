package slider_test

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

// sliderHarness 是一份含三个轮播实例的页面：
//
//	s1 默认样式；s2 ghost + outside + 56px + 短横线圆点；s3 square + 16px 圆点 + 自定义色。
//
// 每个实例在「未滚动」与「滚到第 2 屏」两个相位各量一次矩形与计算样式。
func sliderHarness(t *testing.T) string {
	t.Helper()
	set, err := templates.NewComponentSet("../../../../internal/templates/components")
	if err != nil {
		t.Fatalf("NewComponentSet: %v", err)
	}
	js, err := templates.StaticJS("enhance.js")
	if err != nil {
		t.Fatalf("StaticJS: %v", err)
	}
	doc := `{"settings":{"layout":{"mode":"full"}},"root":[
		{"id":"s1","type":"core.slider","props":{"perView":{"desktop":1},"showArrows":true,"showDots":true},"children":[
			{"id":"s1a","type":"core.heading","props":{"text":"A1"}},
			{"id":"s1b","type":"core.heading","props":{"text":"A2"}},
			{"id":"s1c","type":"core.heading","props":{"text":"A3"}}]},
		{"id":"s2","type":"core.slider","props":{"perView":{"desktop":1},"showArrows":true,"showDots":true,"arrowStyle":"ghost","arrowPosition":"outside","arrowSize":56,"dotStyle":"bar","dotSize":12,"dotGap":14},"children":[
			{"id":"s2a","type":"core.heading","props":{"text":"B1"}},
			{"id":"s2b","type":"core.heading","props":{"text":"B2"}},
			{"id":"s2c","type":"core.heading","props":{"text":"B3"}}]},
		{"id":"s3","type":"core.slider","props":{"perView":{"desktop":1},"showArrows":true,"showDots":true,"arrowStyle":"square","dotSize":16,"dotColor":"#ff0000","dotActiveColor":"#00ff00"},"children":[
			{"id":"s3a","type":"core.heading","props":{"text":"C1"}},
			{"id":"s3b","type":"core.heading","props":{"text":"C2"}},
			{"id":"s3c","type":"core.heading","props":{"text":"C3"}}]}]}`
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

	driver := `<style>.sky-slide{min-height:120px}</style>
<script>
document.addEventListener("DOMContentLoaded", function () {
  function rect(el) { var b = el.getBoundingClientRect(); return { l: b.left, t: b.top, r: b.right, b: b.bottom }; }
  function size(el) { var b = el.getBoundingClientRect(); return { w: b.width, h: b.height }; }
  function one(root, phase, k) {
    var vp = root.querySelector("[data-viewport]");
    var slide = root.querySelector(".sky-slide");
    var next = root.querySelector("[data-next]");
    var prev = root.querySelector("[data-prev]");
    var dot = root.querySelector(".sky-slider-dot");
    var w = slide ? slide.offsetWidth : 0;
    vp.style.scrollBehavior = "auto";
    vp.scrollLeft = w * k;
    return {
      label: root.getAttribute("data-slider"),
      phase: phase,
      scrollLeft: vp.scrollLeft,
      slideWidth: w,
      root: rect(root),
      next: rect(next),
      prev: rect(prev),
      arrowRadius: getComputedStyle(next).borderTopLeftRadius,
      arrowBg: getComputedStyle(next).backgroundColor,
      arrowW: size(next).w,
      dotW: size(dot).w,
      dotH: size(dot).h,
      dotBg: getComputedStyle(dot).backgroundColor
    };
  }
  var out = [];
  document.querySelectorAll("[data-slider]").forEach(function (root) {
    out.push(one(root, "start", 0));
    out.push(one(root, "middle", 1));
    out.push(one(root, "last", 2));
  });
  var pre = document.createElement("pre");
  pre.id = "out";
  pre.textContent = JSON.stringify(out);
  document.body.appendChild(pre);
});
</script>`
	i := strings.LastIndex(htmlDoc, "</body>")
	if i < 0 {
		t.Fatalf("产物没有 body 闭合标签")
	}
	return htmlDoc[:i] + driver + htmlDoc[i:]
}

type harnessBox struct {
	L float64 `json:"l"`
	T float64 `json:"t"`
	R float64 `json:"r"`
	B float64 `json:"b"`
}

type harnessSample struct {
	Label       string     `json:"label"`
	Phase       string     `json:"phase"`
	ScrollLeft  float64    `json:"scrollLeft"`
	SlideWidth  float64    `json:"slideWidth"`
	Root        harnessBox `json:"root"`
	Next        harnessBox `json:"next"`
	Prev        harnessBox `json:"prev"`
	ArrowRadius string     `json:"arrowRadius"`
	ArrowBg     string     `json:"arrowBg"`
	ArrowW      float64    `json:"arrowW"`
	DotW        float64    `json:"dotW"`
	DotH        float64    `json:"dotH"`
	DotBg       string     `json:"dotBg"`
}

// TestSliderArrowsStayPutWhenViewportScrolls 用真实浏览器守「箭头圆点不随内容滚动」。
//
// 只断言 CSS 里有 overflow 证明不了定位基准：滚动容器里的绝对定位元素会随内容位移，
// 这是浏览器行为而不是样式表能读出来的东西。判据是滚到第 2 屏后箭头的横坐标不变。
func TestSliderArrowsStayPutWhenViewportScrolls(t *testing.T) {
	chrome, err := exec.LookPath("google-chrome")
	if err != nil {
		chromium, err2 := exec.LookPath("chromium")
		if err2 != nil {
			t.Skip("没有 Chromium：跳过轮播滚动的浏览器验证")
		}
		chrome = chromium
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(sliderHarness(t)))
	}))
	defer server.Close()

	out, err := exec.Command(chrome, "--headless=new", "--disable-gpu", "--no-sandbox",
		"--window-size=1000,900", "--virtual-time-budget=8000", "--dump-dom", server.URL).Output()
	if err != nil {
		t.Fatalf("Chromium 执行失败: %v", err)
	}
	m := regexp.MustCompile(`<pre[^>]*id="out"[^>]*>([\s\S]*?)</pre>`).FindStringSubmatch(string(out))
	if m == nil {
		t.Fatalf("页面没有输出容器：\n%s", string(out))
	}
	var got []harnessSample
	if err := json.Unmarshal([]byte(html.UnescapeString(strings.TrimSpace(m[1]))), &got); err != nil {
		t.Fatalf("解析浏览器输出失败: %v", err)
	}
	if len(got) != 9 {
		t.Fatalf("只量到 %d 条采样（预期 3 个实例 × 3 相位）：%+v", len(got), got)
	}

	byKey := map[string]harnessSample{}
	for _, s := range got {
		byKey[s.Label+"/"+s.Phase] = s
	}

	for _, label := range []string{"s1", "s2", "s3"} {
		start, ok := byKey[label+"/start"]
		if !ok {
			t.Fatalf("%s 缺少未滚动采样", label)
		}
		for _, phase := range []string{"middle", "last"} {
			scrolled, ok := byKey[label+"/"+phase]
			if !ok {
				t.Fatalf("%s 缺少 %s 采样", label, phase)
			}
			// 前提：滚动真的发生了（否则下面的断言在测一个没滚的页面）。
			if start.SlideWidth <= 0 || scrolled.ScrollLeft < start.SlideWidth-1 {
				t.Fatalf("%s 的 %s 相位没有滚动：slideWidth=%v scrollLeft=%v", label, phase, scrolled.SlideWidth, scrolled.ScrollLeft)
			}
			t.Logf("%s %-6s next=[%.1f,%.1f] prev=[%.1f,%.1f] root=[%.1f,%.1f] scrollLeft=%.0f",
				label, phase, scrolled.Next.L, scrolled.Next.R, scrolled.Prev.L, scrolled.Prev.R,
				scrolled.Root.L, scrolled.Root.R, scrolled.ScrollLeft)

			if d := scrolled.Next.L - start.Next.L; d > 1.5 || d < -1.5 {
				t.Errorf("%s 在 %s 相位的右箭头随内容位移了 %.1fpx（应固定不动）", label, phase, d)
			}
			if d := scrolled.Prev.L - start.Prev.L; d > 1.5 || d < -1.5 {
				t.Errorf("%s 在 %s 相位的左箭头随内容位移了 %.1fpx（应固定不动）", label, phase, d)
			}
			if scrolled.Next.L <= 0 || scrolled.Prev.R >= scrolled.Root.R {
				t.Errorf("%s 在 %s 相位箭头跑出容器：next.L=%v prev.R=%v root.R=%v", label, phase, scrolled.Next.L, scrolled.Prev.R, scrolled.Root.R)
			}
		}
	}

	// 样式真的生效：默认 40px 圆角胶囊、56px 幽灵外置、16px 方形。
	if s := byKey["s1/last"]; s.ArrowRadius != "999px" || s.ArrowW != 40 || s.DotW != 8 || s.DotH != 8 {
		t.Errorf("默认档应是 40px 胶囊箭头 + 8px 圆点：%+v", s)
	}
	if s := byKey["s2/last"]; s.ArrowW != 56 || s.ArrowBg != "rgba(0, 0, 0, 0)" || s.DotW != 30 || s.DotH != 6 {
		t.Errorf("ghost/outside/56/bar 档不对：%+v", s)
	}
	// outside 档：内容是缩进去的，箭头落在缩出来的留白带里，整体仍在根节点内 ——
	// 负位移到根外的话，父级只要有一个 overflow: hidden 就只剩半个箭头。
	if s := byKey["s2/last"]; s.Next.R > s.Root.R || s.Prev.L < s.Root.L {
		t.Errorf("outside 档的箭头必须整体留在容器内：next.R=%v prev.L=%v root=[%v,%v]",
			s.Next.R, s.Prev.L, s.Root.L, s.Root.R)
	}
	if s := byKey["s2/last"]; s.Next.R < s.Root.R-s.ArrowW-8 || s.Prev.L > 8 {
		t.Errorf("outside 档的箭头没有落在留白带里：next.R=%v prev.L=%v arrowW=%v root.R=%v",
			s.Next.R, s.Prev.L, s.ArrowW, s.Root.R)
	}
	if s := byKey["s3/last"]; s.ArrowRadius != "0px" || s.DotW != 16 || s.DotBg != "rgb(0, 255, 0)" {
		t.Errorf("square/16px/自定义色档不对：%+v", s)
	}
}
