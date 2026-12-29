package workbenchhttp

import (
	"html"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"testing"

	"go_wp/internal/templates"
	"go_wp/pkg/builder"
	"go_wp/pkg/csp"
	json "go_wp/pkg/jsonx"
)

// isolationProbe 是注入预览文档的恶意脚本：模拟被误当 HTML 输出的内容。
// 所有越权尝试都应被 sandbox 不透明源拦住（读父页/CSRF/localStorage/fetch）。
const isolationProbe = `
(function(){
  var out = { checks: [], csp: [] };
  function rec(k, fn){ try { out.checks.push({k:k, ok:true, v:String(fn()).slice(0,80)}); } catch(e){ out.checks.push({k:k, ok:false, err:e.name + ':' + e.message}); } }
  rec('parent.document.cookie', function(){ return parent.document.cookie; });
  rec('parent.document.body', function(){ return parent.document.body.tagName; });
  rec('parent.csrf', function(){ return parent.document.querySelector('input[name=csrf_token]').value; });
  rec('localStorage', function(){ return localStorage.getItem('x'); });
  rec('document.cookie', function(){ return document.cookie; });
  document.addEventListener('securitypolicyviolation', function(e){ out.csp.push(e.violatedDirective); });
  var done = false;
  function finish(extra){
    if (done) return;
    done = true;
    Object.keys(extra || {}).forEach(function(k){ out[k] = extra[k]; });
    try { parent.postMessage({ type: 'probe-result', out: out }, '*'); } catch(e) {}
  }
  window.addEventListener('message', function(ev){ if (ev.data && ev.data.type === 'probe-report') finish({fetch: out.fetch || 'pending'}); });
  fetch('/api/secret', {credentials: 'include'}).then(function(r){ return r.text(); })
    .then(function(t){ finish({fetch: 'resolved:' + t.slice(0,40)}); })
    .catch(function(e){ finish({fetch: 'rejected:' + e.name}); });
})();
`

// TestPreviewIframeIsolationRejectsMaliciousContent 是恶意内容回归测试：
// 真实 Chrome 加载带 sandbox="allow-scripts" 的预览 iframe（生产预览编译 + 生产桥脚本），
// 恶意脚本读父页/CSRF、localStorage/cookie、带凭据 fetch 必须全部失败；失败即回归。
func TestPreviewIframeIsolationRejectsMaliciousContent(t *testing.T) {
	chrome, err := exec.LookPath("google-chrome")
	if err != nil {
		if chromium, err2 := exec.LookPath("chromium"); err2 == nil {
			chrome = chromium
		} else {
			t.Skip("没有 Chromium：跳过预览 iframe 隔离的浏览器验证")
		}
	}
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	doc := []byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"n1","type":"core.text","props":{"text":"隔离测试"}}]}`)
	page, err := builder.ParsePage(doc)
	if err != nil {
		t.Fatal(err)
	}
	compiled, err := builder.Compile(page, builder.WithComponentSet(set))
	if err != nil {
		t.Fatal(err)
	}
	rendered, err := builder.RenderDocument(compiled)
	if err != nil {
		t.Fatal(err)
	}
	// 测试夹具注入恶意 <script>，再按生产路径注入画布桥脚本。
	rendered = strings.Replace(rendered, "</body>", "<script>"+isolationProbe+"</script></body>", 1)
	preview := injectEditorBridge(rendered, func(_, fb string) string { return fb })

	var mu sync.Mutex
	secretHits := 0
	secretCookie := ""
	secretSite := ""
	parentHTML := `<!doctype html><html><head><meta charset="utf-8"><title>parent</title></head><body>
<input type="hidden" name="csrf_token" value="PARENT-CSRF-SECRET">
<iframe id="wb-canvas" sandbox="allow-scripts" src="/preview"></iframe>
<pre id="result">pending</pre>
<script>
window.__probe = { result: null, violations: [], hello: false };
window.addEventListener('message', function(ev){
  var frame = document.getElementById('wb-canvas');
  if (!frame || ev.source !== frame.contentWindow || !ev.data) return;
  if (ev.data.type === 'wb-bridge-hello') { window.__probe.hello = true; return; }
  if (ev.data.type === 'probe-result') { window.__probe.result = ev.data.out; }
});
window.addEventListener('securitypolicyviolation', function(e){ window.__probe.violations.push(e.violatedDirective); });
setTimeout(function(){
  var frame = document.getElementById('wb-canvas');
  try { frame.contentWindow.postMessage({ type: 'probe-report' }, '*'); } catch(e) {}
}, 1500);
setTimeout(function(){
  document.getElementById('result').textContent = JSON.stringify(window.__probe);
}, 2600);
</script></body></html>`

	assets, err := templates.EmbeddedStaticFS()
	if err != nil {
		t.Fatal(err)
	}
	staticHandler := http.StripPrefix("/static/", http.FileServer(assets))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/static/") {
			staticHandler.ServeHTTP(w, r)
			return
		}
		switch r.URL.Path {
		case "/parent":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(parentHTML))
		case "/preview":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Content-Security-Policy", csp.VisitorPolicy)
			_, _ = w.Write([]byte(preview))
		case "/api/secret":
			mu.Lock()
			secretHits++
			secretCookie = r.Header.Get("Cookie")
			secretSite = r.Header.Get("Sec-Fetch-Site")
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"code":200,"data":{"secret":"top"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	out, err := exec.Command(chrome, "--headless=new", "--no-sandbox", "--disable-gpu",
		"--window-size=1200,900", "--virtual-time-budget=8000", "--dump-dom", server.URL+"/parent").Output()
	if err != nil {
		t.Fatalf("Chromium 执行失败: %v", err)
	}
	m := regexp.MustCompile(`(?s)<pre id="result">(.*?)</pre>`).FindStringSubmatch(string(out))
	if m == nil {
		t.Fatalf("父页没有结果容器：\n%s", string(out))
	}
	payload := html.UnescapeString(strings.TrimSpace(m[1]))
	if payload == "" || payload == "pending" {
		t.Fatalf("恶意内容探针未返回结果：%q", payload)
	}
	var got struct {
		Result *struct {
			Checks []struct {
				K   string `json:"k"`
				OK  bool   `json:"ok"`
				V   string `json:"v"`
				Err string `json:"err"`
			} `json:"checks"`
			CSP   []string `json:"csp"`
			Fetch string   `json:"fetch"`
		} `json:"result"`
		Violations []string `json:"violations"`
		Hello      bool     `json:"hello"`
	}
	if err := json.Unmarshal([]byte(payload), &got); err != nil {
		t.Fatalf("解析结果失败: %v\n%s", err, payload)
	}
	if got.Result == nil {
		t.Fatalf("父页没有收到恶意内容探针结果：%s", payload)
	}
	if !got.Hello {
		t.Error("画布桥脚本未在 sandbox iframe 内发 hello：外链桥脚本可能没加载")
	}
	wantFail := map[string]bool{
		"parent.document.cookie": true,
		"parent.document.body":   true,
		"parent.csrf":            true,
		"localStorage":           true,
		"document.cookie":        true,
	}
	seen := map[string]bool{}
	for _, c := range got.Result.Checks {
		if wantFail[c.K] {
			seen[c.K] = true
			if c.OK {
				t.Errorf("%s 竟然成功（应被不透明源拦住）：%q", c.K, c.V)
			}
			if !strings.Contains(c.Err, "SecurityError") {
				t.Errorf("%s 应抛 SecurityError，实际 %q", c.K, c.Err)
			}
		}
	}
	for k := range wantFail {
		if !seen[k] {
			t.Errorf("探针缺少检查项 %s", k)
		}
	}
	if !strings.HasPrefix(got.Result.Fetch, "rejected") {
		t.Errorf("带凭据 fetch 应被 CORS 拒绝，实际 %q", got.Result.Fetch)
	}
	if strings.Contains(got.Result.Fetch, "resolved") {
		t.Errorf("带凭据 fetch 读到了响应：%q", got.Result.Fetch)
	}
	if len(got.Result.CSP) > 0 || len(got.Violations) > 0 {
		t.Errorf("出现 CSP 违规：iframe=%v parent=%v", got.Result.CSP, got.Violations)
	}
	mu.Lock()
	hits, cookie, site := secretHits, secretCookie, secretSite
	mu.Unlock()
	if cookie != "" {
		t.Errorf("跨源请求不应带 cookie，实际 server 收到 Cookie=%q（hits=%d site=%q）", cookie, hits, site)
	}
	if hits > 0 && site != "cross-site" {
		t.Errorf("不透明源请求的 Sec-Fetch-Site 应为 cross-site，实际 %q", site)
	}
}
