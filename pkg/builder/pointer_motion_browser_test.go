//go:build uitest

package builder

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"

	"go_wp/pkg/test/browser"
)

func openMotionPage(t *testing.T, root string) *browser.Session {
	t.Helper()
	doc := renderOrFatal(t, compileMotionPage(t, root, CompileModePublish))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(doc))
	}))
	t.Cleanup(server.Close)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	t.Cleanup(cancel)
	s, err := browser.Open(ctx, browser.Options{Base: server.URL, Headless: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err = s.Navigate(server.URL); err != nil {
		t.Fatal(err)
	}
	return s
}

// 从真实构建产物验证指针输入和浏览器合成，含画布局部替换后的新节点。
func TestPointerMotionBrowser(t *testing.T) {
	s := openMotionPage(t, pointerRoot)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	wait := func(expr string) {
		t.Helper()
		if err := s.WaitFor(expr, 3*time.Second); err != nil {
			t.Fatalf("%s: %v, %v", expr, err, s.Issues())
		}
	}
	run := func(expr string) {
		t.Helper()
		_, err := browser.Eval[bool](s, "(()=>{"+expr+";return true})()")
		check(err)
	}
	motion := func(value string) {
		t.Helper()
		check(s.Do(chromedp.Func(func(ctx context.Context, target *chromedp.Target) error {
			_, err := cdp.Call(ctx, target, emulation.SetEmulatedMedia, emulation.SetEmulatedMediaParams{Features: []*emulation.MediaFeature{{Name: "prefers-reduced-motion", Value: value}}})
			return err
		})))
	}
	wait(`document.documentElement.dataset.skyPointerBound==='1'`)
	run(`
        window.nodes=[...document.querySelectorAll('.sky-pointer')];
        nodes.forEach((el,i)=>el.style.cssText='position:absolute;left:10px;top:'+(10+i*80)+'px;width:200px;height:60px;margin:0;transform:translateX(2px)');
        window.matrix=i=>new DOMMatrixReadOnly(getComputedStyle(nodes[i]).transform);
        window.active=i=>nodes[i].getAnimations().length;
        nodes[0].addEventListener('click',()=>window.clicked=true);
    `)
	check(s.MoveMouse(180, 40))
	wait(`active(0)===1 && matrix(0).m41>6`)
	check(s.MoveMouse(45, 40))
	wait(`matrix(0).m41<0`)
	check(s.Do(chromedp.MouseClickXY(45, 40)))
	wait(`window.clicked`)
	check(s.MoveMouse(180, 120))
	wait(`!active(0) && matrix(0).m41===2 && !matrix(1).is2D`)
	check(s.MoveMouse(180, 200))
	wait(`!active(1) && matrix(2).m41===2 && getComputedStyle(nodes[2]).boxShadow!=='none'`)
	check(s.MoveMouse(180, 280))
	wait(`!active(2) && !matrix(3).is2D && getComputedStyle(nodes[3]).boxShadow!=='none'`)
	motion("reduce")
	wait(`!active(3) && matrix(3).is2D && getComputedStyle(nodes[3]).boxShadow==='none'`)
	check(s.MoveMouse(175, 280))
	check(s.Sleep(80 * time.Millisecond))
	wait(`!active(3)`)
	run(`matchMedia("(prefers-reduced-motion: no-preference)").addEventListener("change",e=>window.motionReady=e.matches,{once:true})`)
	motion("no-preference")
	wait(`window.motionReady===true`)
	run(`const clone=nodes[3].cloneNode(true); nodes[3].replaceWith(clone); nodes[3]=clone`)
	check(s.MoveMouse(170, 280))
	wait(`active(3)===1 && !matrix(3).is2D`)
	run(`nodes[3].dispatchEvent(new PointerEvent('pointermove',{pointerType:'touch',bubbles:true}))`)
	wait(`!active(3)`)
	check(s.MoveMouse(150, 280))
	wait(`active(3)===1`)
	// 从鼠标切换到纯触控后，应释放已经运行的动效，不接受兼容鼠标事件。
	touch := func(enabled bool) {
		check(s.Do(chromedp.Func(func(ctx context.Context, target *chromedp.Target) error {
			_, err := cdp.Call(ctx, target, emulation.SetTouchEmulationEnabled, emulation.SetTouchEmulationEnabledParams{Enabled: enabled})
			return err
		})))
	}
	touch(true)
	wait(`matchMedia('(any-pointer: coarse) and (not (any-pointer: fine))').matches && !active(3)`)
	run(`nodes[3].dispatchEvent(new PointerEvent('pointermove',{pointerType:'mouse',bubbles:true}))`)
	wait(`!active(3)`)
	run(`matchMedia('(any-pointer: coarse) and (not (any-pointer: fine))').addEventListener('change',e=>window.mouseReady=!e.matches,{once:true})`)
	touch(false)
	wait(`window.mouseReady===true`)
	check(s.MoveMouse(165, 280))
	wait(`active(3)===1`)
	run(`nodes[3].style.top='200vh'`)
	wait(`!active(3)`)
}

// 同一个发布节点同时播放独立时间轨道和分层滚动轨道。直接检查滚动后的实际合成值。
func TestMotionStageBrowser(t *testing.T) {
	const root = `[{"id":"story","type":"core.container","props":{"advanced":{"minHeight":{"desktop":"240vh"},"interaction":{"scrollStory":"stage"}}},"children":[
 {"id":"layers","type":"core.container","props":{},"children":[
 {"id":"front","type":"core.heading","props":{"text":"前景","advanced":{"interaction":{"animationTracks":[
 {"name":"still","durationMs":100,"frames":[{"offset":0,"opacity":"1"},{"offset":100,"opacity":"0.8"}]},
 {"name":"depth","scroll":{"trigger":"section","scrub":true},"easing":"linear","frames":[{"offset":0,"transform":"translateY(100px)"},{"offset":100,"transform":"translateY(0px)"}]}
 ]}}}}]}]}]`
	s := openMotionPage(t, root)
	const position = `new DOMMatrixReadOnly(getComputedStyle(document.querySelector('.sky-c-front')).transform).m42`
	if err := s.WaitFor(position+`>90 && getComputedStyle(document.querySelector('.sky-c-layers')).position==='sticky'`, 4*time.Second); err != nil {
		t.Fatal(err)
	}
	if _, err := browser.Eval[bool](s, `(()=>{scrollTo(0,document.documentElement.scrollHeight);return true})()`); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(position+`<10 && getComputedStyle(document.querySelector('.sky-c-front')).opacity==='0.8'`, 4*time.Second); err != nil {
		t.Fatal(err)
	}
}
