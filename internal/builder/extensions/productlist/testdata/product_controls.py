"""真实 Jet 发布页，商品卡片、图集与多选标签共享同一份增强入口。"""
import os
import sys
from urllib.parse import parse_qs, urlsplit
from playwright.sync_api import sync_playwright

with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.getenv("GOWP_CHROME", "/usr/bin/google-chrome"))
    for width in (375, 768, 1440):
        page = browser.new_page(viewport={"width": width, "height": 864}, reduced_motion="reduce", has_touch=width == 375)
        page.set_default_timeout(3500)
        errors = []
        page.on("pageerror", lambda err: errors.append(str(err)))
        writes = []

        def respond(route):
            req = route.request
            path = urlsplit(req.url).path
            if path == "/":
                route.fulfill(path=sys.argv[1], content_type="text/html;charset=UTF-8")
            elif path == "/plan":
                route.fulfill(path=sys.argv[2], content_type="text/html;charset=UTF-8")
            elif path == "/api/site/user/session":
                route.fulfill(json={"code": 200, "data": {"authenticated": False}}, headers={"X-CSRF-Token": "cart-token"})
            elif path == "/api/site/cart/ui/state":
                route.fulfill(content_type="text/html", body="<div data-cart-state></div>")
            elif path == "/api/site/product/catalog":
                route.fulfill(json={"code": 200, "data": {"items": [{
                    "id": "p1", "name": "亚麻手提包", "price": 19900,
                    "url": "/shop/bag", "subtitle":"随身小包", "images": ["https://example.test/bag.jpg", "https://example.test/second.jpg"],
                }], "total": 1}})
            elif path == "/api/site/product/purchase-options":
                route.fulfill(content_type="text/html", body='<div data-purchase-facts><input name="quantity" value="2"></div>')
            elif path == "/api/site/cart/ui/add":
                writes.append((req.method, req.headers.get("x-csrf-token"), parse_qs(req.post_data)))
                if len(writes) == 1:
                    route.fulfill(status=422, content_type="text/html", body='<p role="alert">库存不足</p>')
                else:
                    route.fulfill(content_type="text/html", body='<p role="status" data-cart-receipt="add">已添加</p>')
            elif path == "/checkout":
                route.fulfill(content_type="text/html", body="checkout")
            elif req.resource_type == "image":
                route.fulfill(content_type="image/svg+xml", body='<svg xmlns="http://www.w3.org/2000/svg" width="80" height="60"/>')
            else:
                route.abort()

        page.route("**/*", respond)
        page.goto("http://shop.test/")
        grid = page.locator('.sky-product-list-items')
        assert grid.evaluate("el=>el.style.getPropertyValue('--sky-stagger-columns')") == ""
        theme = page.locator("[data-sky-theme-toggle]")
        theme.click()
        assert page.locator("html").get_attribute("data-theme") == "dark"
        theme.click()
        assert page.locator("html").get_attribute("data-theme") == "light"
        trigger = page.locator("[data-quick-view]")
        assert trigger.evaluate("""button => {
            const item = button.closest('.sky-product-list-item');
            const photo = item.querySelector('.sky-product-list-media').getBoundingClientRect();
            const title = item.querySelector('.sky-product-list-title').getBoundingClientRect();
            const box = button.getBoundingClientRect();
            return box.top >= photo.top && box.bottom <= photo.bottom && box.left >= photo.left &&
                   box.right <= photo.right && photo.bottom <= title.top && box.width >= 36;
        }"""), width
        assert page.locator('[data-sky-product-list]').evaluate(
            "el => el.scrollWidth <= el.clientWidth + 1"), width
        menu = page.locator('[data-catalog-sort] summary')
        menu.click()
        page.locator('[data-catalog-sort] a').first.wait_for(state='visible')
        page.keyboard.press('Escape')
        page.locator('[data-catalog-sort] a').first.wait_for(state='hidden')
        assert menu.evaluate("el=>el===document.activeElement")
        photo = page.locator(".sky-product-list-media")
        page.mouse.move(0, 0)
        assert trigger.count() == 1
        assert trigger.evaluate("el => getComputedStyle(el).pointerEvents") == "none"
        if width == 375:
            photo.tap()
        else:
            photo.hover()
            assert trigger.evaluate("el => getComputedStyle(el).pointerEvents") == "auto"
            trigger.click()
        dialog = page.locator("dialog[data-quick-view-dialog]:modal")
        assert dialog.locator("[data-quick-view-title]").inner_text() == "亚麻手提包"
        page.keyboard.press("Escape")
        dialog.wait_for(state="detached")
        assert trigger.evaluate("el=>el===document.activeElement")
        page.mouse.move(0, 0)
        page.keyboard.press("Shift+Tab")
        page.keyboard.press("Tab")
        assert trigger.evaluate("el => el.matches(':focus-visible') && getComputedStyle(el).pointerEvents === 'auto'")
        page.keyboard.press("Enter")
        dialog.locator("[data-quick-view-close]").click()
        dialog.wait_for(state="detached")
        gallery = page.locator("a[data-lightbox]")
        gallery.click()
        box = page.locator("dialog[data-lightbox-dialog]:modal")
        assert box.locator("img").get_attribute("alt") == "示例图"
        assert box.evaluate("el=>getComputedStyle(el).display") == "flex"
        box.locator("[data-lightbox-close]").click()
        assert gallery.evaluate("el=>el===document.activeElement")
        chips = page.locator("[data-filter-chips]")
        chips.evaluate("""el=>{const f=document.createElement('form'); el.before(f); f.append(el);
            const other=document.createElement('input');other.type='hidden';other.name='keep';other.value='1';el.append(other)}""")

        def values():
            return chips.evaluate("el=>Array.from(new FormData(el.closest('form')))")

        assert values() == [["kind", "a"], ["keep", "1"]]
        chips.get_by_text("乙").click()
        assert values() == [["kind", "a"], ["kind", "b"], ["keep", "1"]]
        chips.get_by_text("甲").click()
        assert values() == [["kind", "b"], ["keep", "1"]]
        form = page.locator("#purchase-other")
        buy = form.locator("[data-write-next]")
        form.locator("select").select_option("v2")
        buy.click()
        form.locator("[data-write-status]:visible").wait_for()
        assert page.url == "http://shop.test/" and form.locator("select").input_value() == "v2"
        assert writes == [("POST", "cart-token", {"projectId": ["proj-1"], "variantId": ["v2"], "quantity": ["2"]})], writes
        page.evaluate("document.addEventListener('submit',e=>e.preventDefault(),{capture:true,once:true})")
        buy.click()
        assert len(writes) == 1
        first = page.locator("#purchase-buy")
        first.locator("select").select_option("v1")
        first.locator("[data-write-next]").evaluate("el=>el.dataset.writeNext='https://outside.test/pay'")
        first.locator("[data-write-next]").click()
        first.locator("[data-write-status]:visible").wait_for()
        assert len(writes) == 1
        first.locator("[data-cart-add]").click()
        first.locator("[data-cart-receipt=add]").wait_for()
        assert len(writes) == 2 and writes[-1][2]["variantId"] == ["v1"] and page.url == "http://shop.test/"
        menu.click()
        page.locator('[data-catalog-sort] a[href*="priceAsc"]').first.click()
        page.locator('[data-catalog-summary]').wait_for()
        assert page.locator('.sky-card-summary').inner_text() == "随身小包"
        assert page.locator('.sky-product-list-brand').inner_text() == "织作"
        assert page.locator('.sky-card-options').inner_text() == "中号"
        assert page.locator('.sky-product-list-img-alt').get_attribute("src").endswith("/second.jpg")
        if width == 375:
            panel = page.locator('[data-panel-size="narrow"]')
            panel.click()
            page.locator('[data-view-icon="list"]').click()
            page.locator('[data-catalog-apply]').click()
            page.locator('[data-catalog-view="list"]').wait_for()
            assert not panel.locator("input").is_checked()
            assert page.locator('.sky-product-list-items').evaluate("el=>getComputedStyle(el).getPropertyValue('--sky-stagger-columns').trim()") == "1"
        if width == 1440:
            page.locator('[data-view-icon="list"]').click()
            row = page.locator('[data-catalog-view="list"] .sky-product-list-item')
            row.wait_for()
            assert row.evaluate("""el => el.querySelector('.sky-product-list-media').getBoundingClientRect().right
                <= el.querySelector('.sky-product-list-title').getBoundingClientRect().left""")
            page.locator('[data-view-icon="2"]').click()
            grid = page.locator('[data-catalog-view="grid"]')
            grid.wait_for()
            assert grid.evaluate("el=>getComputedStyle(el).gridTemplateColumns.split(' ').length") == 2
            assert grid.evaluate("el=>getComputedStyle(el).getPropertyValue('--sky-stagger-columns').trim()") == "2"
            page.locator('[data-view-icon="4"]').click()
            assert grid.evaluate("el=>getComputedStyle(el).getPropertyValue('--sky-stagger-columns').trim()") == "4"
            page.set_viewport_size({"width": 375, "height": 864})
            assert grid.evaluate("el=>getComputedStyle(el).getPropertyValue('--sky-stagger-columns').trim()") == "4"
            page.set_viewport_size({"width": width, "height": 864})
        buy.click()
        page.wait_for_url("http://shop.test/checkout?shop=two")
        assert len(writes) == 3 and writes[2] == writes[0]
        # 清单能提供规格时，同一按钮只打开完整选品弹窗。异步换卡后仍只留一个入口。
        page.goto("http://shop.test/plan")
        page.locator("[data-plan-bound]").wait_for()
        assert page.locator("[data-quick-view-card] button").count() == 1
        if width == 375:
            photo.tap()
        else:
            photo.hover()
            trigger.click()
        plan = page.locator("[data-plan-modal]:modal")
        plan.wait_for()
        assert page.locator("dialog:modal").count() == 1
        assert "中号" in plan.inner_text()
        plan.locator(".sky-plan-action").click()
        assert page.locator("[data-plan-count]").inner_text() == "1"
        page.keyboard.press("Escape")
        page.goto("http://shop.test/")
        grid = page.locator('.sky-product-list-items')
        for viewport, expected in ((375, "2"), (1440, "3"), (width, "2" if width == 375 else "3")):
            page.set_viewport_size({"width": viewport, "height": 864})
            page.wait_for_timeout(100)
            assert grid.evaluate("el=>el.style.getPropertyValue('--sky-stagger-columns')") == ""
            assert grid.evaluate("el=>getComputedStyle(el).getPropertyValue('--sky-stagger-columns').trim()") == expected
        assert not errors, errors
        page.close()
    browser.close()
