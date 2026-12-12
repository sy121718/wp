//go:build uitest

package ui_test

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
	"go_wp/pkg/test/browser"
)

// TestAdminVisualSweep 从实际菜单发现页面。只访问同源后台页面，不点击业务写入口。
func TestAdminVisualSweep(t *testing.T) {
	s, _, _, _ := adminBrowser(t)
	links, err := browser.Eval[[]string](s, `Array.from(new Set(Array.from(document.querySelectorAll('.rail-btn, #subnav a.tree-link, #subnav a.subnav-overview'))
		.map(a=>a.dataset.firstUrl || a.getAttribute('href')).filter(Boolean)
		.map(href=>new URL(href,location.href)).filter(u=>u.origin===location.origin && /^\/admin(\/|$)/.test(u.pathname))
		.map(u=>u.pathname+u.search)))`)
	checkUI(t, err)
	if len(links) == 0 {
		t.Fatal("没有发现菜单页")
	}
	var pages, samples, measured, advice, review, blocks, flagged int
	for _, theme := range []string{"light", "dark"} {
		checkUI(t, s.Do(chromedp.EmulateViewport(1440, 900)))
		current, err := browser.Eval[string](s, `document.documentElement.dataset.theme`)
		checkUI(t, err)
		if current != theme {
			checkUI(t, s.Click(`[data-theme-toggle]`, uiWait))
		}
		checkUI(t, s.WaitFor(`document.documentElement.dataset.theme===`+jsString(theme), uiWait))
		for _, link := range links {
			u, err := url.Parse(link)
			checkUI(t, err)
			t.Run(theme+u.Path, func(t *testing.T) {
				checkUI(t, s.Navigate(s.BaseURL()+link))
				checkUI(t, s.WaitFor(`location.pathname===`+jsString(u.EscapedPath())+` && document.documentElement.dataset.theme===`+jsString(theme)+` && !!document.querySelector('#adminMainContent')`, uiWait))
				pages++
				for _, width := range []int64{1440, 768, 375} {
					t.Run(fmt.Sprint(width), func(t *testing.T) {
						defer s.CaptureFailure(t)
						checkUI(t, s.Do(chromedp.EmulateViewport(width, 900)))
						checkUI(t, s.WaitFor(fmt.Sprintf(`innerWidth===%d && document.fonts.status==='loaded' && !document.getAnimations().some(a=>a.playState==='running' && a.effect.getTiming().iterations!==Infinity)`, width), uiWait))
						// 自动巡检没有页面列数契约，留白异常附截图和尺寸供人工复核。
						const items = ".card, .stat-card, .data-table"
						layout, err := s.InspectLayout("#adminMainContent", items, 0, "")
						checkUI(t, err)
						blocks += layout.Measured
						if len(layout.Errors) > 0 {
							t.Errorf("%dpx 布局错误：%v", width, layout.Errors)
						}
						quality, err := s.InspectQuality("#adminMainContent", items, ".btn-primary")
						checkUI(t, err)
						for _, detail := range layout.Advice {
							quality.Findings = append(quality.Findings, browser.QualityFinding{Category: "space", Rule: "spacing", Target: items, Detail: detail, Level: "review"})
						}
						name := strings.ReplaceAll(t.Name(), "/", "_")
						quality.LogQuality(t, u.Path, width, theme, "layout/"+name+".png")
						if len(quality.Findings) > 0 {
							flagged++
							if dir := os.Getenv("GOWP_TEST_EVIDENCE"); dir != "" {
								png, err := s.Screenshot()
								checkUI(t, err)
								browser.SavePNG(t, filepath.Join(dir, "current", "layout"), name, png)
							}
						}
						n := 0
						for _, group := range []struct{ selector, role string }{
							{"h1.topbar-title, main h2, main h3", "title"},
							{"main label, main button, main a.btn", "label"},
							{"main .stat-value", "headline"},
							{"main p:not(.stat-value), main th, main td", "body"},
						} {
							r, err := s.InspectVisible(group.selector, group.role)
							checkUI(t, err)
							n += r.Measured
							advice += len(r.Advice)
							review += len(r.Review)
							if len(r.Advice)+len(r.Review) > 0 {
								t.Logf("%dpx %s 排版建议=%v 复核=%v", width, group.role, r.Advice, r.Review)
							}
							if len(r.Errors) > 0 {
								t.Errorf("%dpx %s %v", width, group.role, r.Errors)
							}
						}
						if n == 0 {
							t.Errorf("%dpx 没有测得可读文字", width)
						}
						measured += n
						samples++
					})
				}
			})
		}
	}
	t.Logf("菜单页=%d 视口样本=%d 文字实测=%d 排版建议=%d 背景复核=%d", len(links), samples, measured, advice, review)
	t.Logf(`LAYOUT-SWEEP {"samples":%d,"blocks":%d,"flagged":%d}`, samples, blocks, flagged)
	if blocks == 0 {
		t.Fatal("后台未命中任何布局样本")
	}
	if pages != 2*len(links) || samples != 3*pages || len(s.Issues()) != 0 {
		t.Fatalf("巡检未完整通过：发现=%d 完成=%d 采样=%d 故障=%v", len(links), pages, samples, s.Issues())
	}
}
