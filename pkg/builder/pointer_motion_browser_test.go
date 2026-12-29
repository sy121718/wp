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

// 从真实构建产物验证指针输入和浏览器合成，含画布局部替换后的新节点。
func TestPointerMotionBrowser(t *testing.T) {
	doc := renderOrFatal(t, compilePointerPage(t, pointerRoot, CompileModePublish))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(doc))
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	s, err := browser.Open(ctx, browser.Options{Base: server.URL, Headless: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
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
	check(s.Navigate(server.URL))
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
	run(`nodes[3].style.top='200vh'`)
	wait(`!active(3)`)
}
