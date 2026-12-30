from pathlib import Path
from playwright.sync_api import sync_playwright
import sys,re
html=Path(sys.argv[1]).read_text()
with sync_playwright() as pw:
    browser=pw.chromium.launch(executable_path='/usr/bin/google-chrome')
    for url,match in [('/products/atk',True),('http://shop.test/products/atk',True),('./atk',True),('/products/other',False),('',False)]:
        page=browser.new_page(viewport={'width':375,'height':800})
        errors=[]
        page.on('pageerror',lambda err:errors.append(str(err)))
        page.route('http://shop.test/**',lambda route:route.fulfill(body=(html.replace('/__ITEM_URL__',url) if url else re.sub(r'data-plan-items="[^"]*__ITEM_URL__[^"]*"', 'data-plan-items="[]"', html)),content_type='text/html'))
        page.goto('http://shop.test/products/atk?source=collection')
        trigger=page.locator('[data-productplan=detail] button')
        trigger.click()
        modal=page.locator('[data-plan-modal]:modal')
        assert modal.get_attribute('data-view')==('detail' if match else 'list'),url
        if match:
            assert modal.locator('h2').inner_text()=='ATK鼠标'
            modal.locator('input[value=l]').check()
            modal.locator('.sky-plan-action').click()
            assert page.locator('[data-plan-count]').inner_text()=='1'
            page.keyboard.press('Escape')
            trigger.click()
            assert modal.locator('input[value=l]').is_checked()
        page.keyboard.press('Escape')
        page.locator('[data-productplan=group] button').click()
        assert modal.get_attribute('data-view')=='list'
        assert not errors,errors
        page.close()
    browser.close()
