package imagecarousel_test

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"html"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"go_wp/pkg/builder"
)

func behaviorPage(t *testing.T, total, step int, autoplay string) string {
	t.Helper()
	asset := os.Getenv("IMAGECAROUSEL_TEST_ASSET")
	if asset == "" {
		asset = "assets/enhance.js"
	}
	js, err := os.ReadFile(asset)
	if err != nil {
		t.Fatal(err)
	}
	site, err := os.ReadFile("../../../../internal/templates/static/js/enhance.js")
	if err != nil {
		t.Fatal(err)
	}
	// 生产产物里站点增强源与组件内联脚本在同一作用域，共享控制器由前者提供。
	js = append(append([]byte{}, site...), append([]byte("\n"), js...)...)
	var slides strings.Builder
	for i := 0; i < total; i++ {
		fmt.Fprintf(&slides, `<div class="sky-ifc-slide" id="slide-%d" data-index="%d"><a href="#target-%d">link</a><button type="button" tabindex="2">button</button></div>`, i, i, i)
	}
	return fmt.Sprintf(`<!doctype html><html><head><style>.sky-ifc{width:200px;--sky-ifc-pv:1}.sky-ifc-viewport{width:200px;overflow-x:auto}.sky-ifc-track{display:flex;width:max-content}.sky-ifc-slide{flex:0 0 200px;width:200px;height:40px}</style></head><body><div class="sky-ifc" data-imgcarousel="car" data-effect="slide" data-step="%d" data-autoplay="%s" tabindex="0"><div class="sky-ifc-viewport"><div data-imgcarousel-track class="sky-ifc-track">%s</div></div><button data-prev>prev</button><button data-next>next</button><div class="sky-ifc-dots"><a class="sky-ifc-dot" href="#slide-0" aria-label="第1页">1</a></div></div><button id="outside">outside</button><script>%s</script>`, step, autoplay, slides.String(), js)
}

func runBehaviorDriver(t *testing.T, total, step int, autoplay, driver string) map[string]any {
	t.Helper()
	chrome := chromePath(t)
	server, closeSrv := serveCarousel(t, func(_ string) string { return behaviorPage(t, total, step, autoplay) + driver + "</body></html>" })
	defer closeSrv()
	args := []string{"--headless=new", "--disable-gpu", "--no-sandbox", "--window-size=1000,760", "--virtual-time-budget=3000", "--dump-dom", server.URL}
	if strings.Contains(t.Name(), "SlidePage") {
		args = append([]string{"--force-prefers-reduced-motion"}, args...)
	}
	out, err := exec.Command(chrome, args...).Output()
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`<pre[^>]*id="out"[^>]*>(?s:(.*?))</pre>`).FindStringSubmatch(string(out))
	if m == nil {
		t.Fatalf("页面没有输出容器：%s", out)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(html.UnescapeString(strings.TrimSpace(m[1]))), &got); err != nil {
		t.Fatal(err)
	}
	t.Logf("浏览器行为证据: %+v", got)
	return got
}

func TestImageCarouselSlidePageUsesRealScrollAndTailIdentity(t *testing.T) {
	driver := `<script>initImageCarousels();var r=document.querySelector("[data-imgcarousel]"),v=r.querySelector(".sky-ifc-viewport"),n=r.querySelector("[data-next]");function snap(){return{scroll:v.scrollLeft,page:r.dataset.page,active:r.querySelector(".sky-ifc-slide.is-active").dataset.index,visible:[].slice.call(r.querySelectorAll(".sky-ifc-slide")).filter(function(s){var a=s.getBoundingClientRect(),b=v.getBoundingClientRect();return a.right>b.left+1&&a.left<b.right-1;}).map(function(s){return s.dataset.index;}).join(",")};}var first=snap();n.click();setTimeout(function(){var middle=snap();n.click();setTimeout(function(){var last=snap(),p=document.createElement("pre");p.id="out";p.textContent=JSON.stringify({first:first,middle:middle,last:last});document.body.appendChild(p);},120);},120);</script>`
	got := runBehaviorDriver(t, 5, 3, "0", driver)
	for label, want := range map[string]struct {
		page, active, visible string
		scroll                float64
	}{"first": {"0", "0", "0", 0}, "middle": {"1", "3", "3", 600}, "last": {"2", "4", "4", 800}} {
		s := got[label].(map[string]any)
		if s["page"] != want.page || s["active"] != want.active || s["visible"] != want.visible || s["scroll"] != want.scroll {
			t.Errorf("%s 页身份/位移/可见项错误: got=%+v want=%+v", label, s, want)
		}
	}
}

func TestImageCarouselHiddenSlideLinksAreRemovedFromTabOrder(t *testing.T) {
	driver := `<script>initImageCarousels();var r=document.querySelector("[data-imgcarousel]"),ss=r.querySelectorAll(".sky-ifc-slide");var initial=ss[0].querySelector("button").tabIndex;r.querySelector("[data-next]").click();var hidden=ss[0],visible=ss[1],p=document.createElement("pre");p.id="out";var result={initial:initial,hiddenLink:hidden.querySelector("a").tabIndex,hiddenButton:hidden.querySelector("button").tabIndex,visibleLink:visible.querySelector("a").tabIndex,visibleButton:visible.querySelector("button").tabIndex,aria:hidden.getAttribute("aria-hidden")};r.querySelector("[data-prev]").click();result.restored=ss[0].querySelector("button").tabIndex;r.querySelector("[data-next]").click();r.querySelector("[data-prev]").click();result.restoredAgain=ss[0].querySelector("button").tabIndex;p.textContent=JSON.stringify(result);document.body.appendChild(p);</script>`
	got := runBehaviorDriver(t, 3, 1, "0", driver)
	if got["initial"] != 2.0 || got["restored"] != 2.0 || got["restoredAgain"] != 2.0 || got["hiddenLink"] != -1.0 || got["hiddenButton"] != -1.0 || got["visibleLink"] != 0.0 || got["visibleButton"] != 2.0 || got["aria"] != "true" {
		t.Fatalf("隐藏 slide 内部交互的 Tab 顺序错误: %+v", got)
	}
}

func TestImageCarouselFocusWithinKeepsAutoplayPaused(t *testing.T) {
	driver := `<script>initImageCarousels();var r=document.querySelector("[data-imgcarousel]"),a=r.querySelector("a");r.focus();a.focus();r.dispatchEvent(new FocusEvent("focusout",{bubbles:true,relatedTarget:a}));setTimeout(function(){var paused=r.dataset.page;document.getElementById("outside").focus();setTimeout(function(){var p=document.createElement("pre");p.id="out";p.textContent=JSON.stringify({paused:paused,resumed:r.dataset.page,focus:document.activeElement.id});document.body.appendChild(p);},250);},250);</script>`
	got := runBehaviorDriver(t, 5, 1, "0.2", driver)
	if got["paused"] != "0" || got["resumed"] == "0" || got["focus"] != "outside" {
		t.Fatalf("轮播焦点暂停/离开恢复行为错误: %+v", got)
	}
}

func TestImageCarouselKeyboardNavigationKeepsFocus(t *testing.T) {
	driver := `<script>initImageCarousels();var r=document.querySelector("[data-imgcarousel]");r.focus();function key(el,k){el.dispatchEvent(new KeyboardEvent("keydown",{key:k,bubbles:true,cancelable:true}));}key(r,"End");var end=r.dataset.page;key(r,"Home");var home=r.dataset.page;key(r,"ArrowRight");var right=r.dataset.page;var link=r.querySelector(".is-active a");link.focus();key(link,"ArrowRight");var p=document.createElement("pre");p.id="out";p.textContent=JSON.stringify({end:end,home:home,right:right,childPage:r.dataset.page,focusStayed:document.activeElement===link,initialButton:r.querySelector(".sky-ifc-slide button").getAttribute("tabindex")});document.body.appendChild(p);</script>`
	got := runBehaviorDriver(t, 5, 3, "0", driver)
	if got["end"] != "2" || got["home"] != "0" || got["right"] != "1" || got["childPage"] != "1" || got["focusStayed"] != true {
		t.Fatalf("键盘导航或内部交互焦点错误: %+v", got)
	}
}

func TestImageCarouselAutoplayCombinedPauseStates(t *testing.T) {
	driver := `<script>initImageCarousels();var r=document.querySelector("[data-imgcarousel]"),a=r.querySelector("a"),outside=document.getElementById("outside");function hover(on){r.dispatchEvent(new MouseEvent(on?"mouseenter":"mouseleave"));}function focus(on){r.dispatchEvent(new FocusEvent(on?"focusin":"focusout",{bubbles:true,relatedTarget:on?a:outside}));}hover(true);focus(true);hover(false);setTimeout(function(){var focused=r.dataset.page;hover(true);focus(false);setTimeout(function(){var hovered=r.dataset.page;hover(false);setTimeout(function(){var p=document.createElement("pre");p.id="out";p.textContent=JSON.stringify({focused:focused,hovered:hovered,resumed:r.dataset.page});document.body.appendChild(p);},250);},250);},250);</script>`
	got := runBehaviorDriver(t, 5, 1, "0.2", driver)
	if got["focused"] != "0" || got["hovered"] != "0" || got["resumed"] == "0" {
		t.Fatalf("组合暂停状态错误: %+v", got)
	}
}

func TestImageCarouselReducedMotionDisablesAutoplay(t *testing.T) {
	driver := `<script>window.matchMedia=function(){return {matches:true};};initImageCarousels();var r=document.querySelector("[data-imgcarousel]");setTimeout(function(){var p=document.createElement("pre");p.id="out";p.textContent=JSON.stringify({page:r.dataset.page});document.body.appendChild(p);},450);</script>`
	got := runBehaviorDriver(t, 5, 1, "0.2", driver)
	if got["page"] != "0" {
		t.Fatalf("减少动效时自动播放应保持暂停: %+v", got)
	}
}

func TestImageCarouselCompiledResponsiveNativeScroll(t *testing.T) {
	chromePath(t)
	for _, tc := range []struct {
		name           string
		width, pv, idx int
	}{{"desktop", 1440, 3, 2}, {"tablet", 768, 2, 3}, {"mobile", 375, 1, 3}} {
		t.Run(tc.name, func(t *testing.T) {
			server, closeSrv := serveCarousel(t, func(baseURL string) string {
				props := fmt.Sprintf(`{"items":[{"url":"%s/1.png","link":"#one"},{"url":"%s/2.png","link":"#two"},{"url":"%s/3.png","link":"#three"},{"url":"%s/4.png","link":"#four"},{"url":"%s/5.png","link":"#five"}],"perView":{"desktop":3,"tablet":2,"mobile":1},"slidesToScroll":3,"effect":"slide","showArrows":true,"showDots":true,"aspectRatio":"16:9","gap":"16px"}`, baseURL, baseURL, baseURL, baseURL, baseURL)
				doc, err := builder.RenderDocument(compileDoc(t, props))
				if err != nil {
					t.Fatal(err)
				}
				return doc
			})
			defer closeSrv()
			shot := "/tmp/imagecarousel-" + tc.name + ".png"
			out, err := exec.Command("node", "imagecarousel_cdp.cjs", server.URL, fmt.Sprint(tc.width), shot).CombinedOutput()
			if err != nil {
				t.Fatalf("CDP失败: %v %s", err, out)
			}
			type sample struct {
				Viewport int `json:"viewport"`
				Layout   struct {
					DocumentWidth float64 `json:"documentWidth"`
					BodyWidth     float64 `json:"bodyWidth"`
					RootLeft      float64 `json:"rootLeft"`
					RootRight     float64 `json:"rootRight"`
					RootWidth     float64 `json:"rootWidth"`
					ViewportLeft  float64 `json:"viewportLeft"`
					ViewportRight float64 `json:"viewportRight"`
					ViewportWidth float64 `json:"viewportWidth"`
					Gap           float64 `json:"gap"`
				} `json:"layout"`
				PV      int     `json:"pv"`
				Page    string  `json:"page"`
				Scroll  float64 `json:"scroll"`
				Width   float64 `json:"width"`
				Active  string  `json:"active"`
				Visible string  `json:"visible"`
				States  []struct {
					Index  string `json:"index"`
					Hidden string `json:"hidden"`
					Tab    int    `json:"tab"`
				} `json:"states"`
			}
			var got struct {
				BeforeWheel sample `json:"beforeWheel"`
				AfterWheel  sample `json:"afterWheel"`
				AfterOne    sample `json:"afterOne"`
				AfterResize sample `json:"afterResize"`
			}
			if err := json.Unmarshal(out, &got); err != nil {
				t.Fatalf("解析CDP: %v %s", err, out)
			}
			want := make([]string, tc.pv)
			for i := range want {
				want[i] = fmt.Sprint(tc.idx + i)
			}
			wantActive := strings.Join(want, ",")
			s := got.BeforeWheel
			delta := s.Scroll - float64(tc.idx)*s.Width
			if delta < 0 {
				delta = -delta
			}
			if s.Viewport != tc.width || s.PV != tc.pv || s.Page != "1" || s.Active != wantActive || s.Visible != wantActive || delta > 2 {
				t.Fatalf("三端箭头落位错误: %+v", got)
			}
			first := make([]string, tc.pv)
			for i := range first {
				first[i] = fmt.Sprint(i)
			}
			wantFirst := strings.Join(first, ",")
			if got.AfterWheel.Scroll != 0 || got.AfterWheel.Page != "0" || got.AfterWheel.Active != wantFirst || got.AfterWheel.Visible != wantFirst {
				t.Fatalf("原生wheel回起点错误: %+v", got)
			}
			one := make([]string, tc.pv)
			for i := range one {
				one[i] = fmt.Sprint(i + 1)
			}
			wantOne := strings.Join(one, ",")
			if got.AfterOne.Active != wantOne || got.AfterOne.Visible != wantOne {
				t.Fatalf("原生wheel非step落点同步错误: %+v", got)
			}
			for _, s := range []sample{got.BeforeWheel, got.AfterWheel, got.AfterOne, got.AfterResize} {
				box := s.Layout
				if box.DocumentWidth > float64(s.Viewport) || box.BodyWidth > float64(s.Viewport) || box.RootLeft < -0.5 || box.RootRight > float64(s.Viewport)+0.5 || box.ViewportLeft < -0.5 || box.ViewportRight > float64(s.Viewport)+0.5 || box.Gap < 15.5 || box.Gap > 16.5 {
					t.Errorf("页面/组件横向边界或gap错误: viewport=%d layout=%+v", s.Viewport, box)
				}
				if s.Active != s.Visible {
					t.Fatalf("resize/滚动可见项与active漂移: %+v", s)
				}
				for _, state := range s.States {
					visible := strings.Contains(","+s.Visible+",", ","+state.Index+",")
					if visible && (state.Hidden != "false" || state.Tab != 0) || !visible && (state.Hidden != "true" || state.Tab != -1) {
						t.Fatalf("wheel/resize无障碍状态漂移: %+v sample=%+v", state, s)
					}
				}
			}
			t.Logf("%s真实CDP证据: %+v 截图=%s", tc.name, got, shot)
		})
	}
}
