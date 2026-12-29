//go:build uitest

package builder

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"

	"go_wp/internal/templates"
	"go_wp/pkg/test/browser"
)

// 用同页重复组件验证编译后按需注入的真实脚本，防止触发器串到另一个实例。
func TestSiteNativeControlsBrowser(t *testing.T) {
	doc := frontendPage(t, `[
		{"id":"find","type":"core.searchResults","props":{"mode":"modal","triggerLabel":"搜索一"}},
		{"id":"second","type":"core.searchResults","props":{"mode":"modal","triggerLabel":"搜索二"}},
		{"id":"links","type":"core.articleTags","props":{"dataMode":"static","showCopyLink":true}},
		{"id":"clipa","type":"core.video","props":{"url":"https://example.test/film.mp4","poster":"https://example.test/poster.jpg","lightbox":true}},
		{"id":"clipb","type":"core.video","props":{"url":"https://example.test/second.mp4","poster":"https://example.test/poster.jpg","lightbox":true}},
		{"id":"quick","type":"core.fabmenu","props":{"mainLabel":"操作","actions":[{"label":"关注","kind":"qr","image":"/qr.svg"}]}}
	]`)
	cp, err := Compile(doc, WithCompileMode(CompileModePublish), WithComponentSet(frontendComponentSet(t)),
		WithProjectID("project1"), WithUISources(realUISources(t)), WithUIStyle(templates.UICSS()),
		WithEnhanceSource(crosscheckEnhanceSource(t)))
	if err != nil {
		t.Fatal(err)
	}
	page := renderOrFatal(t, cp)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if _, err := w.Write([]byte(page)); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 35*time.Second)
	defer cancel()
	s, err := browser.Open(ctx, browser.Options{Base: server.URL, Headless: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Navigate(server.URL + "/?kind=tags#here"); err != nil {
		t.Fatal(err)
	}
	wait := func(condition string) {
		t.Helper()
		if err := s.WaitFor(condition, 3*time.Second); err != nil {
			t.Fatalf("%s: %v，浏览器问题 %v", condition, err, s.Issues())
		}
	}
	click := func(selector string) {
		t.Helper()
		if err := s.Click(selector, 3*time.Second); err != nil {
			t.Fatalf("点击 %s: %v", selector, err)
		}
	}
	click(".sky-c-second [data-search-open]")
	wait(`document.activeElement.matches('.sky-c-second dialog:modal input[name=q]') && document.querySelectorAll('dialog[open]').length === 1`)
	if err := s.Do(chromedp.KeyEvent(kb.Escape)); err != nil {
		t.Fatal(err)
	}
	wait(`!document.querySelector('dialog[open]') && document.activeElement.matches('.sky-c-second [data-search-open]')`)
	click(".sky-c-find [data-search-open]")
	click(".sky-c-find [data-search-close]")
	wait(`document.activeElement.matches('.sky-c-find [data-search-open]')`)
	click(".sky-fab-main")
	click("[data-fab-qr]")
	wait(`document.activeElement.matches('dialog:modal .sky-fab-qr-close')`)
	if err := s.Do(chromedp.MouseClickXY(4, 4)); err != nil {
		t.Fatal(err)
	}
	wait(`!document.querySelector('dialog[open]') && document.activeElement.matches('[data-fab-qr]')`)
	click(".sky-fab-main")
	wait(`!document.querySelector('[data-sky-video-overlay], video, iframe')`)
	click(".sky-c-clipa .sky-video-play")
	wait(`document.activeElement.matches('.sky-c-clipa dialog:modal .sky-video-close') && !!document.querySelector('video[src="https://example.test/film.mp4"]')`)
	// 模拟同页动作又唤起另一层灯箱，每次 Esc 只关闭最外层并销毁其播放器。
	if _, err := browser.Eval[bool](s, `(() => { document.querySelector('.sky-c-clipb .sky-video-play').click(); return true; })()`); err != nil {
		t.Fatal(err)
	}
	wait(`document.querySelectorAll('dialog:modal video').length === 2`)
	if err := s.Do(chromedp.KeyEvent(kb.Escape)); err != nil {
		t.Fatal(err)
	}
	wait(`document.querySelectorAll('video').length === 1 && !!document.querySelector('.sky-c-clipa dialog:modal')`)
	click(".sky-video-close")
	wait(`!document.querySelector('video, [data-sky-video-overlay]') && document.activeElement.matches('.sky-c-clipa .sky-video-play')`)
	if _, err := browser.Eval[bool](s, `!!Object.defineProperty(navigator, 'clipboard', {value: undefined})`); err != nil {
		t.Fatal(err)
	}
	click("[data-atags-copy]")
	wait(`document.activeElement.matches('[data-atags-manual]:read-only') && document.activeElement.value === location.href && document.activeElement.selectionEnd === location.href.length`)
}
