"""只使用本地空白测试页与 Cloudflare 官方公开测试组件，禁止业务数据与第三方站点。"""
import os
import sys
from urllib.parse import urlsplit

from playwright.sync_api import sync_playwright

origin = sys.argv[1]
assert origin.startswith("http://127.0.0.1:")
with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.getenv("GOWP_CHROME", "/usr/bin/google-chrome"),
                                 args=["--disable-background-networking"])
    try:
        ctx = browser.new_context(service_workers="block")
        ctx.route("**/*", lambda r: r.continue_() if r.request.url == origin + "/" or
                  urlsplit(r.request.url)[:2] == ("https", "challenges.cloudflare.com") else r.abort())
        page = ctx.new_page()
        page.set_default_timeout(15000)
        page.on("requestfailed", lambda r: print("组件请求失败", urlsplit(r.url).hostname, r.failure, file=sys.stderr))
        page.goto(origin + "/", wait_until="domcontentloaded")
        page.wait_for_function("typeof window.turnstile?.render === 'function'")
        for action in ("admin_login", "site_login", "register"):
            field = "cf-turnstile-response" if action == "admin_login" else "challenge_token"
            widget = page.evaluate("""([action, field]) => turnstile.render('#target', {
                sitekey: '1x00000000000000000000AA', action, 'response-field-name':field,
            })""", [action, field])
            page.wait_for_function("field => !!document.getElementsByName(field)[0]?.value", arg=field)
            token = page.locator('[name="' + field + '"]').input_value()
            assert token == "XXXX.DUMMY.TOKEN.XXXX", "测试回执与官方约定不一致"
            page.evaluate("id => turnstile.remove(id)", widget)
            print("收到官方测试回执", action)
    finally:
        browser.close()
