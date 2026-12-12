"""从真实目录到支付回执，再以独立后台会话核对同一工程。"""
import json
import os
import sys
from pathlib import Path
from urllib.parse import quote, urlsplit

from playwright.sync_api import expect, sync_playwright

origin, project, sku, *paid = sys.argv[1:]
evidence = os.getenv('GOWP_TEST_EVIDENCE')
# 和后台巡检共用一份浏览器测量脚本，不向站点发布测试代码。
probes = Path(__file__).resolve().parents[5] / 'pkg/test/browser'
layout = (probes / 'layout.js').read_text(encoding='utf-8')
quality = (probes / 'quality.js').read_text(encoding='utf-8')
samples = []
errors, orders, views = [], [], []


def open_page(width):
    ctx = browser.new_context(viewport={'width': width, 'height': 960}, locale='zh-CN', has_touch=True)
    ctx.route('**/*', lambda route: route.continue_() if urlsplit(route.request.url).netloc == urlsplit(origin).netloc else route.abort())
    page = ctx.new_page()
    page.set_default_timeout(6000)
    page.on('pageerror', lambda e: errors.append(str(e)))
    page.on('response', lambda r: errors.append((r.status, urlsplit(r.url).path)) if r.status >= 400 else None)
    page.on('console', lambda msg: errors.append(msg.text[:160]) if msg.type == 'error' else None)
    return page


def check(page, name, full_page=False):
    width = page.viewport_size['width']
    page.evaluate('document.fonts.ready.then(() => true)')
    if evidence:
        page.screenshot(path=Path(evidence) / f'{name}-{width}.png', full_page=full_page)
    assert page.evaluate('document.documentElement.scrollWidth <= innerWidth + 1'), (name, width)


def check_grid(page, name, root, items, columns, media=''):
    fields = ['.sky-product-list-title', '.sky-product-list-price'] if name == 'catalog' else []
    audit = page.evaluate(quality, dict(root=root, items=items, required=fields))
    if name == 'catalog':
        # 两件样品的价格区间来自固定规格；不对其他站点的免费商品做全局禁用。
        for i, card in enumerate(page.locator(items).all()):
            price = card.locator('.sky-product-list-price')
            if price.count() == 1 and ''.join(price.inner_text().split()) != '¥5.67~12.34':
                audit['findings'].append(dict(category='content', rule='price-range', level='error',
                    target=f'card[{i}]', detail='价格区间与样品规格不符，检查默认规格和价格绑定'))
    samples.append(dict(page=name, width=page.viewport_size['width'], audit=audit))
    report = page.evaluate(layout, dict(root=root, items=items, columns=columns, media=media))
    assert report['measured'] == 2 and not report['errors'], (page.viewport_size, root, report)


def visit(page, action):
    with page.expect_response(lambda r: urlsplit(r.url).path == '/analytics/collect') as resp:
        action()
    assert resp.value.status == 204
    from urllib.parse import parse_qs
    payload = parse_qs(resp.value.request.post_data)
    assert payload['projectId'] == [project]
    views.append((payload['visitor'][0], payload['session'][0], payload['path'][0]))


def buy(width):
    page = open_page(width)
    # 把全部首访固定到同一秒，访客和会话不能依赖时间戳去重。
    page.add_init_script("if (location.pathname === '/shop') Date.now = () => 1800000000000")
    visit(page, lambda: page.goto(origin + '/shop'))
    catalog = page.locator('[data-site-catalog]')
    link = catalog.locator('a[href$="/products/item-1"]').filter(has_text='棉质口袋短袖').first
    expect(link).to_be_visible()
    from density import wait_for_catalog
    wait_for_catalog(page)
    check(page, 'catalog')
    check_grid(page, 'catalog', '.sky-c-catalog-section', '.sky-product-list-item',
               {375: 1, 768: 2, 1440: 3}[width], 'img[data-catalog-image]')
    visit(page, link.tap if width == 375 else link.click)
    expect(page.locator('h1').first).to_contain_text('棉质口袋短袖')
    page.wait_for_function("document.querySelector('[data-pg-main]')?.complete")
    check(page, 'detail')
    cover = page.locator('[data-pg-main]')
    expect(cover).to_be_visible()
    assert cover.evaluate('img => img.naturalWidth > 0 && img.getBoundingClientRect().width >= img.parentElement.clientWidth * .5'), width
    check_grid(page, 'detail', '.sky-c-pdc-grid', '.sky-c-pdc-gallery, .sky-c-pdc-buy', 1 if width == 375 else 2)
    for dim, val in [('color', 'blue'), ('size', 'l')]:
        page.locator(f'[data-variant-group="{dim}"] label').filter(has=page.locator(f'input[value="{val}"]')).first.click()
    add = page.locator('.sky-c-pdc-atc')
    expect(add.locator('[name=variantId]')).to_have_value(sku)
    add.locator('button[type=submit]').first.click()
    expect(add.locator('[data-cart-receipt=add]')).to_be_visible()
    form = page.locator('[data-component-instance="commerce-checkout"]')
    for key, value in {'email': f'buyer{width}@example.invalid', 'name': '测试访客', 'phone': '13800000000', 'address': '测试地址'}.items():
        form.locator(f'[name={key}]').fill(value)
    expect(form.locator('[name=requestId]')).not_to_have_value('')
    form.locator('button[type=submit]').click()
    expect(form.locator('[data-checkout-title]')).to_have_text('已付款')
    expect(form.locator('[data-checkout-total]')).to_contain_text('12.34')
    orders.append(form.locator('[data-checkout-order]').inner_text())
    check(page, 'receipt')
    samples.append(dict(page='receipt', width=width, audit=page.evaluate(quality, dict(
        root='[data-component-instance="commerce-checkout"]', items='[data-cart-receipt=checkout]', required=['[data-checkout-title]', '[data-checkout-total]']))))
    if width == 1440:
        visit(page, page.reload)
        visit(page, page.go_back)
        visit(page, page.go_forward)
        assert [v[2] for v in views] == ['/shop', '/products/item-1', '/products/item-1', '/shop', '/products/item-1']
        page.context.clear_cookies(name='gw_sess')
        visit(page, lambda: page.goto(origin + '/shop'))
        visit(page, page.reload)
    page.context.close()


def admin(width):
    reserved, available = (20, 0) if paid else (3, 7)
    page = open_page(width)
    def navigate(path, text, login=False):
        target = '/admin/' + path + '?project=' + project + '&limit=50'
        if login:
            target = '/admin/dev-login?to=' + quote(target, safe='')
        response = page.goto(origin + target)
        assert response.ok, (path, response.status)
        expect(page.locator('body')).to_contain_text(text)
        check(page, 'admin-' + path.replace('/', '-'))
    navigate('orders', orders[0], True)
    for order in orders:
        expect(page.locator('body')).to_contain_text(order)
    page.locator('a[href*="/orders/detail"]').first.click()
    expect(page.locator('body')).to_contain_text('棉质口袋短袖')
    check(page, 'admin-detail')
    navigate('products', '棉质口袋短袖')
    navigate('inventory/skus', 'SKU-棉质口袋短袖')
    row = page.locator('tbody tr').filter(has_text='SKU-棉质口袋短袖').first
    expect(row).to_contain_text('深圳仓')
    expect(row).to_contain_text(f'预占 {reserved}')
    expect(row).to_contain_text(f'可售 {available}')
    navigate('inventory/skus-catalog', 'SKU-棉质口袋短袖')
    row = page.locator('tbody tr').filter(has_text='SKU-棉质口袋短袖').first
    expect(row.locator('td[data-label="在库"]')).to_have_text(str(reserved + available))
    expect(row.locator('td[data-label="可售"]')).to_have_text(str(available))
    expect(row.locator('td[data-label="预占"]')).to_have_text(str(reserved))
    navigate('payments/transactions', orders[0])
    for order in orders:
        expect(page.locator('body')).to_contain_text(order)
    if paid:
        page.context.close()
        return
    navigate('traffic', '/shop')
    expect(page.locator('#trf-panel-paths tbody td')).to_have_text(['/shop', '6', '3', '/products/item-1', '5', '3'])
    page.locator('#trf-tab-trails').click()
    trails = page.locator('#trf-panel-trails tbody tr')
    expect(trails).to_have_count(4)
    expect(trails.last.locator('code')).to_have_text(['1. /shop', '2. /products/item-1', '3. /shop', '4. /products/item-1'])
    check(page, 'admin-trails')
    page.context.close()


with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.environ.get('GOWP_CHROME', '/usr/bin/google-chrome'), args=['--no-sandbox', '--disable-background-networking'])
    try:
        if sku == 'components':
            from density import components
            samples.extend(components(open_page, origin, json.load(sys.stdin), layout, quality, evidence))
        elif sku == 'density':
            from density import sweep
            samples.extend(sweep(open_page, origin, project, json.load(sys.stdin), probes, check))
        elif paid:
            orders.extend(paid)
            assert len(set(orders)) == 20
            admin(1440)
        else:
            for width in (1440, 768, 375):
                buy(width)
            assert len(set(orders)) == 3
            assert len({v[0] for v in views}) == 3 and len({v[1] for v in views}) == 4
            for width in (1440, 768, 375):
                admin(width)
        assert not errors, errors
        print(json.dumps(dict(orders=orders, samples=samples)))
    finally:
        if errors:
            print(errors[:6], file=sys.stderr)
        for ctx in browser.contexts:
            for page in ctx.pages:
                print(urlsplit(page.url).path, page.locator('body').inner_text()[:450], file=sys.stderr)
        browser.close()
