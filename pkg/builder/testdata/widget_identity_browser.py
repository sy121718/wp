"""在无网络、无业务库的真实发布产物上检查 DOM 身份、遮罩、焦点与输入。"""
import os
import sys
from pathlib import Path
from urllib.parse import urlsplit

from playwright.sync_api import sync_playwright


root = Path(sys.argv[1])
with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.getenv('GOWP_CHROME', '/usr/bin/google-chrome'),
                                 args=['--disable-background-networking', '--disable-component-update',
                                       '--disable-sync', '--no-first-run', '--host-resolver-rules=MAP * ~NOTFOUND'])
    for width in (1440, 768, 375):
        ctx = browser.new_context(viewport={'width': width, 'height': 864}, has_touch=width == 375,
                                  service_workers='block', reduced_motion='reduce')
        page = ctx.new_page()
        page.set_default_timeout(3000)
        errors = []
        page.on('pageerror', lambda error: errors.append(str(error)))

        def respond(route):
            url = urlsplit(route.request.url)
            if url.netloc == 'shop.test' and url.path in ('/collection', '/marquee', '/drawer', '/lightbox'):
                route.fulfill(path=root / (url.path[1:] + '.html'), content_type='text/html;charset=UTF-8')
            elif url.netloc == 'shop.test' and url.path == '/photo.svg':
                route.fulfill(content_type='image/svg+xml', body='<svg xmlns="http://www.w3.org/2000/svg" width="80" height="60"/>')
            else:
                route.abort()

        ctx.route('**/*', respond)
        page.goto('http://shop.test/collection#tabs-anchor')
        cards = page.locator('.sky-cardstack-card')

        def visible_panels():
            return [card.locator('.sky-tab-panel:visible').all_inner_texts() for card in cards.all()]

        assert page.locator(':target').count() == 1 and visible_panels() == [['甲行'], ['甲行']]
        second = cards.nth(1)
        radio = second.locator('.sky-tabs-radio').first
        radio.focus()
        radio.press('ArrowRight')
        assert visible_panels() == [['甲行'], ['乙行']]
        label = second.locator('.sky-tabs-tab').first
        label.tap() if width == 375 else label.click()
        assert visible_panels() == [['甲行'], ['甲行']]
        if width == 1440:
            bridge = Path(__file__).resolve().parents[3] / 'internal/module/workbench/inbound/http/scripts/assets/editor_bridge.js'
            page.add_script_tag(path=bridge)
            assert page.locator('.sky-c-tabs').evaluate_all('ns => ns.map(n => n.dataset.skyId)') == ['tabs', 'tabs']

        page.goto('http://shop.test/lightbox#author-photo')
        page.locator(':target [data-sky-lightbox-open]').click()
        assert page.locator('.sky-lightbox:target').is_visible()
        page.get_by_role('link', name='关闭').click()
        assert page.locator(':target').get_attribute('id') == 'author-photo'

        page.goto('http://shop.test/marquee')
        tracks = page.locator('.sky-marquee-track')
        assert [t.locator('.sky-tabs-radio:checked').count() for t in tracks.all()] == [1, 1]
        assert tracks.nth(1).evaluate('n => n.inert && n.getAttribute("aria-hidden") === "true"')
        assert tracks.nth(1).locator('label').first.evaluate('n => n.control.closest("[data-copy]") === n.closest("[data-copy]")')

        page.goto('http://shop.test/drawer')
        trigger = page.locator('#drawer-trigger')
        right = page.locator('[data-drawer-side=right]')
        left = page.locator('[data-drawer-side=left]')
        assert not right.is_visible()
        trigger.focus()
        trigger.press('Enter')
        assert right.evaluate('n => n.matches(":modal")') and not left.is_visible()
        assert right.locator('button').evaluate('n => n === document.activeElement')
        assert '0.4' in right.evaluate('n => getComputedStyle(n, "::backdrop").backgroundColor')
        box = right.locator('.sky-c-panel').bounding_box()
        assert box['x'] > 0 and box['x'] + box['width'] <= width + 1
        page.mouse.click(5, 100)
        assert not right.is_visible() and trigger.evaluate('n => n === document.activeElement')
        trigger = page.locator('#side-button')
        trigger.click()
        assert left.is_visible() and not right.is_visible()
        assert left.evaluate('n => getComputedStyle(n, "::backdrop").backgroundColor') == 'rgba(0, 0, 0, 0)'
        page.keyboard.press('Escape')
        assert not left.is_visible() and trigger.evaluate('n => n === document.activeElement')
        assert not errors, errors
        ctx.close()
    browser.close()
