//go:build uitest

package unit

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"

	"go_wp/pkg/builder"
	"go_wp/pkg/test/browser"
)

// 同一次浏览器运行比较两条编译路径，不跨机器比较字体栅格化结果。
func TestVisitorGuideBrowser(t *testing.T) {
	mux := http.NewServeMux()
	for _, mode := range []builder.CompileMode{builder.CompileModePreview, builder.CompileModePublish} {
		html := visitorGuide(t, mode, false)
		mux.HandleFunc("/"+string(mode), func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, html)
		})
	}
	server := httptest.NewServer(mux)
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	s, err := browser.Open(ctx, browser.Options{Base: server.URL, Headless: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, width := range []int64{320, 375, 768, 1440} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			defer s.CaptureFailure(t)
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			must(s.Do(chromedp.EmulateViewport(width, 900)))
			var preview string
			var pixels []byte
			for _, mode := range []builder.CompileMode{builder.CompileModePreview, builder.CompileModePublish} {
				must(s.Navigate(server.URL + "/" + string(mode)))
				must(s.WaitFor(fmt.Sprintf(`innerWidth===%d && document.fonts.status==='loaded' && document.querySelector('h1')?.innerText.includes('仓库收货指南') && !document.getAnimations().some(a=>a.playState==='running')`, width), 3*time.Second))
				s.CheckVisual(t, "h1", "headline", false)
				s.CheckVisual(t, ".sky-tabs-tab", "label", true)
				layout, err := browser.Eval[string](s, `JSON.stringify(Array.from(document.querySelectorAll('h1,.sky-tabs-tab,#sky-tabs-panel-steps-0'), el => {
					const r=el.getBoundingClientRect(), css=getComputedStyle(el);
					return [el.innerText, r.x+scrollX, r.y+scrollY, r.width, r.height, css.fontSize, css.lineHeight, css.color, css.backgroundColor];
				}))`)
				must(err)
				// 只读提示是预览专属的固定浮层。先校验身份与可见性，再仅从截图中移除这一层。
				notice, err := browser.Eval[string](s, `(() => {
					const nodes=document.querySelectorAll('.sky-preview-notice');
					if (!nodes.length) return 'absent';
					const n=nodes[0];
					if (nodes.length!==1 || !n.offsetHeight || getComputedStyle(n).position!=='fixed') return 'invalid';
					n.style.visibility='hidden'; return 'preview';
				})()`)
				must(err)
				if mode == builder.CompileModePreview && notice != "preview" || mode == builder.CompileModePublish && notice != "absent" {
					t.Fatalf("%s 的只读提示状态不正确：%s", mode, notice)
				}
				shot, err := s.Screenshot()
				must(err)
				if mode == builder.CompileModePreview {
					preview, pixels = layout, shot
				} else {
					name := fmt.Sprintf("guide-%d", width)
					if preview != layout {
						t.Errorf("预览和发布差异：%s / %s", preview, layout)
					}
					quality, err := s.InspectQuality("body", ".sky-tabs-tab, #sky-tabs-panel-steps-0", "")
					must(err)
					if quality.Coverage["space"] < 3 {
						t.Fatal("访客指南缺少页签或正文样本")
					}
					quality.LogQuality(t, "/guide", width, "site", name+".png")
					browser.CheckPixels(t, name, pixels, shot)
					if dir := os.Getenv("GOWP_VISUAL_BASELINE"); dir != "" {
						base, err := os.ReadFile(filepath.Join(dir, name+".png"))
						must(err)
						browser.CheckPixels(t, name+"-history", base, shot)
					} else if dir := os.Getenv("GOWP_TEST_EVIDENCE"); dir != "" {
						browser.SavePNG(t, filepath.Join(dir, "current"), name, shot)
					}
				}
				// 真实指针切到第二项，再用方向键返回，核对用户看到的面板而非仅检查 checked。
				must(s.Click(`label[for="sky-tabs-steps-1"]`, 3*time.Second))
				must(s.WaitFor(`document.querySelector('#sky-tabs-panel-steps-1').offsetHeight>0 && !document.querySelector('#sky-tabs-panel-steps-0').offsetHeight && !document.getAnimations().some(a=>a.playState==='running')`, 3*time.Second))
				s.CheckVisual(t, "input:checked + .sky-tabs-tab", "label", true)
				must(s.Do(chromedp.KeyEvent(kb.ArrowLeft)))
				must(s.WaitFor(`document.activeElement.id==='sky-tabs-steps-0' && document.querySelector('#sky-tabs-panel-steps-0').offsetHeight>0 && !document.querySelector('#sky-tabs-panel-steps-1').offsetHeight`, 3*time.Second))
			}
		})
	}
	if issues := s.Issues(); len(issues) > 0 {
		t.Fatalf("访客页面故障：%+v", issues)
	}
}
