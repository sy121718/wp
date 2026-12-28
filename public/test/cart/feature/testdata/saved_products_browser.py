"""同站访客清单、登录迁移、换号隔离、真实回购与窄屏对比。"""
import os
import sys
from urllib.parse import urlsplit
from playwright.sync_api import sync_playwright, expect

origin, blue, red = sys.argv[1:]
with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.getenv("GOWP_CHROME", "/usr/bin/google-chrome"),
                                 args=["--no-sandbox", "--disable-background-networking"])
    ctx = browser.new_context(viewport={"width": 1180, "height": 920}, locale="zh-CN")
    page = ctx.new_page()
    page.set_default_timeout(5000)
    errors, reads = [], []
    page.on("pageerror", lambda e: errors.append(str(e)))
    page.on("response", lambda r: reads.append(r.status) if r.url.startswith(origin + "/api/site/cart/ui/saved") else None)
    page.goto(origin + "/shop")
    buy = page.locator('[data-component-instance="buy"]')
    picker = buy.locator('[data-saved-picker]')
    panel = buy.locator('[data-saved-panel]')
    wish = panel.locator('[data-saved-list="wishlist"]')
    compare = panel.locator('[data-saved-list="compare"]')
    spec = page.locator(".sky-c-spec")
    expect(buy.locator("[data-cart-add]")).to_be_enabled()
    assert not reads, reads

    def pick(color, size, sku):
        for k, v in [("color", color), ("size", size)]:
            spec.locator('[data-variant-group="'+k+'"] label').filter(has=page.locator('input[value="'+v+'"]')).click()
        expect(picker.first.locator('[name=variantId]')).to_have_value(sku)

    def submit(button, op="saved"):
        with page.expect_response(lambda r: urlsplit(r.url).path == "/api/site/cart/ui/" + op and r.request.method == "POST") as result:
            button.click()
        r = result.value
        assert r.ok, (r.status, r.text())
        assert r.headers["cache-control"] == "no-store"

    def switch(action, user=""):
        session = ctx.request.get(origin + "/api/site/user/session")
        res = ctx.request.post(origin + "/api/site/user/ui/" + action,
                               headers={"X-CSRF-Token": session.headers["x-csrf-token"]},
                               form={"account":user, "password":"Travel-Pass-42"} if user else {})
        assert res.ok, (res.status, res.text())
        page.reload()
        expect(buy.locator("[data-cart-add]")).to_be_enabled()
        panel.locator("summary").click()
        expect(wish).to_be_visible()

    pick("blue", "l", blue)
    submit(buy.locator('[data-saved-picker="wishlist"] button'))
    expect(wish.locator("article")).to_have_count(1)
    submit(wish.locator('[data-saved-action="add"] button'))
    expect(compare.locator("[data-saved-variant]")).to_have_count(1)
    pick("red", "m", red)
    submit(buy.locator('[data-saved-picker="compare"] button'))
    expect(compare.locator("[data-saved-variant]")).to_have_count(2)
    expect(compare.locator(".saved-diff")).to_have_count(2)
    expect(compare).to_contain_text("5.67")
    expect(compare).to_contain_text("12.34")
    for width, name in [(1180, "desktop"), (390, "mobile")]:
        page.set_viewport_size({"width":width, "height":920})
        assert page.evaluate("document.documentElement.scrollWidth <= innerWidth"), width
        if os.getenv("GOWP_SAVED_SHOTS"):
            panel.screenshot(path=os.path.join(os.environ["GOWP_SAVED_SHOTS"], name+".png"))
    switch("login", "saved-buyer")
    expect(wish.locator("article")).to_have_count(1)
    switch("logout")
    expect(wish.locator("article")).to_have_count(0)
    switch("login", "saved-other")
    expect(compare.locator("table")).to_have_count(0)
    switch("logout")
    switch("login", "saved-buyer")
    expect(compare.locator("[data-saved-variant]")).to_have_count(2)
    submit(wish.locator("[data-saved-buy] button"), "add")
    expect(page.locator("#cart-count-header-cart")).to_have_text("1")
    submit(wish.locator('[data-saved-action="remove"] button'))
    expect(wish.locator("article")).to_have_count(0)
    compare.locator('[data-saved-action="clear"] button').click()
    submit(page.locator(".wb-confirm-ok"))
    expect(compare.locator("table")).to_have_count(0)
    assert not errors and all(code == 200 for code in reads), (errors, reads)
    browser.close()
