"""只访问每个用例新建的回环宿主；点选、保存、发布均从真实编辑器 UI 进入。"""
import os
import sys
from urllib.parse import urlsplit

from playwright.sync_api import sync_playwright

origin, width = sys.argv[1], int(sys.argv[2])
mobile = width < 761
with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.getenv('GOWP_CHROME', '/usr/bin/google-chrome'),
        args=['--disable-background-networking', '--disable-component-update', '--disable-sync', '--no-first-run',
              '--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1'])
    context = browser.new_context(viewport={'width': width, 'height': 800 if width == 360 else 839 if mobile else 850},
                                  has_touch=mobile, is_mobile=mobile, device_scale_factor=2.625 if mobile else 1, service_workers='block')
    def isolate(ctx):
        ctx.route('**/*', lambda route: route.continue_() if route.request.url.startswith(origin + '/') else route.abort())
    isolate(context)
    page = context.new_page()
    page.set_default_timeout(6000)
    errors, writes = [], []
    page.on('pageerror', lambda exc: errors.append(str(exc)))
    page.on('request', lambda req: writes.append(urlsplit(req.url).path) if req.method == 'POST' and urlsplit(req.url).path.startswith('/api/page/') else None)
    page.goto(origin + '/editor')
    page.wait_for_function('window.__wb && window.__wb.doc')
    frame = page.frame_locator('#wb-canvas')
    panel = page.locator('#wb-inspector')
    pick = page.locator('select[data-wb-heading-link]')

    def click(el):
        el.tap() if mobile else el.click()

    def canvas_node(node):
        return frame.locator('.sky-c-' + node)

    def close_mobile():
        if mobile and panel.is_visible():
            click(page.locator('#wb-library-close'))
            assert not panel.is_visible() and not page.evaluate('__wb.immersive')

    def select_node(node):
        def sample(stage):
            return page.evaluate("""([node,stage])=>{const f=document.querySelector('#wb-canvas'),d=f.contentDocument,e=d.querySelector('.sky-c-'+node),r=e?.getBoundingClientRect(),fr=f.getBoundingClientRect();const out=x=>x?{tag:x.tagName,id:x.id,cls:String(x.className),rect:x.getBoundingClientRect().toJSON()}:null;return {stage,node,selected:__wb.selectedId,frame:fr.toJSON(),nodeRect:r?.toJSON(),hit:r?out(d.elementFromPoint(r.x+r.width/2,r.y+r.height/2)):null,outer:r?out(document.elementFromPoint(fr.x+(r.x+r.width/2)*fr.width/f.clientWidth,fr.y+(r.y+r.height/2)*fr.height/f.clientHeight)):null,tools:[...document.querySelectorAll('[class*=quick],[class*=safe],[class*=toolbar]')].filter(x=>x.getBoundingClientRect().width).map(out),events:window.__headingEvents||[],innerEvents:d.__headingEvents||[]}}""", [node, stage])
        print('选择诊断', sample('关闭前'), flush=True)
        close_mobile()
        page.evaluate("""()=>{window.__headingEvents=[];const d=document.querySelector('#wb-canvas').contentDocument;d.__headingEvents=[];for(const doc of [document,d]){if(doc.__headingHook)continue;doc.__headingHook=true;for(const type of ['pointerdown','pointerup','click','touchstart'])doc.addEventListener(type,e=>{const t=e.target;(doc===document?window:doc).__headingEvents.push({type,x:e.clientX,y:e.clientY,tag:t.tagName,id:t.id,cls:String(t.className)})},true)}}""")
        print('选择诊断', sample('点击前'), flush=True)
        click(canvas_node(node))
        print('选择诊断', sample('点击后'), flush=True)
        page.wait_for_function('id => __wb.selectedId === id', arg=node)
        assert panel.is_visible()

    def wait_props(expr):
        page.wait_for_function(expr)

    # 用真实视口坐标，不调用编辑器 select()，也不从侧栏点结构树绕过遮挡。
    heading = canvas_node('intro')
    heading.wait_for()
    box = heading.bounding_box()
    x, y = box['x'] + box['width'] / 2, box['y'] + box['height'] / 2
    hit = page.evaluate('([x,y])=>document.elementFromPoint(x,y)?.id', [x, y])
    assert hit == 'wb-canvas' and panel.is_visible() != mobile, (width, hit)
    page.touchscreen.tap(x, y) if mobile else page.mouse.click(x, y)
    wait_props('__wb.selectedId === "intro"')
    assert page.locator('#wb-panel-edit').is_visible()
    if mobile:
        close_mobile()
        tools = page.get_by_role('button', name='组件库', exact=True)
        click(tools)
        assert page.locator('#wb-library-search').is_visible() and not page.locator('#wb-library-search').evaluate('e=>e===document.activeElement')
        close_mobile()
        click(page.get_by_label('页面菜单'))
        click(page.locator('[data-wb-view=settings]'))
        page.locator('#wb-settings-content [data-wb-setting="settings.seo.title"]').wait_for()
        close_mobile()
        click(page.locator('#wb-device-tablet'))
        wrap = page.locator('.wb-canvas-wrap')
        assert wrap.evaluate('e=>e.scrollWidth>e.clientWidth') and page.evaluate('document.documentElement.scrollWidth===innerWidth')
        # 真实 Chromium 触屏滑动，只有内部画布会横向滚动。
        cdp = context.new_cdp_session(page)
        for phase, px in [('touchStart', width - 25), ('touchMove', width - 90), ('touchMove', 30), ('touchEnd', 0)]:
            cdp.send('Input.dispatchTouchEvent', {'type': phase, 'touchPoints': [] if phase == 'touchEnd' else [{'x': px, 'y': 500}]})
        page.wait_for_function('document.querySelector(".wb-canvas-wrap").scrollLeft > 0')
        assert page.evaluate('scrollX === 0')
        print("真实横划：内部 scrollLeft", wrap.evaluate("e=>e.scrollLeft"), "外层 scrollX", page.evaluate("scrollX"))
        click(page.locator('#wb-device-desktop'))

    select_node('jump')
    pick.wait_for()
    assert pick.locator('option:has-text("报名说明")').count() == 2
    assert pick.locator('option[value=bound]').inner_text() == '画布绑定课程说明'
    assert pick.locator('option[value=private], option[value=locked]').count() == 0
    first_label, second_label = pick.locator('option:has-text("报名说明")').all_inner_texts()
    assert first_label != second_label and 'first' not in first_label and 'second' not in second_label
    assert page.evaluate('__wb.findNode("second").props.anchorId || ""') == ''
    # 选已有作者 ID，不改写它；只撤销一次就回到原按钮动作。
    pick.select_option(label=first_label)
    wait_props('__wb.findNode("jump").props.value === "author-first"')
    click(page.locator('#wb-undo'))
    wait_props('__wb.findNode("jump").props.action === "internal"')
    assert page.evaluate('__wb.findNode("first").props.anchorId') == 'author-first'
    # 新目标的自然候选与现有节点 ID、作者 ID 均撞名；必须避开二者。
    pick.select_option(label=second_label)
    wait_props('__wb.findNode("second").props.anchorId === __wb.findNode("jump").props.value')
    anchor = page.evaluate('__wb.findNode("jump").props.value')
    assert anchor not in ('/', 'heading-second', 'heading-second-2', 'author-first')
    click(page.locator('#wb-undo'))
    wait_props('__wb.findNode("jump").props.value === "/" && !__wb.findNode("second").props.anchorId')
    click(page.locator('#wb-redo'))
    wait_props('__wb.findNode("jump").props.action === "anchor"')
    assert page.evaluate('__wb.findNode("second").props.anchorId') == anchor
    # 手输锚点保留为普通输入，改后下拉不得显示过期关联。
    raw = page.locator('#inspector-panel [data-wb-path=value]')
    raw.fill('author-first'); raw.press('Tab')
    wait_props('__wb.findNode("jump").props.value === "author-first"')
    page.wait_for_function('document.querySelector("[data-wb-heading-link]")?.value === "first"')
    raw.fill('custom-section'); raw.press('Tab')
    wait_props('__wb.findNode("jump").props.value === "custom-section"')
    page.wait_for_function('document.querySelector("[data-wb-heading-link]")?.value === ""')
    pick.select_option(label=second_label)
    select_node('second')
    title_text = page.locator('#inspector-panel [data-wb-path=text]')
    title_text.fill('更新后的课程说明'); title_text.press('Tab')
    wait_props('__wb.findNode("second").props.text === "更新后的课程说明"')
    assert page.evaluate('__wb.findNode("second").props.anchorId') == anchor
    click(page.locator('#wb-save-draft'))
    wait_props('__wb.saveState === "saved" && !__wb.busy')
    page.reload(); page.wait_for_function('window.__wb && __wb.findNode("second").props.text === "更新后的课程说明"')
    select_node('jump'); pick.wait_for()
    assert pick.input_value() == 'second' and pick.locator('option:checked').inner_text() == '更新后的课程说明'
    before = list(writes)
    with context.expect_page() as preview_event:
        click(page.locator('#wb-preview-link'))
    preview = preview_event.value; preview.wait_for_load_state()
    assert preview.locator('meta[name=site-preview-mode]').count() == 1
    assert preview.locator('.wb-bridge-insert').count() == 0
    preview.locator('.sky-c-jump').click()
    assert preview.locator(':target').inner_text() == '更新后的课程说明'
    preview.close(); assert writes == before
    click(page.locator('#wb-publish')); click(page.locator('.wb-confirm-ok'))
    page.wait_for_function('!__wb.busy && __wb.notice.includes("已发布")')
    assert writes[-3:] == ['/api/page/draft/save','/api/page/build','/api/page/publish'], writes
    visitor = browser.new_context(service_workers='block'); isolate(visitor)
    public = visitor.new_page(); public.goto(origin + '/course'); assert public.locator('meta[name=site-preview-mode]').count() == 0
    public.get_by_role('link', name='查看详情').click()
    assert urlsplit(public.url).fragment == anchor and public.locator(':target').inner_text() == '更新后的课程说明'
    assert public.locator('[id="author-first"]').count() == 1 and public.locator('[id="heading-second-2"]').count() == 1
    assert not errors, errors
    print(f'{width}px 首触({x:.0f},{y:.0f})={hit}；同名标题选择/撤销重做/手输/保存重开/只读预览/匿名发布落点 #{anchor} 通过')
    visitor.close(); context.close(); browser.close()
