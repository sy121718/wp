//go:build uitest

package builder

import (
	"context"
	"testing"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"

	"go_wp/pkg/test/browser"
)

func TestButtonMotionBrowser(t *testing.T) {
	s := openMotionPage(t, legacyButtonRoot)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	wait := func(expr string) {
		t.Helper()
		if err := s.WaitFor(expr, 3*time.Second); err != nil {
			state, detailErr := browser.Eval[string](s, `JSON.stringify([getComputedStyle(cta).scale,getComputedStyle(cta).transform,cta.getAnimations().map(a=>a.constructor.name),location.hash])`)
			t.Fatalf("%s: %v, %s, %v", expr, err, state, detailErr)
		}
	}
	_, err := browser.Eval[bool](s, `(()=>{
		window.cta=document.querySelector('a.sky-pointer-magnet');
		cta.style.cssText='position:absolute;top:10px;left:10px;width:200px;height:60px;padding:0;border:0;box-sizing:border-box';
		window.matrix=()=>new DOMMatrixReadOnly(getComputedStyle(cta).transform);
		return true;
	})()`)
	check(err)
	check(s.MoveMouse(180, 42))
	wait(`matrix().m41>4 && matrix().m42===2 && cta.getAnimations().filter(a=>a.constructor===Animation).length===1`)
	check(s.Do(chromedp.MouseEvent(chromedp.MousePressed, 180, 42, chromedp.ButtonLeft, chromedp.ClickCount(1))))
	wait(`getComputedStyle(cta).scale==='1.05 0.91' && matrix().m41>4 && matrix().m42===2`)
	check(s.Do(chromedp.MouseEvent(chromedp.MouseReleased, 180, 42, chromedp.ButtonLeft, chromedp.ClickCount(1))))
	wait(`location.hash==='#demo'`)
	check(s.MoveMouse(350, 140))
	wait(`getComputedStyle(cta).scale==='none' && matrix().m41===0 && matrix().m42===2 && !cta.getAnimations().length`)

	// 系统开启减弱动效后，按压和指针均不得再改变作者的基准位置。
	check(s.Do(chromedp.Func(func(ctx context.Context, target *chromedp.Target) error {
		_, err := cdp.Call(ctx, target, emulation.SetEmulatedMedia, emulation.SetEmulatedMediaParams{Features: []*emulation.MediaFeature{{Name: "prefers-reduced-motion", Value: "reduce"}}})
		return err
	})))
	wait(`matchMedia('(prefers-reduced-motion: reduce)').matches`)
	check(s.MoveMouse(180, 42))
	check(s.Do(chromedp.MouseEvent(chromedp.MousePressed, 180, 42, chromedp.ButtonLeft, chromedp.ClickCount(1))))
	wait(`cta.matches(':active') && getComputedStyle(cta).scale==='none' && matrix().m41===0 && matrix().m42===2 && !cta.getAnimations().length`)
	check(s.Do(chromedp.MouseEvent(chromedp.MouseReleased, 180, 42, chromedp.ButtonLeft, chromedp.ClickCount(1))))
}
