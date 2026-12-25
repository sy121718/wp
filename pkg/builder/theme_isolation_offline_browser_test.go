//go:build uitest

package builder

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go_wp/internal/templates"
	"go_wp/pkg/test/browser"
)

// TestSiteThemeIsolationAndOfflineArtifactBrowser 覆盖 E05（双站点交替覆盖、复位与后台外壳 iframe 隔离）
// 与 E06（静态发布产物经 file:// 离线打开，不含后台脚本或在线主题依赖）。
func TestSiteThemeIsolationAndOfflineArtifactBrowser(t *testing.T) {
	doc := parseTestDocument(t, themeCombinationDoc())
	ctx := fieldContractContext()
	common := []CompileOption{
		WithComponentSet(frontendComponentSet(t)),
		WithUISources(realUISources(t)),
		WithUIStyle(templates.UICSS()),
		WithEnhanceSource(crosscheckEnhanceSource(t)),
		WithCompileMode(CompileModePublish),
		WithContext(t.Context()),
		WithProjectID(ctx.ProjectID),
		WithLanguage(ctx.Lang),
		WithLocaleLinks(ctx.Locales),
		WithCurrentPath("/theme"),
	}

	buildTheme := func(id, primary, radius string) *ThemeSettings {
		ts := themeCombinationSettings()
		ts.ThemeID = id
		ts.Colors.Primary = primary
		ts.Button.Background = primary
		ts.Button.Radius = radius
		return ts
	}

	compileHTML := func(label string, ts *ThemeSettings) string {
		t.Helper()
		cp, err := Compile(doc, append(append([]CompileOption(nil), common...), WithThemeSettings(ts))...)
		if err != nil {
			t.Fatalf("%s 编译失败: %v", label, err)
		}
		return renderOrFatal(t, cp)
	}

	htmlA := compileHTML("site-a-override", buildTheme("site-a", "#dc2626", "20px"))
	htmlB := compileHTML("site-b-default", buildTheme("site-b", "#1d4ed8", "12px"))
	htmlAReset := compileHTML("site-a-reset", buildTheme("site-a", "#1d4ed8", "12px"))

	// E06: 检查生成物静态 HTML 不包含后台脚本、画布包或外部主题样式/脚本。
	for name, html := range map[string]string{"site-a": htmlA, "site-b": htmlB, "site-a-reset": htmlAReset} {
		for _, bad := range []string{"admin-ui.bundle", "editor-app/", "data-write-host", `href="https://fonts.googleapis.com`, `<script src="http`} {
			if strings.Contains(html, bad) {
				t.Fatalf("E06 %s 静态产物不应包含 %q", name, bad)
			}
		}
	}

	shellHTML := `<!doctype html>
<html lang="zh-CN">
<head><meta charset="utf-8"><style>:root { --c-primary: #18181b; } #shell-probe { color: var(--c-primary); }</style></head>
<body>
  <div id="shell-probe">后台外壳</div>
  <iframe id="preview-a" src="/site-a.html" width="800" height="400"></iframe>
</body>
</html>`

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(shellHTML))
	})
	mux.HandleFunc("/site-a.html", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(htmlA))
	})
	mux.HandleFunc("/site-b.html", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(htmlB))
	})
	mux.HandleFunc("/site-a-reset.html", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(htmlAReset))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	ctxB, cancelB := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancelB()
	s, err := browser.Open(ctxB, browser.Options{Base: srv.URL, Headless: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Navigate(srv.URL + "/"); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`!!document.getElementById('preview-a').contentDocument?.querySelector('a,button')`, 5*time.Second); err != nil {
		t.Fatal("iframe 预览未就绪:", err)
	}

	// E05: 外壳主色不受站点 A 覆盖污染；iframe 内站点 A 命中覆盖色与圆角。
	shellColor, err := browser.Eval[string](s, `getComputedStyle(document.getElementById('shell-probe')).color`)
	if err != nil || shellColor != "rgb(24, 24, 27)" {
		t.Fatalf("E05 后台外壳主色被站点覆盖污染: %q %v", shellColor, err)
	}
	siteABtn, err := browser.Eval[string](s, `(() => {
		const el = Array.from(document.getElementById('preview-a').contentDocument.querySelectorAll('a,button')).find(x => x.textContent.trim() === '主要操作');
		const st = el.ownerDocument.defaultView.getComputedStyle(el);
		return st.backgroundColor + '|' + st.borderTopLeftRadius;
	})()`)
	if err != nil || siteABtn != "rgb(220, 38, 38)|20px" {
		t.Fatalf("E05 站点 A 覆盖未生效: %q %v", siteABtn, err)
	}

	// E05: 切换站点 B（默认）不受站点 A 影响。
	if err := s.Navigate(srv.URL + "/site-b.html"); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`!!document.querySelector('h1')`, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	siteBBtn, err := browser.Eval[string](s, `(() => {
		const el = Array.from(document.querySelectorAll('a,button')).find(x => x.textContent.trim() === '主要操作');
		const st = getComputedStyle(el);
		return st.backgroundColor + '|' + st.borderTopLeftRadius;
	})()`)
	if err != nil || siteBBtn != "rgb(29, 78, 216)|12px" {
		t.Fatalf("E05 站点 B 默认主题被站点 A 污染: %q %v", siteBBtn, err)
	}

	// E05: 站点 A 复位后恢复默认值。
	if err := s.Navigate(srv.URL + "/site-a-reset.html"); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`!!document.querySelector('h1')`, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	siteAResetBtn, err := browser.Eval[string](s, `(() => {
		const el = Array.from(document.querySelectorAll('a,button')).find(x => x.textContent.trim() === '主要操作');
		const st = getComputedStyle(el);
		return st.backgroundColor + '|' + st.borderTopLeftRadius;
	})()`)
	if err != nil || siteAResetBtn != "rgb(29, 78, 216)|12px" {
		t.Fatalf("E05 站点 A 复位后未恢复默认值: %q %v", siteAResetBtn, err)
	}

	// E06: 落盘临时目录并以 file:// 离线打开，验证正文可读、按钮主题样式内联生效、零外站网络请求。
	tmpFile := filepath.Join(t.TempDir(), "site-a.html")
	if err := os.WriteFile(tmpFile, []byte(htmlA), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Navigate("file://" + tmpFile); err != nil {
		t.Fatal("E06 离线 file:// 打开失败:", err)
	}
	if err := s.WaitFor(`document.querySelector('h1')?.textContent.includes('主题组合验收')`, 5*time.Second); err != nil {
		t.Fatal("E06 离线打开正文不可读:", err)
	}
	offlineBtn, err := browser.Eval[string](s, `(() => {
		const el = Array.from(document.querySelectorAll('a,button')).find(x => x.textContent.trim() === '主要操作');
		const st = getComputedStyle(el);
		return st.backgroundColor + '|' + st.borderTopLeftRadius;
	})()`)
	if err != nil || offlineBtn != "rgb(220, 38, 38)|20px" {
		t.Fatalf("E06 离线产物样式未自包含: %q %v", offlineBtn, err)
	}
	extCount, err := browser.Eval[int](s, `performance.getEntriesByType('resource').filter(e => /^https?:/.test(e.name)).length`)
	if err != nil || extCount != 0 {
		t.Fatalf("E06 离线产物不应发起在线 HTTP/HTTPS 请求，实际 %d %v", extCount, err)
	}
}
