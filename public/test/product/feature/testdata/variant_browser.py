"""只访问本测试 origin；操作激活的静态产物，不模拟业务响应也不注入事件。"""
import json
import os
import sys
from urllib.parse import urlsplit

from playwright.sync_api import expect, sync_playwright

origin = sys.argv[1]
base = urlsplit(origin).netloc
with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.environ.get('GOWP_CHROME', '/usr/bin/google-chrome'), args=['--no-sandbox', '--disable-background-networking'])
    ctx = browser.new_context(viewport={'width': 1440, 'height': 1000}, locale='zh-CN')
    ctx.route('**/*', lambda route: route.continue_() if urlsplit(route.request.url).netloc == base else route.abort())
    page = ctx.new_page()
    page.set_default_timeout(8000)
    errors, reads = [], []
    page.on('pageerror', lambda error: errors.append(str(error)))

    def record(request):
        path = urlsplit(request.url).path
        if path.startswith('/api/site/'):
            reads.append(path)

    page.on('request', record)
    page.goto(origin + '/detail')
    spec = page.locator('.sky-c-vspec')
    price = page.locator('.sky-c-vprice')
    compare = page.locator('.sky-c-vcompare')
    sku = page.locator('.sky-c-vsku')
    cover = page.locator('.sky-c-vcover img')

    # 静态渲染是范围价（未选规格），主图取商品默认图。
    expect(price).to_contain_text('¥')
    expect(sku).not_to_have_text('')

    def pick(color, size):
        for dimension, value in [('color', color), ('size', size)]:
            spec.locator('[data-variant-group="' + dimension + '"] label').filter(has=page.locator('input[value="' + value + '"]')).click()

    def expect_image(fragment):
        src = cover.get_attribute('src') or ''
        assert fragment in src, ('主图未跟随规格', fragment, src)

    pick('red', 'm')
    expect(price).to_have_text('¥5.67')
    expect(compare).to_have_text('¥9.99')
    expect(compare).to_be_visible()
    expect(sku).to_have_text('BROWSER-RED')
    expect_image('red-cover.jpg')

    # 切回蓝/L：价格、SKU、主图全部复原，没有划线价的规格把划线价元素收起。
    pick('blue', 'l')
    expect(price).to_have_text('¥12.34')
    expect(sku).to_have_text('BROWSER-BLUE')
    expect_image('blue-cover.jpg')
    expect(compare).to_be_hidden()

    assert '/api/site/product/variants' in reads, reads
    assert errors == [], errors
    print(json.dumps({'ok': True, 'reads': reads}))