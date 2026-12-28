"""真实发布页仅在当前标签页明确同意时记录，换页由服务端重验，清空后不恢复。"""
import os
import sys
from urllib.parse import urlsplit
from playwright.sync_api import sync_playwright, expect

origin = sys.argv[1]
with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.getenv("GOWP_CHROME", "/usr/bin/google-chrome"),
                                 args=["--no-sandbox", "--disable-background-networking"])
    ctx = browser.new_context(viewport={"width": 390, "height": 900}, locale="zh-CN")
    ctx.route("**/*", lambda route: route.continue_() if urlsplit(route.request.url).netloc == urlsplit(origin).netloc else route.abort())
    page = ctx.new_page()
    page.set_default_timeout(6000)
    errors, calls = [], []
    endpoint = origin + "/api/site/cart/ui/recent"
    page.on("pageerror", lambda e: errors.append(str(e)))
    page.on("request", lambda r: calls.append(r.url) if r.url == endpoint else None)
    page.goto(origin + "/shop", wait_until="networkidle")
    panel = page.locator('[data-component-instance="buy"] [data-recent-form]')
    start = panel.locator('[data-recent-enable]')
    clear = panel.locator('[data-recent-clear]')
    expect(start).to_be_enabled()
    expect(page.locator('[data-component-instance="copy-buy"] [data-recent-form]')).to_have_count(0)
    assert not calls, calls
    with page.expect_response(endpoint) as response:
        start.click()
    assert response.value.status == 200, response.value.text()
    expect(clear).to_be_visible()
    expect(panel.locator('li')).to_have_count(1)
    expect(panel.locator('a')).to_have_attribute('href', '/products/browser-0')
    expect(page.locator('[data-recent-form] [data-recent-record]')).to_have_count(2)
    page.reload(wait_until="networkidle")
    expect(clear).to_be_visible()
    expect(panel.locator('li')).to_have_count(1)
    assert len(calls) == 2, calls
    peer = ctx.new_page()
    peer.goto(origin + "/shop", wait_until="networkidle")
    expect(peer.locator('[data-component-instance="buy"] [data-recent-enable]')).to_be_visible()
    expect(peer.locator('[data-recent-record]')).to_have_count(0)
    peer.close()
    # 用真实响应模拟清空后才到达的重验结果，多个组件都不能恢复旧记录。
    pending = []
    page.route(endpoint, lambda route: pending.append(route))
    page.reload(wait_until="domcontentloaded")
    expect(clear).to_be_visible()
    expect(clear).to_be_enabled()
    page.wait_for_function("() => document.querySelector('[data-recent-form] [name=history]').value !== ''")
    assert len(pending) == 1, len(pending)
    route = pending.pop()
    reply = route.fetch()
    assert reply.status == 200
    clear.click()
    route.fulfill(response=reply)
    page.unroute(endpoint)
    page.wait_for_load_state("networkidle")
    expect(page.locator('[data-recent-record]')).to_have_count(0)
    expect(start).to_be_enabled()
    page.reload(wait_until="networkidle")
    expect(start).to_be_enabled()
    assert len(calls) == 3, calls
    assert not errors, errors
    browser.close()
