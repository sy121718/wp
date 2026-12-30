//go:build uitest

package builder

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"

	"go_wp/pkg/test/browser"
)

func TestMobileToolbarScrollBrowser(t *testing.T) {
	theme := DefaultThemeSettings()
	theme.MobileToolbar = ThemeMobileToolbar{Enabled: "mobile", Items: "shop,home", AutoHide: "on"}
	doc := frontendPage(t, `[{"id":"title","type":"core.heading","props":{"text":"首页","advanced":{"minHeight":{"desktop":"3000px"}}}}]`)
	cp, err := Compile(doc, WithComponentSet(i18nTestComponentSet(t)), WithCompileMode(CompileModePublish), WithThemeSettings(theme))
	if err != nil {
		t.Fatal(err)
	}
	body := []byte(renderOrFatal(t, cp))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if _, err := w.Write(body); err != nil {
			t.Errorf("返回页面失败: %v", err)
		}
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
	check(s.Do(chromedp.EmulateViewport(390, 844), chromedp.Func(func(ctx context.Context, target *chromedp.Target) error {
		_, err := cdp.Call(ctx, target, emulation.SetEmulatedMedia, emulation.SetEmulatedMediaParams{Features: []*emulation.MediaFeature{{Name: "prefers-reduced-motion", Value: "reduce"}}})
		return err
	})))
	check(s.Navigate(server.URL))
	check(s.WaitFor(`document.querySelector('.sky-mobile-bar[data-sky-mb-bound="1"]') !== null`, 3*time.Second))
	_, err = browser.Eval[bool](s, `(()=>{
		window.bar=document.querySelector('.sky-mobile-bar');
		window.visibleBar=()=>bar.getBoundingClientRect().top<innerHeight && getComputedStyle(bar).opacity==='1' && getComputedStyle(bar).pointerEvents!=='none';
		return true;
	})()`)
	check(err)
	check(s.WaitFor(`visibleBar() && parseFloat(getComputedStyle(bar).transitionDuration) <= 0.00001`, time.Second))
	scroll := func(y int, visible bool) {
		t.Helper()
		_, err := browser.Eval[bool](s, fmt.Sprintf(`(()=>{
			window.settled=false;
			scrollTo({top:%d,behavior:'instant'});
			requestAnimationFrame(()=>requestAnimationFrame(()=>window.settled=true));
			return true;
		})()`, y))
		check(err)
		check(s.WaitFor(fmt.Sprintf("settled && scrollY===%d && visibleBar()===%t", y, visible), time.Second))
	}
	scroll(300, false)
	scroll(292, true)
	scroll(0, true)
	scroll(20, true)
	scroll(31, true)
	scroll(32, false)
	scroll(26, false)
	scroll(24, true)
	check(s.Do(chromedp.KeyEvent(kb.Tab)))
	check(s.WaitFor(`document.activeElement.matches(".sky-skip-link")`, time.Second))
	scroll(500, false)
	check(s.Do(chromedp.KeyEvent(kb.Tab)))
	check(s.WaitFor(`bar.contains(document.activeElement) && visibleBar()`, time.Second))
	check(s.Do(chromedp.KeyEvent(kb.Enter)))
	check(s.WaitFor(`location.pathname==='/shop'`, 2*time.Second))
}
