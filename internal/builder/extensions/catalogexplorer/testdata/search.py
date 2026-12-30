"""搜索、筛选、排序、重置和输入法在同一份原生目录上组合验收。"""
from pathlib import Path
from playwright.sync_api import sync_playwright
import sys
html=Path(sys.argv[1]).read_text()
with sync_playwright() as pw:
    browser=pw.chromium.launch(executable_path='/usr/bin/google-chrome')
    for width in [375,1440]:
        page=browser.new_page(viewport={'width':width,'height':900})
        errors=[]
        page.set_default_timeout(2500)
        page.on('pageerror',lambda err:errors.append(str(err)))
        page.set_content(html)
        search=page.locator('[data-ce-search]')
        search.wait_for()
        def visible():return page.locator('[data-ce-item]:not([hidden])')
        def count(n):assert page.locator('[data-ce-count]').inner_text()==str(n)
        count(6)
        search.fill('sonic');search.press('Enter');count(3)
        assert visible().count()==3
        page.locator('[data-ce-sort]').select_option('price-asc')
        assert visible().first.get_attribute('data-price')=='459'
        search.fill('SONIC 桌面音箱');search.press('Enter');count(1)
        assert 'Reference' in visible().inner_text()
        search.fill('zz-no-product');search.press('Enter');count(0)
        assert page.locator('[data-ce-empty]').is_visible()
        page.locator('[data-ce-active-bar] button').last.click();count(6)
        assert search.input_value()==''
        search.focus()
        search.evaluate("e=>{e.dispatchEvent(new CompositionEvent('compositionstart',{bubbles:true}));e.value='无线耳机';e.dispatchEvent(new InputEvent('input',{bubbles:true,isComposing:true}))}")
        page.wait_for_timeout(220);count(6)
        search.evaluate("e=>e.dispatchEvent(new CompositionEvent('compositionend',{bubbles:true}))")
        count(2)
        search.press('Escape');count(6)
        if width<400:page.locator('[data-ce-drawer-open]').click()
        page.locator('[data-ce-filter=brand][value=SONIC]').check()
        if width<400:page.locator('[data-ce-apply]').click()
        count(3)
        search.fill('耳机');search.press('Enter');count(1)
        if width<400:page.locator('[data-ce-drawer-open]').click()
        if width<400:page.locator('[data-ce-reset]').click()
        else:page.locator('[data-ce-active-bar] button').last.click()
        if width<400:page.locator('[data-ce-apply]').click()
        count(6)
        assert search.input_value()==''
        page.emulate_media(reduced_motion='reduce')
        search.fill('SONIC');search.press('Enter');count(3)
        page.wait_for_timeout(220)
        assert page.locator('[data-ce-grid]').evaluate('e=>e.getAnimations().length')==0
        search.press('Escape')
        if width<400:page.locator('[data-ce-drawer-open]').click()
        page.locator('[data-ce-view=list]').click()
        if width<400:page.locator('[data-ce-apply]').click()
        assert page.locator('[data-catalog-explorer]').evaluate("e=>e.classList.contains('cols-list')")
        assert page.evaluate('document.documentElement.scrollWidth')==width
        assert not errors,errors
        page.close()
    browser.close()
