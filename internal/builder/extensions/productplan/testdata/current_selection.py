"""真实 Jet 选择器的原生控件，验证详情收藏只承接同商品、同区域的完整有效 SKU。"""
from pathlib import Path
import os
import sys
from playwright.sync_api import sync_playwright, expect

html = Path(sys.argv[1]).read_text()
with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.getenv('GOWP_CHROME', '/usr/bin/google-chrome'))
    for width in (375, 1440):
        for scenario, expected in [('selected', 'l'), ('nearest', 'm'), ('foreign', 'm'), ('repeated-card', 'm'), ('cross-project', 'm'), ('partial', 'm'), ('blocked', 'm'), ('conflicting', 'm'), ('incomplete-peer', 'm'), ('saved', 'l'), ('selected-beats-saved', 'm'), ('specified', 'm')]:
            page = browser.new_page(viewport={'width': width, 'height': 900})
            page.set_default_timeout(3500)
            errors = []
            page.on('pageerror', lambda e: errors.append(str(e)))
            if scenario in ('saved', 'selected-beats-saved'):
                page.add_init_script("sessionStorage.setItem('sky-productplan/project/',JSON.stringify([['atk','l']]))")
            page.route('http://shop.test/**', lambda route: route.fulfill(body=html, content_type='text/html'))
            page.goto('http://shop.test/products/atk')
            def choose(css, size='l', color='black'):
                for key, value in [('size', size), ('color', color)]:
                    page.locator(css+' input[name='+key+'][value='+value+']').check()
            if scenario in ('selected', 'specified'):
                choose('.current-selector')
            elif scenario in ('nearest', 'selected-beats-saved'):
                choose('.current-selector', 'm', 'white')
                choose('.remote-selector')
            elif scenario == 'repeated-card':
                choose('.current-selector')
                page.locator('.current-selector').evaluate("el=>{const card=document.createElement('div');card.className='sky-cardstack-card';el.before(card);card.append(el)}")
            elif scenario == 'foreign':
                choose('.foreign-selector')
            elif scenario == 'cross-project':
                page.locator('.current-selector').evaluate("el=>el.dataset.projectId='another-project'")
                choose('.current-selector')
            elif scenario == 'partial':
                page.locator('.current-selector input[name=size][value=l]').check()
            elif scenario == 'blocked':
                choose('.current-selector')
                page.locator('.current-selector [data-variant-row=l]').evaluate("el=>el.setAttribute('data-variant-blocked','')")
            elif scenario in ('conflicting', 'incomplete-peer'):
                choose('.current-selector')
                page.locator('.remote-selector').evaluate("el=>document.querySelector('.current-area').append(el)")
                if scenario == 'conflicting':
                    choose('.remote-selector', 'm', 'white')
            page.locator(('.specified' if scenario == 'specified' else '.dynamic')+' button').click()
            modal = page.locator('[data-plan-modal]:modal')
            expect(modal.locator('h2')).to_have_text('当前商品')
            actual = modal.locator('input[name=size]:checked').input_value()
            assert actual == expected, (width, scenario, expected, actual)
            assert modal.locator('input[name=color]:checked').input_value() == ('black' if expected == 'l' else 'white'), scenario
            expect(modal.locator('output')).to_have_text('¥ '+('109' if expected == 'l' else '99'))
            modal.locator('.sky-plan-action').click()
            expect(page.locator('[data-plan-count]')).to_have_text('1')
            stored = page.evaluate("sessionStorage.getItem('sky-productplan/project/')")
            assert '"'+expected+'"' in stored, (scenario, stored)
            assert not errors, errors
            page.close()
    browser.close()
