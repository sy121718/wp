"""真实编译产物：单有效规格、清单及购物车字段联动；不提交交易。"""
import os
from pathlib import Path
import sys
from urllib.parse import urlsplit
from playwright.sync_api import expect, sync_playwright

html = Path(sys.argv[1]).read_text()
with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.getenv('GOWP_CHROME', '/usr/bin/google-chrome'))
    for javascript in (False, True):
        for width in (375, 1440):
            context = browser.new_context(java_script_enabled=javascript, viewport={'width': width, 'height': 900})
            page = context.new_page()
            page.set_default_timeout(3500)
            errors, writes = [], []
            page.on('pageerror', lambda e: errors.append(str(e)))

            def respond(route):
                request = route.request
                path = urlsplit(request.url).path
                if request.method != 'GET':
                    writes.append(request.url)
                    route.abort()
                elif path == '/products/peas':
                    route.fulfill(body=html, content_type='text/html;charset=utf-8')
                elif path == '/api/site/product/variants':
                    route.fulfill(json={'code': 200, 'data': [{'id': 'only', 'known': True, 'enabled': True, 'price': 250, 'available': 4}]})
                elif path == '/api/site/user/session':
                    route.fulfill(json={'code': 200, 'data': {'authenticated': False}}, headers={'X-CSRF-Token': 'test-csrf'})
                elif path == '/api/site/cart/ui/state':
                    route.fulfill(body='<div data-cart-state></div>', content_type='text/html')
                elif path == '/api/site/product/purchase-options':
                    route.fulfill(body='<div data-purchase-facts><input type="hidden" name="quantity" value="1"></div>', content_type='text/html')
                elif request.resource_type == 'image':
                    route.fulfill(body='<svg xmlns="http://www.w3.org/2000/svg" width="40" height="40"/>', content_type='image/svg+xml')
                else:
                    route.abort()

            context.route('**/*', respond)
            page.goto('http://shop.test/products/peas')
            selector = page.locator('.sky-c-selector')
            assert selector.locator('.sky-selector-empty').count() == 0
            assert selector.locator('fieldset').count() == 2
            assert selector.locator('input:checked').count() == 2
            assert selector.locator('input[value=carrots]').count() == 0
            assert selector.locator('[data-variant-row]').count() == 1
            expect(selector.locator('.sky-selector-variant-price')).to_have_text('$2.50')
            expect(page.locator('.sky-c-price')).to_have_text('$2.50')
            cart = page.locator('#purchase-buy')
            assert cart.locator('[name=variantId]').input_value() == 'only'
            assert cart.locator('select[name=variantId]').count() == 0
            if javascript:
                selector.locator('input').first.focus()
                page.keyboard.press('Space')
                assert selector.locator('input:checked').count() == 2
                assert cart.evaluate("form=>new FormData(form).get('variantId')") == 'only'
                page.locator('[data-productplan=detail] button').click()
                modal = page.locator('[data-plan-modal]:modal')
                expect(modal.locator('h2')).to_have_text('豌豆')
                assert modal.locator('input:checked').count() == 2
                assert modal.locator('input[value=carrots]').count() == 0
                expect(modal.locator('output')).to_have_text('$ 2.50')
                modal.locator('.sky-plan-action').click()
                expect(page.locator('[data-plan-count]')).to_have_text('1')
                expect(modal.locator('.sky-plan-row')).to_contain_text('豌豆')
                expect(modal.locator('.sky-plan-row')).to_contain_text('$ 2.50')
                page.keyboard.press('Escape')
                assert cart.locator('[name=variantId]').input_value() == 'only'
                expect(page.locator('.sky-c-price')).to_have_text('$2.50')
            assert not writes, writes
            assert not errors, errors
            context.close()
    browser.close()
