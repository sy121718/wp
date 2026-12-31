//go:build uitest

package templates

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"

	"go_wp/pkg/test/browser"
	factory "go_wp/public/lang"
)

// TestConsoleThemeBrowser 用真实中英模板验证四个入口的布局、主题偏好及画布隔离。
func TestConsoleThemeBrowser(t *testing.T) {
	for _, lang := range []string{"zh-CN", "en-US"} {
		t.Run(lang, func(t *testing.T) { checkConsoleLocale(t, lang) })
	}
}

func checkConsoleLocale(t *testing.T, lang string) {
	// 单独运行时没有业务库的翻译缓存。直接绑定真实出厂词库，避免英文用例沿用中文兜底。
	seed, err := factory.Load()
	if err != nil {
		t.Fatal(err)
	}
	translateFor := func(code string) func(string, string) string {
		return func(key, fallback string) string {
			if e, ok := seed.Lookup(code, key); ok {
				return e.Value
			}
			return fallback
		}
	}
	tr := translateFor(lang)
	set := newAdminTitleSet(t)
	// 工作台脚本使用 editor_texts.html 独立读取 tFor，不能只替换页面的 t。
	set.AddGlobal("tFor", translateFor)
	mux := http.NewServeMux()
	assets, err := EmbeddedStaticFS()
	if err != nil {
		t.Fatal(err)
	}
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(assets)))
	// 保留真实编辑器入口，只替换夹具所需的业务数据。
	mux.HandleFunc("/api/media/category/tree", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"code":200,"data":[]}`)
	})
	mux.HandleFunc("/api/media/list", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"code":200,"data":{"list":[],"total":0}}`)
	})
	mux.HandleFunc("POST /workbench/outline", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<ul><li class="wb-node" role="treeitem" data-id="n1">页面正文</li></ul>`)
	})
	mux.HandleFunc("POST /workbench/inspector", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<div data-wb-section="content"><div class="wb-field"><label for="demo-text">%s</label><input id="demo-text" data-wb-path="text" data-wb-kind="text" value="页面正文"></div></div>`, tr("wbSys014", "文本"))
	})
	mux.HandleFunc("/test.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		fmt.Fprint(w, `<svg xmlns="http://www.w3.org/2000/svg" width="84" height="40"><rect width="84" height="40" fill="#f5f5f5"/><text x="18" y="26" fill="#242424">1234</text></svg>`)
	})
	mux.HandleFunc("/events", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("/fragment", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<button type="button" id="fragment-button" class="btn btn-primary">%s</button><span class="badge badge-success">%s</span><span class="badge badge-warning">%s</span><span class="badge badge-danger">%s</span>`,
			tr("wbFlowConfirm", "确认"), tr("statusOk", "成功"), tr("opCount", "待处理"), tr("statusFailed", "失败"))
	})
	mux.HandleFunc("/workbench/preview", func(w http.ResponseWriter, r *http.Request) {
		mode := "light"
		if r.URL.Query().Get("scheme") == "dark" {
			mode = "dark"
		}
		fmt.Fprintf(w, `<!doctype html><html data-theme="%s" style="--sky-c-primary:green"><head><title>站点预览</title><link rel="stylesheet" href="/static/css/canvas-chrome.css"></head><body>
		<p data-sky-id="n1">页面正文</p><script src="/static/js/workbench/editor_bridge.js"></script>
		<script>const id=performance.timeOrigin;window.addEventListener('message', e=>{
		    if(e.data?.type==='wb-tool-palette')parent.postMessage({probe:true,id,
		        line:getComputedStyle(document.querySelector('[data-wb-chrome-root] .wb-drop-indicator')).getPropertyValue('--wb-line'),
		        siteLine:getComputedStyle(document.querySelector('[data-sky-id]')).getPropertyValue('--wb-line'),site:getComputedStyle(document.body).getPropertyValue('--sky-c-primary'),mode:document.documentElement.dataset.theme,
		        prefersDark:matchMedia('(prefers-color-scheme: dark)').matches},'*')
		})</script></body></html>`, mode)
	})
	entries := []struct{ path, name, selector, key string }{
		{"/login", "admin/login", "#login-submit", "loginSubmit"},
		{"/admin", "admin/system/roles", "#role-filter-keyword", "rolePhKeyword"},
		{"/kit", "admin/system/ui_kit", `[data-modal-open="uikit-modal"]`, "uiKitModalOpen"},
		{"/wb", "workbench/layout", "#wb-save-draft", "wbActSaveDraft"},
	}
	for _, entry := range entries {
		path, name := entry.path, entry.name
		data := adminTitleData(tr, lang)
		data["editorLang"] = lang
		data["jsVer"], data["title"], data["isBlock"], data["pageId"] = "test", tr("uiKitParts", "插槽部件"), false, "test"
		data["document"] = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"n1","type":"core.text","props":{"text":"页面正文"}}]}`
		data["meta"], data["schemas"] = `{"pageId":"test","projectId":"test","draftPath":"/demo","version":1}`, `[]`
		data["previewURL"] = "/workbench/preview?editor=1"
		data["captcha_image"], data["captcha_id"] = "/test.png", "test"
		data["StreamURL"] = "/events"
		html, err := render(t, set, name, data)
		if err != nil {
			t.Fatal(err)
		}
		// 在首个样式表前留存模式，避免只看到异步修正后的结果。
		html = strings.Replace(html, `<link rel="stylesheet"`, `<script>window.firstMode=document.documentElement.dataset.theme;window.probe=null;
		window.addEventListener('message',e=>{if(e.data?.probe)window.probe=e.data})</script><link rel="stylesheet"`, 1)
		if path == "/admin" {
			html = strings.Replace(html, `</main>`, `<button type="button" id="load-theme-fragment" class="btn" data-read-src="/fragment" data-read-target="#theme-fragment" data-read-swap="innerHTML">加载</button><div id="theme-fragment"></div></main>`, 1)
		}
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, html) })
	}
	srv := httptest.NewServer(mux)
	defer srv.Close()
	s := openRound2Browser(t, srv.URL)
	wait := func(expr string) {
		t.Helper()
		if err := s.WaitFor(expr, 3*time.Second); err != nil {
			details, diagnosticErr := browser.Eval[string](s, `JSON.stringify([location.pathname,document.documentElement.dataset,window.probe,innerWidth,document.documentElement.scrollWidth,Array.from(document.querySelectorAll('.wb-topbar, .wb-topbar-right, .wb-canvas-toolbar, .wb-canvas-toolbar > *, [data-theme-toggle]')).map(el=>[el.className,el.getBoundingClientRect().right,el.scrollWidth])])`)
			if diagnosticErr != nil {
				t.Fatalf("%s: %v，浏览器诊断失败 %v", expr, err, diagnosticErr)
			}
			t.Fatalf("%s: %v %s", expr, err, details)
		}
	}
	step := func(expr string) {
		t.Helper()
		if _, err := browser.Eval[any](s, expr); err != nil {
			t.Fatal(err)
		}
	}
	click := func(selector string) {
		t.Helper()
		if err := s.Click(selector, 3*time.Second); err != nil {
			t.Fatal(err)
		}
	}
	for _, entry := range entries {
		path := entry.path
		expected := tr(entry.key, "")
		zh, hasZH := seed.Lookup("zh-CN", entry.key)
		en, hasEN := seed.Lookup("en-US", entry.key)
		if !hasZH || !hasEN || expected == "" || expected == entry.key || zh.Value == en.Value {
			t.Fatalf("未加载真实双语词条 %s (%s)", entry.key, expected)
		}
		if err := s.Navigate(srv.URL + path); err != nil {
			t.Fatal(err)
		}
		wait(`document.documentElement.dataset.uiSkin==='material3' && !!window.WBUI?.theme`)
		if path == "/login" {
			wait(`firstMode==='light'`)
			step(`localStorage.setItem('theme','light')`)
		} else {
			wait(`firstMode==='dark'`)
			click(`[data-theme-toggle]`)
		}
		if path == "/wb" {
			wait(fmt.Sprintf(`document.getElementById('wb-status')?.textContent === %q &&
                document.getElementById('wb-device-label')?.textContent === %q`, tr("wbStReady", ""), tr("wbSys228", "")))
			wait(`!!window.__wb?.doc?.root?.length && probe?.line==='#08633e' && probe.mode==='light' && probe.site==='green' && probe.siteLine===''`)
		}
		for _, mode := range []string{"light", "dark"} {
			if mode == "dark" {
				click(`[data-theme-toggle]`)
			}
			wait(fmt.Sprintf(`document.querySelector('[data-theme-toggle]').getAttribute('aria-pressed')==='%t' && document.documentElement.dataset.theme==='%s' && localStorage.theme==='light'`, mode == "dark", mode))
			if path == "/admin" {
				click(`#load-theme-fragment`)
				wait(`!!document.querySelector('#fragment-button') && getComputedStyle(document.querySelector('#fragment-button')).backgroundColor ===
				    (document.documentElement.dataset.theme === 'dark' ? 'rgb(244, 244, 245)' : 'rgb(22, 22, 23)')`)
				wait(`(() => {
				    const luminance = color => color.match(/\d+/g).slice(0,3).reduce((sum,c,i) => {
				        const p=Number(c)/255;
				        return sum+[.2126,.7152,.0722][i]*(p<=.04045 ? p/12.92 : ((p+.055)/1.055)**2.4);
				    },0);
				    return [...document.querySelectorAll('#theme-fragment > *')].every(el=>{
				        const css = getComputedStyle(el);
				        const a=luminance(css.color), b=luminance(css.backgroundColor);
				        return (Math.max(a,b)+.05)/(Math.min(a,b)+.05)>=4.5;
				    });
				})()`)
			} else if path == "/kit" {
				click(`[data-modal-open="uikit-modal"]`)
				wait(`document.getElementById('uikit-modal').open && getComputedStyle(document.getElementById('uikit-modal')).backgroundColor ===
				    (document.documentElement.dataset.theme === 'dark' ? 'rgb(42, 42, 46)' : 'rgb(255, 255, 255)')`)
				click(`#uikit-modal [data-modal-close]`)
				wait(`!document.getElementById('uikit-modal').open`)
			}
			for _, width := range []int64{1440, 768, 375} {
				if err := s.Do(chromedp.EmulateViewport(width, 900)); err != nil {
					t.Fatal(err)
				}
				// 字体加载、响应式断点、弹窗退出动画都可能迟于视口变更。
				wait(`document.fonts.status==='loaded' && document.getAnimations().every(a=>a.playState!=='running' || a.effect?.getTiming().iterations===Infinity)`)
				metrics, err := browser.Eval[string](s, fmt.Sprintf(`(() => {
                    const root = document.documentElement;
                    const target = document.querySelector(%q);
                    const toggle = document.querySelector('[data-theme-toggle]');
                    const visible = el => {
                        if (!el || el.matches(':disabled') || el.closest('[hidden],[inert]')) return false;
                        const css = getComputedStyle(el), r = el.getBoundingClientRect();
                        if (css.visibility !== 'visible' || css.opacity === '0' ||
                            r.width <= 0 || r.height <= 0 || r.left < 0 || r.right > innerWidth ||
                            r.top < 0 || r.bottom > innerHeight) return false;
                        return el.contains(document.elementFromPoint(r.x+r.width/2,r.y+r.height/2));
                    };
                    const text = (target?.placeholder || target?.textContent || '').trim();
                    const valid = innerWidth === %d && root.lang === %q && root.dataset.theme === %q &&
                        root.scrollWidth <= root.clientWidth && document.body.scrollWidth <= root.clientWidth &&
                        text === %q && visible(target) && visible(toggle);
                    if (valid) return '';
                    return JSON.stringify({lang:root.lang,mode:root.dataset.theme,text,
                        width:[innerWidth,root.clientWidth,root.scrollWidth,document.body.scrollWidth],
                        target:target?.getBoundingClientRect(),toggle:toggle?.getBoundingClientRect(),
                        targetVisible:visible(target),toggleVisible:visible(toggle)});
                })()`, entry.selector, width, lang, mode, expected))
				if err != nil {
					t.Fatal(err)
				}
				if metrics != "" {
					t.Errorf("%s %s %s %d 布局或语言错误（预期 %s）%s", lang, path, mode, width, expected, metrics)
				} else {
					t.Logf("通过 %s %s %s %d %s", lang, path, mode, width, expected)
				}
				if dir := os.Getenv("GOWP_THEME_SHOTS"); dir != "" {
					png, err := s.Screenshot()
					if err != nil {
						t.Fatal(err)
					}
					if err = os.WriteFile(filepath.Join(dir, fmt.Sprintf("%s-%s-%s-%d.png", lang, path[1:], mode, width)), png, 0600); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
	}
	wait(`probe?.line==='#86e6b2' && probe.mode==='light' && probe.site==='green' && probe.siteLine===''`)
	// 构造真实未保存快照，取消 fixture 无法处理的定时落库，切换不得重新安排保存。
	step(`__wb.select('n1', {scroll:false}); __wb.snapshot(); clearTimeout(__wb._autoSaveTimer); delete __wb._autoSaveTimer;
	    window.beforeTheme = JSON.stringify([__wb.doc,__wb.selectedId,__wb.undoStack,__wb.saveState,probe.id,probe.prefersDark]);`)
	click(`[data-theme-toggle]`)
	wait(`probe.line==='#08633e' && JSON.stringify([__wb.doc,__wb.selectedId,__wb.undoStack,__wb.saveState,probe.id,probe.prefersDark])===beforeTheme && !__wb._autoSaveTimer && probe.site==='green' && probe.siteLine===''`)
	// 同源文档触发真实 storage 通知；站点深色画布与宿主明暗交叉验证。
	step(`window.firstId=probe.id; window.peer=document.createElement('iframe'); peer.hidden=true; peer.src='/login'; document.body.append(peer);`)
	wait(`window.peer.contentWindow.WBUI?.theme?.current()==='light'`)
	step(`document.getElementById('wb-canvas').src='/workbench/preview?editor=1&scheme=dark';`)
	wait(`probe.id!==firstId && probe.mode==='dark' && probe.line==='#08633e' && probe.site==='green' && probe.siteLine===''`)
	step(`window.firstId=probe.id; window.firstMedia=probe.prefersDark; peer.contentWindow.WBUI.theme.apply('dark');`)
	wait(`probe.line==='#86e6b2' && probe.id===firstId && probe.site==='green' && probe.siteLine==='' && probe.mode==='dark' && probe.prefersDark===firstMedia && WBUI.theme.current()==='dark' && localStorage.theme==='light'`)
	assertNoRuntimeIssues(t, s)
}
