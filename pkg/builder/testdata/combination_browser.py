"""组合页验收：同一发布页里的目录、页签、表单、浮层与布局相互隔离。"""
import json
import os
from pathlib import Path
import sys
from urllib.parse import parse_qs, urlsplit

from playwright.sync_api import expect, sync_playwright


root = Path(sys.argv[1])
repo = Path(__file__).resolve().parents[3]
quality = (repo / 'pkg/test/browser/quality.js').read_text(encoding='utf-8')
evidence = os.getenv('GOWP_TEST_EVIDENCE')
origin = 'https://builder.test'
photo = '<svg xmlns="http://www.w3.org/2000/svg" width="480" height="320"><rect width="480" height="320" fill="#d9e8ea"/><circle cx="240" cy="160" r="90" fill="#355b83"/></svg>'
products = [dict(id=f'p{i:02d}', name=f'组合商品 {i:02d}', subtitle='', url=f'https://builder.test/shop/p{i:02d}',
                 images=['https://example.test/p.jpg'], price=1000 + i * 100, maxPrice=1000 + i * 100)
            for i in range(1, 31)]


def catalog(params):
    page = int((params.get('page') or ['1'])[0])
    size = int((params.get('pageSize') or ['12'])[0])
    start = (page - 1) * size
    return dict(items=products[start:start + size], total=len(products), page=page, pageSize=size)


def respond(route):
    url = urlsplit(route.request.url)
    if route.request.method == 'GET':
        if url.netloc == 'builder.test':
            if url.path.endswith('.html') and (root / url.path[1:]).exists():
                return route.fulfill(path=root / (url.path[1:]), content_type='text/html;charset=UTF-8')
            if url.path == '/favicon.ico':
                return route.fulfill(status=204)
            if url.path == '/api/site/user/session':
                return route.fulfill(json=dict(code=200, data={'authenticated': False}),
                                     headers={'X-CSRF-Token': 'fixture'})
            if url.path == '/api/site/product/catalog':
                return route.fulfill(json=dict(code=200, data=catalog(parse_qs(url.query))))
        if url.netloc == 'example.test' and route.request.resource_type == 'image':
            return route.fulfill(body=photo, content_type='image/svg+xml')
    errors.append(f'未登记请求 {route.request.method} {url.path}')
    route.abort()


def ready(page, cards):
    page.wait_for_function('''count => document.fonts.status === 'loaded' &&
        Array.from(document.querySelectorAll('[data-site-catalog]')).every(el =>
            el.getAttribute('aria-busy') !== 'true' && !el.hasAttribute('data-site-error')) &&
        document.querySelectorAll('.sky-product-list-item').length >= count &&
        Array.from(document.querySelectorAll('.sky-product-list-item img')).every(img => img.complete) &&
        !Array.from(document.querySelectorAll('.sky-product-list-item')).some(el =>
            el.getAnimations().some(a => a.timeline === document.timeline && a.playState === 'running' &&
                a.effect.getTiming().iterations !== Infinity))''', arg=cards)


def columns(scope):
    return scope.evaluate('''el => {
        const rows = new Map();
        for (const card of el.querySelectorAll('.sky-product-list-item')) {
            const top = Math.round(card.getBoundingClientRect().top / 4) * 4;
            rows.set(top, (rows.get(top) || 0) + 1);
        }
        return rows.size ? Math.max(...rows.values()) : 0;
    }''')


def unique_ids(page):
    return page.evaluate('''() => {
        const ids = Array.from(document.querySelectorAll('[id]'), el => el.id);
        return ids.filter((id, i) => ids.indexOf(id) !== i);
    }''')


def open_select(page, control):
    # 先让滚动落定，避免迟到的 scroll 事件把手刚打开的下拉收起。
    control.scroll_into_view_if_needed()
    page.wait_for_timeout(250)
    control.click()
    expect(control).to_have_attribute('aria-expanded', 'true')


def run(browser, width, samples, metrics):
    ctx = browser.new_context(viewport={'width': width, 'height': 960}, locale='zh-CN', has_touch=width == 375,
                              reduced_motion='reduce', service_workers='block')
    ctx.route('**/*', respond)
    page = ctx.new_page()
    page.set_default_timeout(4000)
    page.on('pageerror', lambda e: errors.append(f'{width}px 脚本异常 {str(e)[:140]}'))
    page.on('console', lambda m: errors.append(f'{width}px {m.text[:140]}') if m.type == 'error' else None)
    requests = []
    page.on('request', lambda r: requests.append(r.url) if '/api/site/product/catalog' in r.url else None)

    page.goto(origin + '/page-publish.html')
    ready(page, 16)
    page.locator('.sky-cb-accept').click()
    expect(page.locator('[data-cookie-banner]')).to_be_hidden()

    dups = unique_ids(page)
    assert not dups, ('重复 DOM ID', dups)
    for selector in ('#catalog-wide', '#article-start', '#drawer-trigger'):
        expect(page.locator(selector)).to_have_count(1)

    audit = page.evaluate(quality, dict(root='.sky-page', items='.sky-page > *', required=[], primary=''))
    assert audit['coverage']['space'] >= 2 and audit['coverage']['content'] > 0, ('视觉采样为空', width, audit)

    wide = page.locator('.sky-c-list-wide')
    narrow = page.locator('.sky-c-list-narrow')
    expect(wide.locator('.sky-product-list-item')).to_have_count(12)
    expect(narrow.locator('.sky-product-list-item')).to_have_count(4)
    expect(wide.locator('.sky-product-list-title').first).to_have_text('组合商品 01')
    expect(narrow.locator('.sky-product-list-title').first).to_have_text('组合商品 01')
    expect(page.locator('.sky-page')).to_have_count(1)
    assert page.evaluate('document.documentElement.scrollWidth <= innerWidth + 1'), ('整页横向溢出', width)

    article = page.locator('.sky-c-article').bounding_box()
    aside = page.locator('.sky-c-aside').bounding_box()
    assert article and aside and article['width'] > 200 and aside['width'] > 200, ('长文或侧栏过窄', width, article, aside)
    if width == 375:
        assert aside['y'] >= article['y'] + article['height'] - 1, ('窄屏侧栏未折到长文下方', width, article, aside)
    else:
        assert aside['x'] >= article['x'] + article['width'] - 1 or aside['y'] >= article['y'] + article['height'] - 1, ('长文与侧栏重叠', width)

    want_wide = {1440: 3, 768: 2, 375: 1}[width]
    want_narrow = {1440: 2, 768: 1, 375: 1}[width]
    assert columns(wide) == want_wide, ('宽列表列数', width, columns(wide))
    assert columns(narrow) == want_narrow, ('侧栏列表列数', width, columns(narrow))

    with page.expect_response(lambda r: '/api/site/product/catalog' in r.url and 'page=2' in r.url and 'pageSize=12' in r.url):
        wide.locator('[data-catalog-page="2"]').click()
    expect(wide.locator('.sky-product-list-title').first).to_have_text('组合商品 13')
    expect(wide.locator('.sky-product-list-page-current')).to_have_text('2 / 3')
    expect(narrow.locator('.sky-product-list-title').first).to_have_text('组合商品 01')
    expect(narrow.locator('.sky-product-list-page-current')).to_have_text('1 / 8')

    with page.expect_response(lambda r: '/api/site/product/catalog' in r.url and 'page=2' in r.url and 'pageSize=4' in r.url):
        narrow.locator('[data-catalog-page="2"]').click()
    expect(narrow.locator('.sky-product-list-title').first).to_have_text('组合商品 05')
    expect(narrow.locator('.sky-product-list-page-current')).to_have_text('2 / 8')
    expect(wide.locator('.sky-product-list-title').first).to_have_text('组合商品 13')
    expect(wide.locator('.sky-product-list-page-current')).to_have_text('2 / 3')
    assert any('page=2' in url and 'pageSize=12' in url for url in requests)
    assert any('page=2' in url and 'pageSize=4' in url for url in requests)
    location = parse_qs(urlsplit(page.url).query)
    assert 'page' not in location and 'pageSize' not in location, ('多目录页把分页写进了地址栏', location)

    tabs = page.locator('.sky-c-article-tabs')
    tabs.locator('.sky-tabs-tab').nth(1).click()
    expect(tabs.locator('.sky-tab-panel:visible')).to_have_text('评价内容')

    form_a = page.locator('form.sky-c-form-a')
    form_b = page.locator('form.sky-c-form-b')
    expect(form_a.locator('input[name="phone"]')).to_be_hidden()
    expect(form_b.locator('input[name="phone"]')).to_be_hidden()
    control_b = form_b.get_by_role('combobox', name='方式')
    open_select(page, control_b)
    page.keyboard.press('ArrowDown')
    page.keyboard.press('Enter')
    expect(control_b).to_have_attribute('aria-expanded', 'false')
    expect(form_b.locator('input[name="phone"]')).to_be_visible()
    expect(form_a.locator('input[name="phone"]')).to_be_hidden()
    assert form_a.locator('input[name="phone"]').evaluate('el => el.disabled')
    assert form_b.evaluate("f => new FormData(f).get('channel')") == 'phone'
    assert form_a.evaluate("f => new FormData(f).get('channel')") == 'mail'
    assert not form_a.evaluate("f => new FormData(f).has('phone')")

    control_a = form_a.get_by_role('combobox', name='方式')
    open_select(page, control_a)
    page.keyboard.press('Escape')
    expect(control_a).to_have_attribute('aria-expanded', 'false')
    assert control_a.evaluate('el => el === document.activeElement'), ('下拉关闭后焦点未归还', width)

    dialog_a = page.get_by_role('button', name='打开提示')
    dialog_a.click()
    expect(page.locator('dialog[open]')).to_have_count(1)
    page.keyboard.press('Escape')
    expect(page.locator('dialog[open]')).to_have_count(0)
    assert dialog_a.evaluate('el => el === document.activeElement'), ('对话框关闭后焦点未归还', width)

    page.get_by_role('button', name='打开筛选').click()
    expect(page.locator('.sky-bs[open]')).to_be_visible()
    page.mouse.click(5, 5)
    expect(page.locator('.sky-bs[open]')).to_have_count(0)

    drawer = page.locator('#drawer-trigger')
    drawer.click()
    panel = page.locator('dialog[data-drawer-side="right"][open]')
    expect(panel).to_be_visible()
    assert panel.evaluate('el => el.matches(":modal")'), ('抽屉未进入模态层', width)
    page.keyboard.press('Escape')
    expect(page.locator('dialog[open]')).to_have_count(0)
    assert drawer.evaluate('el => el === document.activeElement'), ('抽屉关闭后焦点未归还', width)

    page.get_by_role('button', name='打开确认').click()
    expect(page.locator('dialog[open]')).to_have_count(1)
    page.keyboard.press('Escape')
    expect(page.locator('dialog[open]')).to_have_count(0)

    page.evaluate('window.scrollTo(0, document.body.scrollHeight)')
    page.wait_for_function('window.scrollY > 100')
    header = page.locator('.sky-c-site-header')
    sticky_top = header.evaluate('el => el.getBoundingClientRect().top')
    assert abs(sticky_top) <= 1, ('粘性页头未固定在顶部', width, sticky_top)

    if width == 375:
        page.locator('.sky-nav-burger').click()
    nav = page.locator('.sky-c-site-nav')
    nav.get_by_role('link', name='商品').click()
    page.wait_for_function('window.scrollY > 0')
    page.wait_for_timeout(300)
    measure = page.evaluate('''() => {
        const header = document.querySelector('.sky-c-site-header').getBoundingClientRect();
        const target = document.querySelector('#catalog-wide').getBoundingClientRect();
        return {headerBottom: header.top + header.height, targetTop: target.top, targetBottom: target.bottom,
            viewport: innerHeight};
    }''')
    assert measure['targetBottom'] > 0 and measure['targetTop'] < measure['viewport'], ('锚点目标不在视口', width, measure)
    overlap = round(max(0, measure['headerBottom'] - measure['targetTop']))
    if overlap > 1:
        audit['findings'].append(dict(category='space', rule='anchor-cover', target='#catalog-wide', level='review',
                                      detail=f'粘性页头遮住锚点目标 {overlap}px，检查滚动偏移'))
    metrics[str(width)] = dict(anchor_cover_px=overlap, sticky_top=round(sticky_top, 1))

    if evidence:
        page.screenshot(path=Path(evidence) / 'current/combination' / f'combined-{width}.png')
    samples.append(dict(width=width, audit=audit))
    ctx.close()


def preview(browser):
    ctx = browser.new_context(viewport={'width': 1440, 'height': 960}, locale='zh-CN',
                              reduced_motion='reduce', service_workers='block')
    ctx.route('**/*', respond)
    page = ctx.new_page()
    page.set_default_timeout(4000)
    page.on('pageerror', lambda e: errors.append(f'preview 脚本异常 {str(e)[:140]}'))
    page.goto(origin + '/page-preview.html')
    page.wait_for_function('''() => document.fonts.status === 'loaded' &&
        document.querySelectorAll('.sky-product-list-item').length >= 4 &&
        Array.from(document.querySelectorAll('[data-site-catalog]')).every(el => el.getAttribute('data-site-simulated') === 'true') &&
        !Array.from(document.querySelectorAll('.sky-product-list-item')).some(el =>
            el.getAnimations().some(a => a.timeline === document.timeline && a.playState === 'running' &&
                a.effect.getTiming().iterations !== Infinity))''')
    expect(page.locator('.sky-preview-notice')).to_have_count(1)
    expect(page.locator('[data-site-catalog]')).to_have_count(2)
    for root in page.locator('[data-site-catalog]').all():
        expect(root.locator('.sky-product-list-item')).to_have_count(2)
    assert not unique_ids(page), '预览页含重复 DOM ID'
    ctx.close()


def single_sync(browser):
    ctx = browser.new_context(viewport={'width': 1440, 'height': 960}, locale='zh-CN',
                              reduced_motion='reduce', service_workers='block')
    ctx.route('**/*', respond)
    page = ctx.new_page()
    page.set_default_timeout(4000)
    page.on('pageerror', lambda e: errors.append(f'single 脚本异常 {str(e)[:140]}'))
    page.goto(origin + '/single-publish.html')
    ready(page, 12)
    root = page.locator('.sky-c-list-single')
    with page.expect_response(lambda r: '/api/site/product/catalog' in r.url and 'page=2' in r.url):
        root.locator('[data-catalog-page="2"]').click()
    expect(root.locator('.sky-product-list-title').first).to_have_text('组合商品 13')
    assert 'page=2' in urlsplit(page.url).query, ('单目录翻页未同步地址栏', page.url)
    ctx.close()


samples, metrics, errors = [], {}, []
with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.getenv('GOWP_CHROME', '/usr/bin/google-chrome'),
                                 args=['--no-sandbox', '--disable-background-networking'])
    try:
        for width in (1440, 768, 375):
            run(browser, width, samples, metrics)
        preview(browser)
        single_sync(browser)
        assert not errors, errors
    finally:
        browser.close()
print(json.dumps(dict(samples=samples, metrics=dict(checks=metrics, catalog_requests=[]))))
