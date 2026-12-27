package imagecarousel_test

import (
	"bytes"
	json "go_wp/pkg/jsonx"
	"html"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go_wp/internal/templates"
	"go_wp/pkg/builder"
)

// shotPNG 生成一张纯色测试图：真实图片才能让 aspect-ratio / coverflow 这些
// 依赖布局的效果量得准，用 404 地址时视口高度会塌。
func shotPNG(n int) []byte {
	palette := []color.RGBA{{0xef, 0x44, 0x44, 255}, {0x22, 0x99, 0x66, 255}, {0x33, 0x66, 0xcc, 255}, {0xee, 0xaa, 0x22, 255}}
	c := palette[(n-1)%len(palette)]
	img := image.NewRGBA(image.Rect(0, 0, 800, 450))
	draw.Draw(img, img.Bounds(), &image.Uniform{c}, image.Point{}, draw.Src)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

// effectHarness 渲染一个带 effect 的图片轮播：四张真实图片，箭头与圆点默认开启。
// extra 是渲染**前**追加到 props 的样式字段片段（在产物 HTML 上做字符串替换是无效的，
// 样式已经被编译进 CSS 变量）。
func effectHarness(t *testing.T, effect, arrowPosition, baseURL, extra string) string {
	t.Helper()
	set, err := templates.NewComponentSet("../../../../internal/templates/components")
	if err != nil {
		t.Fatalf("NewComponentSet: %v", err)
	}
	js, err := templates.StaticJS("enhance.js")
	if err != nil {
		t.Fatalf("StaticJS: %v", err)
	}
	if extra != "" && !strings.HasSuffix(extra, ",") {
		extra += ","
	}
	doc := `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"car","type":"core.imagecarousel","props":{"items":[
		{"url":"` + baseURL + `/1.png","alt":"一","title":"第一张"},
		{"url":"` + baseURL + `/2.png","alt":"二","title":"第二张"},
		{"url":"` + baseURL + `/3.png","alt":"三","title":"第三张"},
		{"url":"` + baseURL + `/4.png","alt":"四","title":"第四张"}],
		"effect":"` + effect + `","arrowPosition":"` + arrowPosition + `","arrowSize":48,` + extra + `
		"showArrows":true,"showDots":true,"aspectRatio":"16:9","gap":"16px"}}]}`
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
	return htmlDoc
}

// noMotion 关掉过渡与动画：headless 的 virtual time 不推进 CSS transition，
// 量到的会停在起点（cube 的第 2 张会量成「还转着 90 度」）。
const noMotion = `<style>*{transition:none!important;animation:none!important}body{margin:72px 96px;background:#f3f4f6}</style>`

const probeJS = `<script>
function __rect(el) { if (!el) { return null; } var b = el.getBoundingClientRect(); return { l: b.left, r: b.right, t: b.top, b: b.bottom }; }
document.addEventListener("DOMContentLoaded", function () {
  var root = document.querySelector("[data-imgcarousel]");
  var next = root.querySelector("[data-next]");
  var prev = root.querySelector("[data-prev]");
  var out = [];
  var phases = [0, 1, 2, 3];
  (function step(i) {
    if (i >= phases.length) {
      var pre = document.createElement("pre");
      pre.id = "out";
      pre.textContent = JSON.stringify(out);
      document.body.appendChild(pre);
      return;
    }
    if (i > 0 && next) { next.click(); }
    setTimeout(function () {
      var active = root.querySelector(".sky-ifc-slide.is-active");
      var im = active ? active.querySelector("img") : null;
      out.push({
        k: phases[i],
        root: __rect(root),
        rootTransform: getComputedStyle(root).transform,
        next: __rect(next),
        prev: __rect(prev),
        activeTransform: active ? getComputedStyle(active).transform : "",
        imgTransform: im ? getComputedStyle(im).transform : "none",
        activeClass: active ? active.className : "",
        dots: root.querySelectorAll(".sky-ifc-dot").length
      });
      step(i + 1);
    }, 400);
  })(0);
});
</script>`

type effectSample struct {
	K               int    `json:"k"`
	RootTransform   string `json:"rootTransform"`
	ActiveTransform string `json:"activeTransform"`
	ImgTransform    string `json:"imgTransform"`
	ActiveClass     string `json:"activeClass"`
	Dots            int    `json:"dots"`
	Next            struct {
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

func chromePath(t *testing.T) string {
	t.Helper()
	if p, err := exec.LookPath("google-chrome"); err == nil {
		return p
	}
	if p, err := exec.LookPath("chromium"); err == nil {
		return p
	}
	t.Skip("没有 Chromium：跳过浏览器验证")
	return ""
}

// serveCarousel 起一个同时供应页面与四张测试图的服务器。
// 页面用闭包变量晚绑定：图片地址需要 server.URL，只能先起服务再渲染页面。
func serveCarousel(t *testing.T, build func(baseURL string) string) (*httptest.Server, func()) {
	t.Helper()
	// page 晚绑定：图片地址要用 server.URL，只能先起服务再渲染页面。
	// 用 atomic 而不是裸变量：handler 在另一个 goroutine 里读，写入与读取之间不能有竞态。
	var page atomic.Pointer[string]
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".png") {
			n, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/"), ".png"))
			if n < 1 {
				n = 1
			}
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(shotPNG(n))
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(waitPage(&page)))
	}))
	doc := build(server.URL)
	page.Store(&doc)
	return server, server.Close
}

// waitPage 等页面构建完成再回写：Chrome 的首次请求可能早于 page.Store，
// 读不到就短暂让出 CPU，避免把空页当成产物。
func waitPage(page *atomic.Pointer[string]) string {
	deadline := time.Now().Add(2 * time.Second)
	for {
		if p := page.Load(); p != nil {
			return *p
		}
		if time.Now().After(deadline) {
			return ""
		}
		time.Sleep(time.Millisecond)
	}
}

func injectDriver(t *testing.T, doc, driver string) string {
	t.Helper()
	i := strings.LastIndex(doc, "</body>")
	if i < 0 {
		t.Fatalf("产物没有 body 闭合标签")
	}
	return doc[:i] + driver + doc[i:]
}

func runEffects(t *testing.T, chrome, effect, arrowPosition string) []effectSample {
	t.Helper()
	server, closeSrv := serveCarousel(t, func(baseURL string) string {
		return injectDriver(t, effectHarness(t, effect, arrowPosition, baseURL, ""), noMotion+probeJS)
	})
	defer closeSrv()

	out, err := exec.Command(chrome, "--headless=new", "--disable-gpu", "--no-sandbox",
		"--window-size=1000,760", "--virtual-time-budget=20000", "--dump-dom", server.URL).Output()
	if err != nil {
		t.Fatalf("Chromium 执行失败: %v", err)
	}
	m := regexp.MustCompile(`<pre[^>]*id="out"[^>]*>([\s\S]*?)</pre>`).FindStringSubmatch(string(out))
	if m == nil {
		t.Fatalf("页面没有输出容器：\n%s", string(out))
	}
	var got []effectSample
	if err := json.Unmarshal([]byte(html.UnescapeString(strings.TrimSpace(m[1]))), &got); err != nil {
		t.Fatalf("解析浏览器输出失败: %v\n%s", err, m[1])
	}
	if len(got) != 4 {
		t.Fatalf("只量到 %d 个相位（预期 4）：%+v", len(got), got)
	}
	return got
}

// TestImageCarouselEffectArrowsStayPut 守「箭头不被 slide / 图片的 transform 带着走」。
//
// cube 把 transform 施加在 .sky-ifc-slide 上，parallax 施加在图片上；箭头是根节点的
// 兄弟层，只要它不继承这些变换，四个相位的矩形就应该完全一致。若某天有人把箭头
// 挪进 track 里，这条会立刻红。
func TestImageCarouselEffectArrowsStayPut(t *testing.T) {
	chrome := chromePath(t)
	for _, effect := range []string{"cube", "parallax", "coverflow", "slide"} {
		t.Run(effect, func(t *testing.T) {
			got := runEffects(t, chrome, effect, "inside")
			base := got[0]
			for _, s := range got[1:] {
				t.Logf("%s 第 %d 张 next=[%.1f,%.1f] prev=[%.1f,%.1f] root=[%.1f,%.1f] slideTransform=%q imgTransform=%q class=%q",
					effect, s.K+1, s.Next.L, s.Next.R, s.Prev.L, s.Prev.R, s.Root.L, s.Root.R, s.ActiveTransform, s.ImgTransform, s.ActiveClass)
				if d := s.Next.L - base.Next.L; d > 1.5 || d < -1.5 {
					t.Errorf("%s 第 %d 张的右箭头位移了 %.1fpx（被 transform 带着走了）", effect, s.K+1, d)
				}
				if d := s.Prev.L - base.Prev.L; d > 1.5 || d < -1.5 {
					t.Errorf("%s 第 %d 张的左箭头位移了 %.1fpx（被 transform 带着走了）", effect, s.K+1, d)
				}
				if s.RootTransform != "none" {
					t.Errorf("%s 第 %d 张的根节点自身带 transform %q（箭头会跟着走）", effect, s.K+1, s.RootTransform)
				}
			}
			// parallax 的位移在图片上，cube/coverflow 在 slide 上：两种都算效果生效。
			if effect != "slide" && base.ActiveTransform == "none" && base.ImgTransform == "none" {
				t.Errorf("%s 档没有任何 transform：效果没生效（断言会变成空转）", effect)
			}
		})
	}
}

// TestImageCarouselArrowOutsideStaysInside 守 outside 档：内容是往里缩的，
// 箭头整体落在根节点留出的那条带里。负位移到根外的话，父级只要有一个
// overflow: hidden 就只剩半个箭头（用户 2026-11-27 反馈）。
func TestImageCarouselArrowOutsideStaysInside(t *testing.T) {
	chrome := chromePath(t)
	for _, effect := range []string{"cube", "parallax"} {
		t.Run(effect, func(t *testing.T) {
			got := runEffects(t, chrome, effect, "outside")
			s := got[1]
			if s.Prev.L < s.Root.L-0.5 || s.Next.R > s.Root.R+0.5 {
				t.Errorf("%s outside 档的箭头跑出容器（会被父级裁掉）：prev.L=%.1f next.R=%.1f root=[%.1f,%.1f]",
					effect, s.Prev.L, s.Next.R, s.Root.L, s.Root.R)
			}
			// 留白带 = 箭头尺寸 + 8px 缝，箭头居中放 → 距根内边 4px。
			if d := s.Prev.L - s.Root.L; d < 2 || d > 6 {
				t.Errorf("%s outside 档的左箭头没落在留白带里：距左内边 %.1fpx", effect, d)
			}
			if d := s.Root.R - s.Next.R; d < 2 || d > 6 {
				t.Errorf("%s outside 档的右箭头没落在留白带里：距右内边 %.1fpx", effect, d)
			}
			if s.Dots == 0 {
				t.Errorf("%s 档没有圆点", effect)
			}
		})
	}
}

// TestImageCarouselScreenshots 生成验收截图：默认档、夸张配置、cube、parallax。
// 截的是初始静止态（第 1 张为 current）；headless 里点一次再截会撞上过渡/合成阶段，
// 帧不稳定，反而不如静止态能证明箭头位置与样式变量。
func TestImageCarouselScreenshots(t *testing.T) {
	chrome := chromePath(t)
	dir := "/tmp/ifc-shots"
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("创建截图目录: %v", err)
	}
	shots := []struct {
		name   string
		effect string
		pos    string
		loud   bool
	}{
		{"default-slide", "slide", "inside", false},
		{"loud-outside-bar", "slide", "outside", true},
		{"cube", "cube", "outside", false},
		{"parallax", "parallax", "outside", false},
	}
	for _, s := range shots {
		t.Run(s.name, func(t *testing.T) {
			extra := ""
			if s.loud {
				extra = `"arrowStyle":"ghost","arrowColor":"#f59e0b","dotStyle":"bar","dotSize":12,"dotGap":18,"dotColor":"rgba(0,0,0,0.35)","dotActiveColor":"#f59e0b","arrowSize":64`
			}
			server, closeSrv := serveCarousel(t, func(baseURL string) string {
				return injectDriver(t, effectHarness(t, s.effect, s.pos, baseURL, extra), noMotion)
			})
			defer closeSrv()

			file := filepath.Join(dir, s.name+".png")
			cmd := exec.Command(chrome, "--headless=new", "--disable-gpu", "--no-sandbox",
				"--window-size=1000,700", "--virtual-time-budget=8000",
				"--screenshot="+file, server.URL)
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

// 浏览器应让叠层效果的隐藏占位与可见轮播图同时命中当前端的图片。
func TestImageCarouselMobileSourceBrowser(t *testing.T) {
	chrome := chromePath(t)
	server, closeSrv := serveCarousel(t, func(base string) string {
		page := compileDoc(t, `{"items":[{"url":"`+base+`/1.png","mobileUrl":"`+base+`/2.png"}],"effect":"fade","aspectRatio":"original"}`)
		doc, err := builder.RenderDocument(page)
		if err != nil {
			t.Fatal(err)
		}
		return injectDriver(t, doc, `<script>window.addEventListener("load",()=>{const imgs=[...document.querySelectorAll(".sky-imgcarousel-img")];const out=document.createElement("pre");out.id="sources";out.textContent=imgs.map(i=>new URL(i.currentSrc).pathname+"@"+i.naturalWidth).join(",");document.body.appendChild(out)})</script>`)
	})
	defer closeSrv()
	for _, test := range []struct {
		width string
		want  string
	}{{"390", "/2.png@800,/2.png@800"}, {"1440", "/1.png@800,/1.png@800"}} {
		out, err := exec.Command(chrome, "--headless=new", "--disable-gpu", "--window-size="+test.width+",900", "--virtual-time-budget=3000", "--dump-dom", server.URL).CombinedOutput()
		if err != nil {
			t.Fatalf("Chrome 启动失败 %v", err)
		}
		if !strings.Contains(string(out), `<pre id="sources">`+test.want+`</pre>`) {
			t.Fatalf("宽度 %s 未加载正确的响应式图片，实际为 %s", test.width, regexp.MustCompile(`<pre id="sources">[^<]*`).Find(out))
		}
	}
}
