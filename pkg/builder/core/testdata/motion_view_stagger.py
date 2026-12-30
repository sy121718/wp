from pathlib import Path
from playwright.sync_api import sync_playwright
import sys
with sync_playwright() as pw:
    browser=pw.chromium.launch(executable_path='/usr/bin/google-chrome')
    page=browser.new_page(viewport={'width':1000,'height':700})
    page.set_content(Path(sys.argv[1]).read_text())
    failures=[]
    for cols in [1,2,4]:
        grid=page.locator('[data-columns="'+str(cols)+'"]')
        sample=[]
        for row in [0,1]:
            top=grid.evaluate('e=>e.getBoundingClientRect().top+scrollY')+row*240
            page.evaluate('top=>scrollTo(0,top-700+80)',top)
            page.wait_for_timeout(150)
            values=grid.locator('.card').evaluate_all('els=>els.map(e=>Number(getComputedStyle(e).opacity))')[row*cols:(row+1)*cols]
            print(cols,row,values,flush=True)
            if cols>1 and not values[0]>values[1]+.03:failures.append('第二列应晚于第一列 '+str(cols))
            sample.append(values[0])
        if abs(sample[0]-sample[1])>=.02:failures.append('每行第一列应重置 '+str(cols))
    page.emulate_media(reduced_motion='reduce')
    assert page.locator('.card').first.evaluate('e=>getComputedStyle(e).animationName')=='none'
    assert not failures,failures
    browser.close()
