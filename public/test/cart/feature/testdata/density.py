"""同一工程逐档核对正式目录和后台列表，分页靠真实链接推进，不注入 DOM 或接口响应。"""
from pathlib import Path
from urllib.parse import parse_qs, quote, urlsplit

from playwright.sync_api import expect


CARDS = '.sky-product-list-item'
TABLE = '#adminMainContent table.data-table tbody tr'
EMPTY = {'products': '还没有商品', 'orders': '这个工程还没有订单',
         'inventory/skus': '这个仓里还没有货', 'inventory/skus-catalog': '还没有 SKU 主档'}
FIELDS = {'products': '.row-title-link strong', 'orders': '.row-title-link code, td[data-label="金额"] strong',
          'inventory/skus': '.cell-stack code', 'inventory/skus-catalog': 'td[data-label="SKU 编码"] code'}


def amount(row):
    return f"{row['Cents'] // 100}.{row['Cents'] % 100:02d}"


def wait_for_catalog(page):
    # 触发真实懒加载，不能将尚未进入视口的图片当成解码成功。
    for image in page.locator(CARDS + ' img').all():
        if not image.evaluate('img => img.complete'):
            image.scroll_into_view_if_needed()
    # 卡片错峰入场时坐标不同；按动画的真实终态测量，不能将位移途中的同一行判为两行。
    page.wait_for_function('''() => document.fonts.status === 'loaded' &&
        Array.from(document.querySelectorAll('.sky-product-list-item img')).every(i => i.complete) &&
        Array.from(document.querySelectorAll('.sky-product-list-item')).every(el =>
            !el.getAnimations().some(a => a.timeline === document.timeline && a.playState === 'running' &&
                a.effect.getTiming().iterations !== Infinity))''')


def card_values(cards, horizontal=False):
    return cards.evaluate_all('''(cards, horizontal) => cards.map(card => {
        const link = card.querySelector('.sky-product-list-title a');
        const img = card.querySelector('img[data-catalog-image]');
        const loaded = img && img.naturalWidth > 0 && img.width >= (horizontal ? 64 : card.clientWidth * .5);
        return [link.innerText, link.href, card.querySelector('.sky-product-list-price').innerText,
            img?.src || '', loaded];
    })''', horizontal)


def components(open_page, origin, records, layout, quality, evidence):
    samples = []
    for width in (1440, 768, 375):
        page = open_page(width)
        for query, rows in [('', records), ('?q=TS003', records[2:3]), ('?q=TS999', [])]:
            with page.expect_response(lambda r: urlsplit(r.url).path == '/api/site/product/catalog') as reply:
                page.goto(origin + '/shop' + query)
            data = reply.value.json()['data']
            assert data['total'] == len(rows), ('目录总数不符', query, data.get('total'), len(rows), data.get('page'), data.get('pageSize'))
            expect(page.locator('[data-site-catalog]:not([aria-busy]):not([data-site-error])')).to_have_count(9)
            expect(page.locator(CARDS)).to_have_count(9 * len(rows))
            wait_for_catalog(page)
            assert page.evaluate('document.documentElement.scrollWidth <= innerWidth + 1')
            for limit in (320, 560, 960):
                for mode in ('grid', 'auto', 'list'):
                    root = f'.sky-c-box-{mode}-{limit}'
                    box = page.locator(root)
                    state = f'components/{mode}-{limit}-rows-{len(rows)}'
                    actual = box.evaluate('el => el.clientWidth')
                    assert abs(actual - min(limit, width)) <= 1, (state, width, actual)
                    cards = box.locator(CARDS)
                    expect(cards).to_have_count(len(rows))
                    if not rows:
                        expect(box.locator('.sky-product-list-empty')).to_have_text('暂无商品')
                    expected = {origin + r['Path']: r for r in rows}
                    for name, href, price, src, loaded in card_values(cards, mode == 'list'):
                        row = expected.pop(href)
                        assert (name, ''.join(price.split()), src) == (row['Name'], '¥' + amount(row), row['Image'])
                        assert not src or loaded, (state, width, '主图未加载或过窄')
                    assert not expected
                    items = CARDS if rows else '.sky-product-list-empty'
                    fields = ['.sky-product-list-title', '.sky-product-list-price'] if rows else []
                    # 每次先定位当前容器，不能把上一个样本的内容算成它的首屏留白。
                    box.evaluate("el => el.scrollIntoView({block:'start',behavior:'instant'})")
                    audit = page.evaluate(quality, dict(root=root, items=items, required=fields))
                    # 容器本身有响应式内边距，列数要用可用内容宽度，而不是 maxWidth。
                    available, gap, rem = box.evaluate('''el => {
                        const style = getComputedStyle(el);
                        const grid = el.querySelector('.sky-product-list-items');
                        return [el.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight),
                            grid ? parseFloat(getComputedStyle(grid).columnGap) : 0,
                            parseFloat(getComputedStyle(document.documentElement).fontSize)];
                    }''')
                    columns = 1
                    if mode == 'grid':
                        # 320 侧栏应收为单列；560 的手机双列是作者显式选择。
                        if width == 375:
                            columns = 2 if limit == 560 else 1
                        else:
                            columns = 1 if limit == 320 else 3
                    elif rows and width >= 768 and mode == 'auto':
                        columns = max(1, (available + gap) // (15 * rem + gap))
                    report = page.evaluate(layout, dict(root=root, items=items, columns=columns if rows else 0))
                    assert report['measured'] == max(1, len(rows)) and not report['errors'], (state, width, report)
                    if evidence:
                        box.screenshot(path=Path(evidence) / f'{state}-{width}.png')
                    samples.append(dict(page='/shop', state=state, theme='site', width=width, audit=audit))
        page.context.close()
    return samples


def catalog(page, origin, records, sample, keyword=''):
    expected = {r['ID']: r for r in records}
    seen = set()
    pages = max(1, (len(records) + 11) // 12)
    for number in range(1, pages + 1):
        with page.expect_response(lambda r: urlsplit(r.url).path == '/api/site/product/catalog') as reply:
            if number == 1:
                page.goto(origin + '/shop' + ('?q=' + quote(keyword) if keyword else ''))
            else:
                page.locator(f'[data-catalog-page="{number}"]').click()
        payload = reply.value.json()['data']
        assert (payload['total'], payload['page'], payload['pageSize']) == (len(records), number, 12)
        page.locator('[data-site-catalog]:not([aria-busy]):not([data-site-error])').wait_for()
        if pages > 1:
            expect(page.locator('[data-catalog-pager] [aria-current]')).to_have_text(f'{number} / {pages}')
        cards = page.locator(CARDS)
        count = min(12, len(records) - len(seen))
        expect(cards).to_have_count(count)
        assert len(payload['items']) == count
        if not records:
            expect(page.locator('.sky-product-list-empty')).to_have_text('暂无商品')
        wait_for_catalog(page)
        actual = card_values(cards)
        missing = []
        for i, (item, values) in enumerate(zip(payload['items'], actual, strict=True)):
            key = item['id']
            assert key in expected and key not in seen, (number, i)
            seen.add(key)
            row = expected[key]
            name, href, price, src, loaded = values
            assert (name, href, ''.join(price.split()), src) == (row['Name'], origin + row['Path'], '¥' + amount(row), row['Image']), (number, i, values)
            if row['Image']:
                assert loaded, (number, i, '主图加载失败或宽度不足')
            else:
                missing.append(i)
        sample(page, 'shop', number, count, keyword, missing)
    assert seen == set(expected)


def admin_rows(page, project, route, records, sample, keyword=''):
    key = {'products': 'ID', 'orders': 'Order'}.get(route, 'SKU')
    expected = {r[key]: r for r in records}
    seen = set()
    size = 100 if route == 'inventory/skus-catalog' else 20
    if keyword:
        field = page.locator('.filter-fields input[name=keyword]')
        if not field.is_visible():
            page.locator('[data-mobile-filter-toggle]').click()
        field.fill(keyword)
        field.press('Enter')
        page.wait_for_url(lambda url: parse_qs(urlsplit(url).query).get('keyword') == [keyword])
        expect(field).to_have_value(keyword)
    rows = page.locator(TABLE)
    infinite = page.viewport_size['width'] == 375 and len(records) > size
    if infinite:
        expect(page.locator('.list-card.is-infinite')).to_have_count(1)
    for number in range(1, max(1, (len(records) + size - 1) // size) + 1):
        start = (number - 1) * size
        end = min(len(records), start + size)
        if number > 1:
            if infinite:
                # 窄屏卡片模式隐藏分页器。滚动触发正式续载，核对累计行数。
                rows.last.scroll_into_view_if_needed()
                expect(rows).to_have_count(end)
                expect(page.locator(TABLE + '[data-infinite-row]')).to_have_count(end - size)
                rows.nth(start).evaluate("el => el.scrollIntoView({block:'center',behavior:'instant'})")
            else:
                page.locator('a.pagination-btn').filter(has_text='下一页').click()
        query = parse_qs(urlsplit(page.url).query)
        assert query['project'] == [project] and (not keyword or query['keyword'] == [keyword])
        if len(records) > size and (not infinite or number == 1):
            expect(page.locator('.pagination-btn.is-active')).to_have_text(str(number))
            expect(page.locator('.pagination-info')).to_have_text(f'共 {len(records)} 条，第 {start+1}-{end} 条')
        visible = end if infinite else end - start
        expect(rows).to_have_count(max(1, visible))
        if not records:
            empty = '没有符合条件的商品' if keyword and route == 'products' else EMPTY[route]
            expect(rows.locator('td[colspan]')).to_contain_text(empty)
        else:
            actual = rows.evaluate_all('''rows => rows.map(tr => [tr.querySelector('[data-check-item]')?.value,
                tr.querySelector('.cell-stack code')?.innerText, Array.from(tr.cells, td => td.innerText.trim())])''')
            if infinite:
                # 重新核对整个已加载前缀，防止追加时替换掉旧行。
                seen.clear()
            for i, (product, sku, cells) in enumerate(actual):
                identity = {'products': product, 'orders': cells[1], 'inventory/skus': sku}.get(route, cells[1])
                assert identity in expected and identity not in seen, (route, number, i, identity)
                seen.add(identity)
                row = expected[identity]
                stock = row['Stock']
                if route == 'products':
                    price = amount(row)
                    assert cells[1:3] == [row['Name'], '已上架'] and cells[4:7] == [str(stock-1), f'{price} ~ {price}', str(stock)], cells
                elif route == 'orders':
                    assert cells[2] == '待处理' and cells[5] == '¥' + amount(row) and 'shop_test' in cells[6], cells
                elif route == 'inventory/skus':
                    assert '深圳仓' in cells[2] and ' '.join(cells[3].split()) == f'{stock} 预占 1 · 可售 {stock-1}', cells
                else:
                    assert cells[5:8] == [str(stock), str(stock-1), '1'], cells
        sample(page, route, number, visible, keyword, appended=infinite and number > 1)
    assert seen == set(expected)


def sweep(open_page, origin, project, rows, probes, check):
    layout, quality, visual = [(probes / (name + '.js')).read_text(encoding='utf-8') for name in ('layout', 'quality', 'visual')]
    samples = []

    def sample(page, route, number, count, keyword, missing=(), appended=False):
        site = route == 'shop'
        width = page.viewport_size['width']
        if not site:
            expect(page.locator('html')).to_have_attribute('data-theme', theme)
        label = ('hit' if count else 'miss') if keyword else f'p{number}'
        state = f"density/{theme}-{route.replace('/', '-')}-{len(rows)}-{label}"
        root = '.sky-c-catalog-section' if site else '#adminMainContent'
        items = (CARDS if count else '.sky-product-list-empty') if site else 'table.data-table tbody tr'
        fields = ['.sky-product-list-title', '.sky-product-list-price'] if site and count else []
        columns = {375: 1, 768: 2, 1440: 3}[width] if site and count else 0
        if not appended:
            page.evaluate("window.scrollTo({top:0,behavior:'instant'})")
        check(page, state, full_page=site)
        audit = page.evaluate(quality, dict(root=root, items=items, required=fields, primary='.btn-primary'))
        report = page.evaluate(layout, dict(root=root, items=items, columns=columns))
        assert report['measured'] == max(1, count) == audit['coverage']['space'], (state, report)
        if count:
            selector = '.sky-product-list-title a, .sky-product-list-price' if site else FIELDS[route]
            text = page.evaluate('(selector) => (' + visual + ')(selector,"body",false)', selector)
            assert text['measured'] + len(text['review']) == count * (2 if site or route == 'orders' else 1), (state, text)
            for detail in text['errors']:
                audit['findings'].append(dict(category='content', rule='readability', target=selector, level='error', detail=detail))
            for rule in ('advice', 'review'):
                if text[rule]:
                    audit['findings'].append(dict(category='content', rule='text-' + rule, target=selector, level='review',
                        detail=f"共 {len(text[rule])} 处，首例：{text[rule][0]}"))
        for level, details in [('error', report['errors']), ('review', report['advice'])]:
            for detail in details:
                audit['findings'].append(dict(category='space', rule='layout', target=items, level=level, detail=detail))
        if missing:
            audit['findings'].append(dict(category='content', rule='missing-cover', target=f'card{missing}',
                level='review', detail='商品未配置主图，核对同排卡片留白'))
        samples.append(dict(page=urlsplit(page.url).path, state=state, theme=theme, width=width, audit=audit))

    for width in (375, 768, 1440):
        theme = 'site'
        page = open_page(width)
        catalog(page, origin, rows, sample)
        if len(rows) == 100:
            catalog(page, origin, rows[2:3], sample, 'TS003')
            catalog(page, origin, [], sample, 'TS999')
        page.context.close()
        for theme in ('light', 'dark'):
            page = open_page(width)
            page.add_init_script(f"localStorage.setItem('theme', '{theme}')")
            for route in EMPTY:
                target = f'/admin/{route}?project={project}' + ('&size=100' if route == 'inventory/skus-catalog' else '&limit=20')
                if route == 'products':
                    target = '/admin/dev-login?to=' + quote(target, safe='')
                response = page.goto(origin + target)
                assert response.ok, (route, response.status)
                admin_rows(page, project, route, rows, sample)
                if len(rows) == 100 and route != 'inventory/skus-catalog':
                    admin_rows(page, project, route, rows[2:3], sample, rows[2]['Order'] if route == 'orders' else 'TS003')
                    admin_rows(page, project, route, [], sample, 'TS999')
            page.context.close()
    return samples
