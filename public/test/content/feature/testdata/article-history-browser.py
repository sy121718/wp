"""真实文章编辑与变更记录：首次加载、分页、失败留值、修正、重挂及授权。"""
import json
import os
import re
import sys
from collections import Counter
from pathlib import Path
from urllib.parse import urlencode, urlsplit

from playwright.sync_api import expect, sync_playwright

fixture = json.load(sys.stdin)
origin = fixture['origin']
out = Path(fixture['evidenceDir']) if fixture.get('evidenceDir') else None
if out:
    out.mkdir(parents=True, exist_ok=True)
network, completed = [], []
query = urlencode({'projectId': fixture['projectId'], 'id': fixture['articleId']})
edit_url = origin + '/admin/articles/edit?' + query

with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.environ.get('GOWP_CHROME', '/usr/bin/google-chrome'), args=['--no-sandbox', '--disable-background-networking'])

    def context(cookie):
        ctx = browser.new_context(viewport={'width': 1440, 'height': 1000}, locale='zh-CN')
        key, value = cookie.split('=', 1)
        ctx.add_cookies([{'name': key, 'value': value, 'url': origin, 'httpOnly': True}])
        ctx.route('**/*', lambda route: route.continue_() if urlsplit(route.request.url).netloc == urlsplit(origin).netloc else route.abort())
        return ctx

    def record(response):
        path = urlsplit(response.url).path
        if path.startswith(('/admin/', '/api/')):
            payload = re.sub(r'(^|&)csrf_token=[^&]*', r'\1csrf_token=REDACTED', response.request.post_data or '')
            network.append({'method': response.request.method, 'url': response.url.replace(origin, ''), 'status': response.status,
                            'contentType': response.headers.get('content-type', ''), 'action': response.headers.get('x-ui-action', ''), 'payload': payload})

    ctx = context(fixture['cookie'])
    page = ctx.new_page()
    page.set_default_timeout(10000)
    page.on('response', record)

    def history_widget(rows):
        page.locator('#article-changes').scroll_into_view_if_needed()
        widget = page.locator('#article-changes-widget')
        expect(widget.locator('ol.work-history > li')).to_have_count(rows)
        return widget

    try:
        res = page.goto(edit_url)
        assert res and res.status == 200, (res.status if res else None)
        expect(page.locator('#article-title')).to_have_value('文章版本6')
        widget = history_widget(5)
        expect(widget).to_contain_text('v7')
        with page.expect_response(lambda r: urlsplit(r.url).path == '/admin/articles/changes') as next_page:
            widget.get_by_role('button', name='下一页', exact=True).click()
        assert next_page.value.status == 200 and 'page=2' in next_page.value.url
        expect(widget.locator('ol.work-history > li')).to_have_count(2)
        expect(widget).to_contain_text('创建文章')
        with page.expect_response(lambda r: urlsplit(r.url).path == '/admin/articles/changes') as prev_page:
            widget.get_by_role('button', name='上一页', exact=True).click()
        assert prev_page.value.status == 200 and 'page=1' in prev_page.value.url
        expect(widget.locator('ol.work-history > li')).to_have_count(5)
        completed.append('history-first-load-next-previous')

        # 真实业务拒绝：路径已被同工程另一文章占用。失败不得刷新或丢失编辑值。
        page.locator('#article-title').fill('浏览器保存文章')
        page.locator('#article-slug').fill('taken')
        before_posts = len([n for n in network if n['method'] == 'POST' and n['url'] == '/admin/articles/update'])
        with page.expect_response(lambda r: urlsplit(r.url).path == '/admin/articles/update' and r.request.method == 'POST') as rejected:
            page.locator('button[type="submit"][form="article-form"]').click()
        assert rejected.value.status == 400, (rejected.value.status, rejected.value.text()[:500])
        expect(page.locator('#article-title')).to_have_value('浏览器保存文章')
        expect(page.locator('#article-slug')).to_have_value('taken')
        expect(page.locator('#article-form [data-write-status]')).to_be_visible()
        page.locator('#article-slug').fill('history-demo')
        with page.expect_response(lambda r: urlsplit(r.url).path == '/admin/articles/update' and r.request.method == 'POST') as saved:
            page.locator('button[type="submit"][form="article-form"]').click()
        assert saved.value.status == 200, (saved.value.status, saved.value.text()[:500])
        page.wait_for_load_state('networkidle')
        assert len([n for n in network if n['method'] == 'POST' and n['url'] == '/admin/articles/update']) - before_posts == 2
        completed.append('edit-slug-conflict-retained-corrected-single-save')

        page.goto(edit_url)
        expect(page.locator('#article-title')).to_have_value('浏览器保存文章')
        widget = history_widget(5)
        expect(widget).to_contain_text('v8')
        expect(widget).to_contain_text('共修改 7 次')
        completed.append('history-remount-updated-count-and-refresh-readback')

        foreign = page.evaluate('''async f => {
          const q = new URLSearchParams({projectId:f.foreignProjectId,id:f.articleId,page:'1'});
          const r=await fetch('/admin/articles/changes?'+q,{credentials:'same-origin'});
          return {status:r.status,body:await r.text()};
        }''', fixture)
        assert foreign['status'] == 404 and 'SQLSTATE' not in foreign['body'], foreign
        invalid = page.evaluate('''async f => {
          const q=new URLSearchParams({projectId:f.projectId,id:'bad-id',page:'1'});
          const r=await fetch('/admin/articles/changes?'+q,{credentials:'same-origin'});
          return {status:r.status,body:await r.text()};
        }''', fixture)
        assert invalid['status'] == 400 and 'SQLSTATE' not in invalid['body'], invalid
        limited_ctx = context(fixture['limitedCookie'])
        denied = limited_ctx.new_page()
        denied.on('response', record)
        response = denied.goto(origin + '/admin/articles/changes?' + query)
        assert response and response.status == 403
        response = denied.evaluate('''async f => {
          const r=await fetch('/admin/articles/update',{method:'POST',credentials:'same-origin',headers:{'Content-Type':'application/x-www-form-urlencoded','X-CSRF-Token':f.limitedCSRF},body:new URLSearchParams({projectId:f.projectId,id:f.articleId,title:'无权写入',slug:'history-demo'})});
          return {status:r.status,body:await r.text()};
        }''', fixture)
        assert response['status'] == 403, response
        completed.append('history-foreign-project-invalid-id-and-real-limited-admin')
        if out:
            page.screenshot(path=str(out / 'article-history-final.png'), full_page=True)
    except Exception:
        if out:
            page.screenshot(path=str(out / 'article-history-failure.png'), full_page=True)
            (out / 'failure-page.html').write_text(page.content())
        raise
    finally:
        if out:
            (out / 'network.json').write_text(json.dumps(network, ensure_ascii=False, indent=2))
            (out / 'scenarios.json').write_text(json.dumps(completed, ensure_ascii=False, indent=2))
    print(json.dumps({'scenarios': completed, 'counts': dict(Counter(n['method'] + ' ' + n['url'].split('?')[0] for n in network))}, ensure_ascii=False))
    browser.close()
