//go:build uitest

package builder

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/chromedp/chromedp"

	"go_wp/internal/templates"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/test/browser"
)

func TestCatalogExplorerViewportBrowser(t *testing.T) {
	cp := crosscheckCompile(t, frontendComponentSet(t), []*core.Node{
		probeNode("layout", "core.catalogExplorer", `{"defaultCols":"3","showSaleOnly":true,"showPriceFilter":true}`),
	}, WithCompileMode(CompileModePublish), WithUISources(realUISources(t)), WithUIStyle(templates.UICSS()))
	body := []byte(renderOrFatal(t, cp))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(body)
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	s, err := browser.Open(ctx, browser.Options{Base: server.URL, Headless: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	const measure = `(() => {
		const host = document.querySelector('[data-catalog-explorer]');
		const choices = Array.from(host.querySelectorAll('[data-ce-view]'));
		const pressed = choices.filter(b => b.getAttribute('aria-pressed') === 'true');
		const visible = choices.filter(b => b.getClientRects().length);
		const columns = getComputedStyle(host.querySelector('[data-ce-grid]')).gridTemplateColumns.split(' ').length;
		if (pressed.length!==1 || !pressed[0].classList.contains('is-active') || !visible.includes(pressed[0])) return '选中状态错误';
		const active=getComputedStyle(pressed[0]), idle=getComputedStyle(visible.find(btn=>btn!==pressed[0]));
		if (active.backgroundColor===idle.backgroundColor || active.color===idle.color) return '当前列数与其他按钮无视觉差异';
		if (visible.some(btn => btn.getBoundingClientRect().width<34 || btn.getBoundingClientRect().height<32)) return '列数按钮过窄';
		if (document.documentElement.scrollWidth > innerWidth+1) return '横向溢出';
		return [visible.map(b=>b.dataset.ceView).join(','), pressed[0].dataset.ceView, columns].join('/');
	})()`
	for i, step := range []struct {
		width       int64
		click, want string
	}{
		{375, "", "1,2,list/1/1"},
		{375, "2", "1,2,list/2/2"},
		{375, "list", "1,2,list/list/1"},
		{768, "", "1,2,list/list/1"},
		{768, "2", "1,2,list/2/2"},
		{1440, "", "2,3,4,list/2/2"},
		{1440, "4", "2,3,4,list/4/4"},
		{768, "", "1,2,list/2/2"},
		{375, "", "1,2,list/1/1"},
		{1440, "", "2,3,4,list/4/4"},
	} {
		if err := s.Do(chromedp.EmulateViewport(step.width, 920)); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			if err := s.Navigate(server.URL); err != nil {
				t.Fatal(err)
			}
			const compact = `(() => {
				const filter = document.querySelector('[data-ce-drawer-open]').getBoundingClientRect();
				const sort = document.querySelector('[data-ce-sort]').getBoundingClientRect();
				return sort.width > 0 && filter.width > 0 && sort.right <= filter.left &&
					Math.abs(sort.top - filter.top) < 2 && !document.querySelector('.sky-ce-cols').offsetWidth &&
					!document.querySelector('[data-ce-panel]').offsetWidth;
			})()`
			if err := s.WaitFor(compact, 3*time.Second); err != nil {
				t.Fatalf("手机端初始应仅显示同排排序和筛选入口: %v", err)
			}
			for _, order := range []string{"price-asc", "price-desc"} {
				if err := s.Click("[data-ce-price-sort]", 3*time.Second); err != nil {
					t.Fatal(err)
				}
				if err := s.WaitFor(`document.querySelector('[data-ce-sort]').value===`+jsq(order), 3*time.Second); err != nil {
					t.Fatalf("价格排序未切换到 %s: %v", order, err)
				}
			}
			click := func(selector string) {
				t.Helper()
				if err := s.Click(selector, 3*time.Second); err != nil {
					t.Fatal(err)
				}
			}
			click("[data-ce-drawer-open]")
			click("[data-ce-filter=cat]")
			if err := s.WaitFor(`document.querySelector('[data-ce-count]').textContent==='6' &&
				document.querySelector('[data-ce-apply]').textContent.includes('2') &&
				document.querySelectorAll('[data-ce-item]:not([hidden])').length===6`, 3*time.Second); err != nil {
				t.Fatalf("选择时应只预览，原结果应保持: %v", err)
			}
			click("[data-ce-apply]")
			if err := s.WaitFor(`document.querySelector('[data-ce-count]').textContent==='2' &&
				document.querySelector('[data-ce-filter-count]').textContent==='1' &&
				document.querySelectorAll('[data-ce-item]:not([hidden])').length===2`, 3*time.Second); err != nil {
				t.Fatalf("应用后计数和卡片不一致: %v", err)
			}
			click("[data-ce-drawer-open]")
			click("[data-ce-reset]")
			click("[data-ce-apply]")
			click("[data-ce-drawer-open]")
		}
		if step.click != "" {
			if err := s.Click(fmt.Sprintf(`[data-ce-view="%s"]`, step.click), 3*time.Second); err != nil {
				t.Fatal(err)
			}
		}
		if err := s.WaitFor(measure+"==="+jsq(step.want), 3*time.Second); err != nil {
			got, _ := browser.Eval[string](s, measure)
			t.Fatalf("操作 %d 宽度 %d 应为 %q，实为 %q: %v", i, step.width, step.want, got, err)
		}
	}
}
