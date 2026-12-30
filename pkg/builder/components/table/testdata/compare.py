"""同一原生表格在发布页、内嵌预览和禁用脚本下的数据与键盘行为。"""
from pathlib import Path
from playwright.sync_api import sync_playwright
import sys
html=Path(sys.argv[1]).read_text()
with sync_playwright() as pw:
    browser=pw.chromium.launch(executable_path='/usr/bin/google-chrome')
    for width in [375,1440]:
        page=browser.new_page(viewport={'width':width,'height':900})
        errors=[]
        page.on('pageerror',lambda err:errors.append(str(err)))
        page.route('http://table.test/**',lambda route:route.fulfill(body=html,content_type='text/html'))
        page.goto('http://table.test/')
        def check(scope):
            roots=scope.locator('[data-table-compare]')
            for index,count in enumerate([2,4]):
                root=roots.nth(index)
                root.locator('[data-compare-controls]').wait_for()
                options=root.locator('select')
                assert options.count()==count
                def names():return root.locator('thead th:not([hidden])').all_text_contents()
                assert names()==['参数','ATK A','ATK B'] if count==2 else names()==['参数','ATK A','ATK B','ATK C','ATK D']
                options.first.select_option('5')
                assert names()[1]=='ATK E'
                assert root.locator('tbody tr').first.locator(':scope > :not([hidden])').all_text_contents()[1]=='55g'
                assert options.nth(1).locator('option[value="5"]').evaluate('el=>el.disabled')
                options.first.focus()
                scope.locator('body').evaluate("el=>el.ownerDocument.activeElement.dispatchEvent(new KeyboardEvent('keydown',{key:'ArrowUp',bubbles:true}))")
                options.first.press('ArrowUp')
                assert options.first.input_value()!='5'
                assert options.first.evaluate('e=>e===document.activeElement')
                options.first.evaluate("el=>{el.value='2';el.dispatchEvent(new Event('change',{bubbles:true}))}")
                assert options.first.input_value()!='2'
                assert root.evaluate('el=>el.scrollWidth <= el.clientWidth+1'),root.evaluate('el=>[el.scrollWidth,el.clientWidth]')
            assert scope.locator('html').evaluate('el=>el.scrollWidth')<=width
        check(page)
        page.set_content('<iframe title="内嵌预览" src="http://table.test/frame" style="border:0;width:100%;height:850px"></iframe>')
        frame=page.frame_locator('iframe')
        check(frame)
        assert not errors,errors
        page.close()
        static=browser.new_page(viewport={'width':width,'height':900},java_script_enabled=False)
        static.set_content(html)
        assert static.locator('[data-compare-controls]:visible').count()==0
        assert static.locator('thead').first.locator('th').count()==6
        assert static.locator('tbody').first.locator('tr').first.locator('[hidden]').count()==0
        assert static.evaluate('document.documentElement.scrollWidth')<=width
        static.close()
    browser.close()
