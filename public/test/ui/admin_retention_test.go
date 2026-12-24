//go:build uitest

package ui_test

import (
	"testing"

	"go_wp/pkg/test/browser"
)

// TestAdminRetention 在同一份真实后台文档内反复装卸远端表单和弹窗，避免整页刷新掩盖泄漏。
func TestAdminRetention(t *testing.T) {
	s, _, project, writes := adminBrowser(t)
	for _, scene := range []struct{ kind, path, trigger string }{
		{"抽屉", "/admin/inventory/reasons?project=" + project, `button[data-drawer-open][data-drawer-src^="/admin/inventory/reasons/new"]`},
		{"弹窗", "/admin/dev/ui-kit", `button[data-modal-open="uikit-modal"]`},
	} {
		t.Run(scene.kind, func(t *testing.T) {
			defer s.CaptureFailure(t)
			checkUI(t, s.Navigate(s.BaseURL()+scene.path))
			doc, err := browser.Eval[string](s, `window.__uiProbeDocId`)
			checkUI(t, err)
			var baseline browser.Retention
			for round := 1; round <= 40; round++ {
				checkUI(t, s.Click(scene.trigger, uiWait))
				checkUI(t, s.WaitFor(overlayReady(scene.kind), uiWait))
				if scene.kind == "抽屉" {
					checkUI(t, s.WaitFor(`!!document.querySelector('#admin-drawer-body form input:not([type=hidden])')?.getClientRects().length`, uiWait))
				}
				checkUI(t, closeOverlay(s, scene.kind))
				checkUI(t, s.WaitFor(`document.activeElement===document.querySelector(`+jsString(scene.trigger)+`) && !document.getAnimations().some(a=>a.playState==='running' && a.effect.getTiming().iterations!==Infinity)`, uiWait))
				if round%5 != 0 {
					continue
				}
				current, err := browser.Eval[string](s, `window.__uiProbeDocId`)
				checkUI(t, err)
				if doc == "" || current != doc || writes.Load() != 0 || len(s.Issues()) != 0 {
					t.Fatalf("第 %d 轮出现换页、意外写入或页面错误：%v", round, s.Issues())
				}
				r, err := s.SampleRetention()
				checkUI(t, err)
				t.Logf("resource batch=%d %+v", round, r)
				if round == 5 {
					baseline = r
				} else if r.Nodes-baseline.Nodes > 150 || r.Listeners-baseline.Listeners > 15 || r.Documents > baseline.Documents+1 || r.HeapBytes-baseline.HeapBytes > 2<<20 {
					t.Errorf("第 %d 轮回收后留存超出预算：%+v → %+v", round, baseline, r)
				}
			}
		})
	}
}
