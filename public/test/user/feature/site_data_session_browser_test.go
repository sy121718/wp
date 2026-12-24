package feature

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"
	"time"

	userhttp "go_wp/internal/module/user/inbound/http"
	"go_wp/pkg/view/ui"
	"go_wp/pkg/web"
)

// TestSiteDataInitialSessionBrowser 在全新浏览器中用真实访客守卫和原生表单提交，只控制测试读取的完成顺序。
func TestSiteDataInitialSessionBrowser(t *testing.T) {
	if os.Getenv("GOWP_ACCOUNT_BROWSER") != "1" {
		t.Skip("设置 GOWP_ACCOUNT_BROWSER=1 运行本机会话并发验收")
	}
	engine := newUserHTTPEnv(t).router
	engine.StaticFS("/assets", http.FS(ui.AssetsFS()))
	engine.GET("/", func(c *web.Ctx) {
		c.Bytes(http.StatusOK, "text/html; charset=utf-8", []byte(`<!doctype html><meta charset="utf-8">
<script defer src="/assets/js/ui/request.js"></script><script defer src="/assets/js/ui/native-form.js"></script><script defer src="/assets/js/ui/site-data.js"></script>
<div data-site-view="visitorSession" data-site-read="/api/site/cart"></div><div data-site-view="visitorSession" data-site-read="/api/site/orders"></div>
<div data-site-view="visitorSession" data-site-read="/api/site/user/session"></div>
<form data-write data-write-session="visitor" data-site-view="visitorSession" data-site-read="/api/site/user/session" method="post" action="/api/site/user/ui/forgot" data-write-target="result" data-write-swap="innerHTML">
<input name="email" value="unregistered@example.invalid"><button>提交</button><div id="result" data-write-result></div></form>`))
	})
	// 两个测试读端点均使用生产访客 CSRF；不需要购物车、订单数据或已有账号。
	for _, path := range []string{"/api/site/cart", "/api/site/orders"} {
		engine.GET(path, userhttp.VisitorCSRFMiddleware(), func(c *web.Ctx) { c.JSON(200, map[string]any{"code": 200, "data": map[string]any{}}) })
	}
	session, reads := make(chan struct{}), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var wait chan struct{}
		switch r.URL.Path {
		case "/fixture/session":
			close(session)
			return
		case "/fixture/reads":
			close(reads)
			return
		case "/api/site/user/session":
			wait = session
		case "/api/site/cart", "/api/site/orders":
			wait = reads
		}
		if wait != nil {
			select {
			case <-wait:
			case <-r.Context().Done():
				return
			}
		}
		engine.ServeHTTP(w, r)
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "python3", "-c", `
import asyncio, os, sys
from urllib.parse import urlsplit
from playwright.async_api import async_playwright, expect
async def run():
    async with async_playwright() as pw:
        browser = await pw.chromium.launch(executable_path=os.getenv('GOWP_CHROME', '/usr/bin/google-chrome'), args=['--no-sandbox'])
        page = await browser.new_page(); page.set_default_timeout(5000)
        session = '/api/site/user/session'; others = ['/api/site/cart', '/api/site/orders']
        started = []; seen = {path: asyncio.Event() for path in [session, *others]}
        def track(req):
            path = urlsplit(req.url).path
            if path in seen: started.append(path); seen[path].set()
        page.on('request', track)
        await page.goto(sys.argv[1]); await asyncio.wait_for(seen[session].wait(), 5)
        early = [p for p in started if p in others]
        async with page.expect_response('**' + session): await page.evaluate("fetch('/fixture/session')")
        # 两个不同的读取都必须在释放任一读取响应前抵达，不能改成全局串行。
        await asyncio.wait_for(asyncio.gather(*(seen[path].wait() for path in others)), 5)
        await page.evaluate("fetch('/fixture/reads')")
        await expect(page.locator('[aria-busy=true]')).to_have_count(0)
        async with page.expect_response('**/api/site/user/ui/forgot') as posted: await page.get_by_role('button').click()
        assert await page.evaluate("typeof window.htmx === 'undefined'")
        assert 'hx-request' not in (await posted.value).request.headers
        status = (await posted.value).status
        print('初始化请求数=%d，提前读取数=%d，首次提交 HTTP %d' % (started.count(session), len(early), status), flush=True)
        assert started.count(session) == 1 and not early and status == 200
        await expect(page.locator('#result [data-user-receipt]')).to_have_count(1)
        await browser.close()
asyncio.run(run())
`, server.URL).CombinedOutput()
	t.Logf("%s", out)
	if err != nil {
		t.Fatalf("混合访客组件的首次会话验收失败：%v", err)
	}
}
