//go:build uitest

package builder

import (
	"bytes"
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

// 直接访问构建产物，覆盖原生焦点、嵌套、关闭后重开和同一次点击的多条规则。
func TestWorkflowDialogBrowser(t *testing.T) {
	doc := frontendPage(t, workflowDialogRoot)
	pages := map[string]string{}
	for _, mode := range []CompileMode{CompileModePublish, CompileModePreview} {
		cp, err := Compile(doc, WithCompileMode(mode), WithComponentSet(frontendComponentSet(t)),
			WithUISources(realUISources(t)), WithUIStyle(templates.UICSS()), WithEnhanceSource(crosscheckEnhanceSource(t)))
		if err != nil {
			t.Fatal(err)
		}
		pages["/"+string(mode)] = renderOrFatal(t, cp)
	}
	canvasCSS, err := templates.AssetFile("css/canvas-chrome.css")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/static/css/canvas-chrome.css" {
			http.ServeContent(w, r, "canvas-chrome.css", time.Time{}, bytes.NewReader(canvasCSS))
			return
		}
		if body, ok := pages[r.URL.Path]; ok {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(body))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	s, err := browser.Open(ctx, browser.Options{Base: server.URL, Headless: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	wait := func(js string) {
		t.Helper()
		if err := s.WaitFor(js, 3*time.Second); err != nil {
			t.Fatalf("%s: %v；浏览器问题 %v", js, err, s.Issues())
		}
	}
	click := func(sel string) {
		t.Helper()
		if err := s.Click(sel, 3*time.Second); err != nil {
			t.Fatalf("点击 %s: %v", sel, err)
		}
	}
	escape := func() {
		t.Helper()
		if err := s.Do(chromedp.KeyEvent(kb.Escape)); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Navigate(server.URL + "/" + string(CompileModePublish)); err != nil {
		t.Fatal(err)
	}
	wait(`!!window.__wbWorkflow && !document.querySelector('dialog[open]')`)
	click(".sky-c-start")
	wait(`!!document.querySelector('#firstModal:modal') && !!document.querySelector('.sky-c-status.ran')`)
	click(".sky-c-next")
	wait(`document.querySelectorAll('dialog:modal').length === 2`)
	escape()
	wait(`document.activeElement.matches('.sky-c-next') && document.querySelectorAll('dialog:modal').length === 1`)
	click(".sky-c-next")
	wait(`document.querySelectorAll('dialog:modal').length === 2`)
	click(".sky-c-child [data-dialog-close]")
	wait(`document.activeElement.matches('.sky-c-next') && !!document.querySelector('#firstModal:modal')`)
	click(".sky-c-finish")
	wait(`!document.querySelector('#firstModal[open]') && !!document.querySelector('.sky-c-last > dialog:modal')`)
	escape()
	wait(`!document.querySelector('dialog[open]') && document.activeElement.matches('.sky-c-start')`)
	click(".sky-c-start")
	wait(`!!document.querySelector('#firstModal:modal')`)
	escape()
	wait(`document.activeElement.matches('.sky-c-start')`)

	if err := s.Navigate(server.URL + "/" + string(CompileModePreview)); err != nil {
		t.Fatal(err)
	}
	wait(`!!document.querySelector('script[data-wb-wf-preview]') && !window.__wbWorkflow && !document.querySelector('dialog[open]')`)
	// 普通预览即使标记了组件 ID，也不应携带画布专用的弹窗展开规则。
	wait(`(() => {
		document.querySelectorAll('.sky-dlg-wrap').forEach((el, i) => el.dataset.skyId = 'canvas-' + i);
		return !!document.querySelector('.sky-dlg-wrap[data-sky-id] > #firstModal') &&
			!document.querySelector('.sky-c-next').offsetWidth;
	})()`)
	// 画布加载实际编辑样式后，内容在原处可见，焦点可移回弹窗外的按钮。
	wait(`(() => {
		let sheet = document.querySelector('link[href="/static/css/canvas-chrome.css"]');
		if (!sheet) {
			sheet = document.createElement('link');
			sheet.rel = 'stylesheet';
			sheet.href = '/static/css/canvas-chrome.css';
			document.head.append(sheet);
		}
		if (!sheet.sheet || !document.querySelector('.sky-c-next').offsetWidth) return false;
		document.querySelector('.sky-c-start').focus();
		return document.activeElement.matches('.sky-c-start') && !document.querySelector('dialog[open],dialog:modal');
	})()`)
	wait(`(() => {
		document.documentElement.dataset.wbPreview = '1';
		return !document.querySelector('.sky-c-next').offsetWidth && !document.querySelector('dialog[open]');
	})()`)
}
