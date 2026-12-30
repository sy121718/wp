"""用真实 Jet/CSS/JS 验收隐藏边界、规格、焦点、主题与 iframe 所属文档。"""
import json
import os
from pathlib import Path
import sys

from playwright.sync_api import expect, sync_playwright

html = Path(sys.argv[1]).read_text()
proof = os.environ.get('GOWP_PLAN_PROOF')
if proof:
    Path(proof).mkdir(parents=True, exist_ok=True)
    Path(proof, 'fixture.html').write_text(html)
results = []
with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.getenv('GOWP_CHROME', '/usr/bin/google-chrome'))
    for width in (375, 1440):
        for hidden in ('ancestor', 'self'):
            for framed in (False, True):
                page = browser.new_page(viewport={'width': width, 'height': 900})
                page.set_default_timeout(4000)
                errors = []
                page.on('pageerror', lambda error: errors.append(str(error)))
                page.route('http://shop.test/**', lambda route: route.fulfill(body=html, content_type='text/html'))
                page.goto('http://shop.test/products/mount')
                surface = page
                if framed:
                    page.evaluate("()=>{document.body.replaceChildren();const f=document.createElement('iframe');f.style='width:100%;height:850px;border:0';f.src='http://shop.test/products/mount?frame=1';document.body.append(f)}")
                    surface = page.frame_locator('iframe')
                hub = surface.locator('[data-plan-hub]')
                if hidden == 'ancestor':
                    hub.evaluate("el=>el.style.display='block'")
                else:
                    hub.evaluate("el=>el.parentElement.style.display='block'")
                if width == 375:
                    expect(hub).to_be_hidden()
                for repeat, trigger in enumerate(('[data-productplan=detail] button', '#preview', '[data-productplan=detail] button')):
                    button = surface.locator(trigger)
                    button.click()
                    modal = surface.locator('[data-plan-modal]:modal')
                    expect(modal).to_be_visible()
                    geometry = modal.evaluate("el=>{const s=getComputedStyle(el),r=el.getBoundingClientRect();return {width:r.width,height:r.height,bg:s.backgroundColor,radius:s.borderRadius,display:s.display,host:el.parentElement.parentElement===el.ownerDocument.body}}")
                    assert geometry['width'] > 300 and geometry['height'] > 200, geometry
                    assert geometry['bg'] == 'rgb(252, 250, 244)' and geometry['radius'] == '19px', geometry
                    assert geometry['host'], geometry
                    expected_brand = 'rgb(40, 98, 63)' if width == 375 else 'rgb(89, 65, 141)'
                    expect(modal.locator('output')).to_have_css('color', expected_brand)
                    expect(modal.locator('h2')).to_have_text('挂载测试商品')
                    modal.locator('input[name=size][value=l]').check()
                    expect(modal.locator('output')).to_have_text('¥ 109')
                    if repeat == 0:
                        if proof:
                            page.screenshot(path=str(Path(proof, f'mount-{width}-{hidden}-{framed}.jpg')))
                        modal.locator('.sky-plan-action').click()
                        expect(modal.locator('.sky-plan-row')).to_have_count(1)
                        expect(surface.locator('[data-plan-count]')).to_have_text('1')
                        page.keyboard.press('Escape')
                    elif repeat == 1:
                        modal.locator('[data-plan-close]').click()
                    else:
                        page.set_viewport_size({'width': 1024, 'height': 800})
                        expect(modal).to_be_visible()
                        expect(modal.locator('output')).to_have_css('color', 'rgb(89, 65, 141)')
                        modal.locator('[data-plan-close]').click()
                    expect(surface.locator('[data-plan-modal]:modal')).to_have_count(0)
                    expect(button).to_be_focused()
                    surface.locator('body').evaluate('()=>initProductplan()')
                    expect(surface.locator('[data-plan-surface]')).to_have_count(1)
                    expect(surface.locator('[data-plan-modal]')).to_have_count(1)
                assert not errors, errors
                results.append({'width':width,'hidden':hidden,'iframe':framed,'passed':True})
                page.close()
    browser.close()
if proof:
    Path(proof, 'result.json').write_text(json.dumps(results, ensure_ascii=False, indent=2))
print(json.dumps(results))
