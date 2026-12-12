"""逐页验收真实编译产物。仅替换测试媒体和只读业务端口，任何其他请求都阻断。"""
import json
import os
from pathlib import Path
import re
import sys
from urllib.parse import urlsplit

from playwright.sync_api import expect, sync_playwright


root = Path(sys.argv[1])
repo = Path(__file__).resolve().parents[3]
quality = (repo / 'pkg/test/browser/quality.js').read_text(encoding='utf-8')
visual = (repo / 'pkg/test/browser/visual.js').read_text(encoding='utf-8')
evidence = os.getenv('GOWP_TEST_EVIDENCE')
files = {'/' + path.name: path for path in root.glob('*.html')}
media = {f'/static/img/{path.name}': path for path in (repo / 'internal/templates/static/img').glob('*.svg')}
photo = '<svg xmlns="http://www.w3.org/2000/svg" width="480" height="320"><rect width="480" height="320" fill="#d9e8ea"/><circle cx="240" cy="160" r="90" fill="#355b83"/></svg>'
# 服务端字段样本对应的离线读取结果。交易正确性仍由真实商城链路验证。
reads = {
    '/api/site/user/session': dict(authenticated=False),
    '/api/site/cart': dict(items=[], itemCount=0, total=0, empty=True, currency='CNY'),
    '/api/site/checkout/payment-methods': [],
    '/api/site/product/catalog': dict(items=[dict(id='row-1', name='示例商品', url='/shop/p1', price=9900,
        maxPrice=9900, images=['https://example.test/p.jpg'])], page=1, pageSize=12, total=1),
    '/api/site/product/variants': [dict(id='v1', known=True, enabled=True, price=9900, available=10),
                                   dict(id='v2', known=True, enabled=True, price=10900, available=7)],
    '/api/site/search': dict(articles=[], products=[]),
}


def respond(route):
    url = urlsplit(route.request.url)
    if route.request.method == 'GET':
        if url.netloc == 'builder.test':
            if url.path in files:
                return route.fulfill(path=files[url.path], content_type='text/html;charset=UTF-8')
            if url.path in media:
                return route.fulfill(path=media[url.path], content_type='image/svg+xml')
            if url.path in reads:
                return route.fulfill(json=dict(code=200, data=reads[url.path]), headers={'X-CSRF-Token': 'fixture'})
        if url.netloc == 'example.test' and route.request.resource_type == 'image':
            return route.fulfill(body=photo, content_type='image/svg+xml')
        if url.netloc == 'example.test' and route.request.resource_type == 'media':
            return route.fulfill(body=b'', content_type='video/mp4')
    errors.append(f'{current}: 未登记请求 {route.request.method} {url.path}')
    route.abort()


# 每个内容样本都必须呈现一项已知业务值，不能靠空外框或预览提示通过。
texts = {
    'accordion': '一', 'addToCart': '加入购物车', 'announcementbar': '限时优惠',
    'articleContent': '正文内容', 'articleList': '示例文章', 'articleTags': '#设计', 'articleToc': '第一章',
    'badge': '新品', 'barlist': '搜索', 'bottomsheet': '打开', 'brandlogo': 'ACME', 'breadcrumb': '详情',
    'button': '外链', 'card': '正文', 'cardstack': '子内容', 'cartIcon': '购物车', 'catalogExplorer': '精选目录',
    'checkoutForm': '联系信息', 'collectionLoop': '示例商品', 'container': '子内容', 'cookiebanner': '同意',
    'datalist': '材质', 'dialog': '打开', 'divider': '分隔', 'entityComments': '读者评论', 'entityExtraSlot': '块内标题',
    'faq': '问', 'filterchips': '热卖', 'flowmenu': '首页', 'form': '姓名', 'globalref': '块内标题',
    'heading': '高亮标题', 'infobox': '信息框标题', 'infoboxcarousel': '第一张', 'languages': 'English',
    'layoutSlot': '块内标题', 'list': '项', 'marquee': '子内容', 'multicard': '基础', 'orderList': '订单中心',
    'postNav': '前一篇', 'pricingtoggle': '99', 'productBrands': 'SONIC', 'productCategories': '耳机',
    'productNav': '旗舰耳机', 'productSelector': '颜色', 'productSpecs': '32Ω', 'productTabs': '推荐好物',
    'progress': '完成度', 'quote': '引用内容', 'sidebarcollapse': '后台', 'slider': '子内容', 'statcard': '24,800',
    'stepper': '确认', 'table': '甲', 'tabs': '子内容', 'text': '正文', 'timeline': '灵感', 'treemenu': '产品',
}
controls = {
    'arcgallery': '.sky-ag-item img', 'compareimage': '.sky-ci-handle', 'countdown': '.cd-item',
    'counter': '.sky-counter-value', 'dockmenu': '.sky-dock-link', 'fabmenu': 'summary', 'gallery': 'img',
    'hamburger': 'summary', 'icon': 'svg', 'image': '.sky-image-media', 'imagecarousel': '.sky-imgcarousel-img',
    'nav': '.sky-nav-burger, a[href]', 'productGallery': '[data-pg-main]', 'productHotspot': '[data-ph-dot]',
    'productList': '.sky-product-list-price', 'rating': '.sky-star svg', 'searchResults': 'input[name=q]',
    'shapedivider': 'svg', 'social_buttons': '.sky-social-btn', 'userForms': 'input[type=password]',
    'video': '.sky-video-play',
}


def exercise(page, name):
    # 只操作发布页：通过用户输入验证可观察的状态变化，不调用组件的内部方法。
    if name in ('accordion', 'faq', 'hamburger', 'fabmenu', 'sidebarcollapse', 'treemenu'):
        box = page.locator('details').first
        summary = box.locator('summary').first
        opened = box.evaluate('el => el.open')
        summary.click()
        assert box.evaluate('el => el.open') != opened
        summary.press('Enter')
        assert box.evaluate('el => el.open') == opened
    elif name in ('dialog', 'bottomsheet'):
        page.locator('[data-dialog-open], [data-sheet-open]').click()
        expect(page.locator('dialog')).to_be_visible()
        page.keyboard.press('Escape')
        expect(page.locator('dialog')).to_be_hidden()
    elif name == 'tabs':
        page.locator('.sky-tabs-tab').last.click()
        expect(page.locator('#sky-tabs-panel-n1-1')).to_be_visible()
        expect(page.locator('#sky-tabs-panel-n1-0')).to_be_hidden()
        page.keyboard.press('ArrowLeft')
        expect(page.locator('#sky-tabs-panel-n1-0')).to_be_visible()
    elif name == 'compareimage':
        page.locator('input[type=range]').press('ArrowRight')
        expect(page.locator('input[type=range]')).to_have_value('41')
        assert page.locator('[data-compare-image]').evaluate("el => el.style.getPropertyValue('--sky-ci-pos')") == '41%'
    elif name == 'filterchips':
        chip = page.locator('.sky-chip').last
        chip.click()
        expect(chip).to_have_attribute('aria-pressed', 'true')
        expect(page.locator('input[name=tag]')).to_have_count(2)
    elif name == 'pricingtoggle':
        page.locator('.sky-pt-btn').last.click()
        expect(page.locator('.sky-pt-amount')).to_have_text('¥990')
        page.locator('.sky-pt-btn').first.click()
        expect(page.locator('.sky-pt-amount')).to_have_text('¥99')
    elif name == 'multicard':
        page.locator('.sky-mc-card').last.click()
        expect(page.locator('.sky-mc-check').last).to_be_checked()
    elif name == 'productGallery':
        page.locator('[data-pg-thumb]').last.click()
        expect(page.locator('[data-pg-main]')).to_have_attribute('src', 'https://example.test/b.jpg')
        page.locator('[data-pg-open]').click()
        expect(page.locator('[data-pg-dialog]')).to_be_visible()
        page.keyboard.press('Escape')
        expect(page.locator('[data-pg-dialog]')).to_be_hidden()
    elif name == 'productSelector':
        page.locator('.sky-selector-values label').last.click()
        expect(page.locator('[data-variant-row=v2]')).to_be_visible()
        expect(page.locator('[data-variant-row=v1]')).to_be_hidden()
        expect(page.locator('[data-variant-row=v2]')).to_contain_text('库存充足')
    elif name == 'productHotspot':
        page.locator('[data-ph-close]').click()
        dot = page.locator('[data-ph-dot]')
        expect(dot).to_have_attribute('aria-expanded', 'false')
        dot.click()
        expect(dot).to_have_attribute('aria-expanded', 'true')
    elif name == 'cookiebanner':
        page.locator('[data-cookie-choice=reject]').click()
        expect(page.locator('[data-cookie-banner]')).to_be_hidden()
    elif name == 'form':
        field = page.locator('#sky-form-n1-name')
        assert not field.evaluate('el => el.checkValidity()')
        field.fill('周末配送')
        assert field.evaluate('el => el.checkValidity()')
    elif name in ('slider', 'imagecarousel'):
        dots = page.locator('.sky-slider-dot, .sky-ifc-dot')
        dots.last.click()
        page.wait_for_function("document.querySelectorAll('.sky-slider-dot, .sky-ifc-dot')[1]?.classList.contains('is-active')")
    else:
        return False
    return True


def contrast(page, box, name, width):
    """交互文字在默认与悬停态都要可读；纯图标按钮只查可访问名，由无障碍用例负责。"""
    page.mouse.move(0, 0)
    targets = box.locator(':is(a,button,summary,input[type=submit],input[type=button],label)').filter(has_text=re.compile(r'\S'))
    measured = unchecked = probed = 0
    for i in range(min(targets.count(), 6)):
        el = targets.nth(i)
        if not el.is_visible():
            continue
        el.scroll_into_view_if_needed()
        el.evaluate("el => el.setAttribute('data-audit-contrast', '')")
        base = page.evaluate('((' + visual + ')("[data-audit-contrast]", "label", false))')
        # 悬停才展开的下拉/子菜单在指针移开时本就隐藏，不算可测样本。
        if any('不可见' in err for err in base['errors']):
            el.evaluate("el => el.removeAttribute('data-audit-contrast')")
            unchecked += 1
            continue
        states = [('默认', base)]
        try:
            el.hover(timeout=1500)
            page.wait_for_timeout(40)
            states.append(('悬停', page.evaluate('((' + visual + ')("[data-audit-contrast]", "label", false))')))
        except Exception:
            pass
        finally:
            el.evaluate("el => el.removeAttribute('data-audit-contrast')")
        page.mouse.move(0, 0)
        probed += 1
        for state, result in states:
            if result['errors']:
                raise AssertionError(f'{name} {width}px 交互文字{state}态不可读：{result["errors"][:2]}')
            if not result['measured'] and result['review']:
                unchecked += 1
            measured += result['measured']
    return dict(measured=measured, unchecked=unchecked, probed=probed)


def composition(page):
    """同一页多个浮层：重扫不重复绑定，Esc 只关最上层。"""
    page.goto('https://builder.test/_composition.html')
    page.wait_for_function("document.fonts.status === 'loaded' && document.querySelectorAll('[data-video-lightbox]').length === 2")
    page.evaluate("for (let i = 0; i < 2; i++) window.WBUI && window.WBUI.scan && window.WBUI.scan(document)")
    facades = page.locator('[data-video-lightbox]')
    facades.nth(0).evaluate('el => el.click()')
    page.wait_for_function("document.querySelectorAll('[data-sky-video-overlay]').length === 1")
    facades.nth(1).evaluate('el => el.click()')
    page.wait_for_function("document.querySelectorAll('[data-sky-video-overlay]').length === 2")
    page.keyboard.press('Escape')
    page.wait_for_function("document.querySelectorAll('[data-sky-video-overlay]').length === 1")
    page.keyboard.press('Escape')
    page.wait_for_function("document.querySelectorAll('[data-sky-video-overlay]').length === 0")


def inspect(page, typ, mode, width):
    selector = '.sky-c-n1-b-block-heading' if typ == 'core.layoutSlot' else '.sky-c-n1'
    page.goto(f'https://builder.test/{typ}-{mode}.html')
    page.wait_for_function('''() => document.fonts.status === 'loaded' &&
        !document.querySelector('[data-site-read][aria-busy=true]') &&
        !document.getAnimations().some(a => a.timeline === document.timeline && a.playState==='running' &&
            a.effect.getTiming().iterations!==Infinity)''')
    assert page.locator('.sky-preview-notice').count() == int(mode == 'preview'), '预览提示不匹配'
    assert page.locator('[data-site-error]').count() == 0, '动态读取失败'
    assert page.locator(selector).count() == 1, '缺失或重复组件根'
    assert page.evaluate('document.documentElement.scrollWidth <= innerWidth + 1'), '整页横向溢出'
    # 不用懒加载中的空图框充当图片；仅检查当前画面真正显示的图片。
    page.wait_for_function('''() => Array.from(document.images).every(img => {
        const rect = img.getBoundingClientRect();
        return !rect.width || !rect.height || rect.top >= innerHeight || rect.bottom <= 0 ||
            !img.checkVisibility({visibilityProperty:true, opacityProperty:true}) || (img.complete && img.naturalWidth > 0);
    })''')
    assert page.evaluate('''() => {
        const ids = Array.from(document.querySelectorAll('[id]'), el => el.id).filter(Boolean);
        return new Set(ids).size === ids.length;
    }'''), '组件生成了重复 ID'
    # 固定定位的浮动控件不占文档流，空 body 的高度不能代表控件本身。
    fixed = {'core.cookiebanner': '.sky-cb-text', 'core.fabmenu': '.sky-fab-main'}
    host, items = (selector, fixed[typ]) if typ in fixed else ('body', selector)
    name = typ.removeprefix('core.')
    box = page.locator(selector)
    if name in texts:
        assert texts[name] in box.inner_text(), '缺少样本内容：' + texts[name]
    elif name == 'spacer':
        assert box.evaluate('el => el.offsetHeight') == {375: 24, 768: 48, 1440: 80}[width], '间隔高度不符'
    elif name in controls:
        target = box if name == 'icon' else box.locator(controls[name])
        assert target.evaluate_all('els => els.some(el => el.checkVisibility({visibilityProperty:true, opacityProperty:true}) && el.getBoundingClientRect().width > 0 && el.getBoundingClientRect().height > 0)'), '缺少可见控件：' + controls[name]
    else:
        raise AssertionError('缺少组件内容契约')
    audit = page.evaluate(quality, dict(root=host, items=items, primary='.btn-primary', geometryOnly=name == 'spacer'))
    assert audit['coverage']['space'] == 1, '组件不可见'
    if evidence:
        page.screenshot(path=Path(evidence) / 'current/builder' / f'{typ}-{mode}-{width}.png')
    report = dict(type=typ, mode=mode, width=width, audit=audit)
    if mode == 'publish':
        report['contrast'] = contrast(page, box, name, width)
        report['interacted'] = exercise(page, name)
    return report


samples, errors = [], []
with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.getenv('GOWP_CHROME', '/usr/bin/google-chrome'),
        args=['--no-sandbox', '--disable-background-networking'])
    for width in (375, 768, 1440):
        for mode in ('publish', 'preview'):
            ctx = browser.new_context(viewport=dict(width=width, height=900), locale='zh-CN', has_touch=width == 375,
                                      reduced_motion='reduce', service_workers='block')
            ctx.route('**/*', respond)
            page = ctx.new_page()
            page.set_default_timeout(2500)
            page.on('pageerror', lambda e: errors.append(f'{current}: 脚本异常 {str(e)[:120]}'))
            page.on('console', lambda m: errors.append(f'{current}: {m.text[:120]}') if m.type == 'error' else None)
            for path in sorted(root.glob(f'*-{mode}.html')):
                typ = path.name.removesuffix(f'-{mode}.html')
                current = f'{typ}-{mode}-{width}'
                try:
                    samples.append(inspect(page, typ, mode, width))
                except Exception as exc:
                    errors.append(f'{current}: {str(exc)[:180]}')
                    if evidence:
                        page.screenshot(path=Path(evidence) / 'current/builder' / f'{current}.png')
            if mode == 'publish' and width == 1440:
                try:
                    composition(page)
                except Exception as exc:
                    errors.append(f'composition-{width}: {str(exc)[:200]}')
            ctx.close()
    browser.close()
if errors:
    sys.exit('\n'.join(errors))
print(json.dumps(samples))
