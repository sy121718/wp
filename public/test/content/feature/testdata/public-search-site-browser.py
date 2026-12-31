"""真实搜索Jet/JS、隔离PG和Host中间件；不替换请求或响应。"""
import json, os, sys
from pathlib import Path
from urllib.parse import urlsplit
from playwright.sync_api import sync_playwright, expect, Error
f=json.load(sys.stdin)
out=Path(f['evidenceDir']) if f.get('evidenceDir') else None
if out: out.mkdir(parents=True,exist_ok=True)
network=[]
with sync_playwright() as pw:
 b=pw.chromium.launch(executable_path=os.environ.get('GOWP_CHROME','/usr/bin/google-chrome'),args=['--no-sandbox','--no-proxy-server','--host-resolver-rules=MAP *.search.test 127.0.0.1'])
 ctx=b.new_context()
 p=ctx.new_page();p.set_default_timeout(10000)
 errors=[];p.on('pageerror',lambda e:errors.append(str(e)))
 def record(res):
  if urlsplit(res.url).path=='/api/site/search':
   network.append({'url':res.url,'method':res.request.method,'status':res.status,'body':res.json()})
 p.on('response',record)
 try:
  for tag in ['a','b']:
   origin=f'http://{tag}.search.test:{f["port"]}'
   res=p.goto(origin+'/');assert res.status==200
   expect(p.locator('[data-site-status]')).to_contain_text('请输入')
   expect(p.locator('[data-site-search]')).not_to_have_attribute('aria-busy','true')
   before=len(network)
   p.locator('input[name=q]').fill('同词')
   with p.expect_response(lambda r:urlsplit(r.url).path=='/api/site/search') as response:
    p.get_by_role('button',name='搜索',exact=True).click()
   assert response.value.status==200
   expect(p.locator('.sky-search-title')).to_have_count(2)
   expect(p.locator('.sky-search-title').first).to_have_text('同词文章'+tag)
   expect(p.locator('.sky-search-title').last).to_have_text('同词商品'+tag)
   assert len(network)==before+1,network
   assert all(urlsplit(u).path.startswith('/'+tag+'/') for u in p.locator('.sky-search-title').evaluate_all('(xs)=>xs.map(x=>x.href)'))
   p.reload();expect(p.locator('.sky-search-title')).to_have_count(2)
   assert '同词文章'+tag in p.locator('[data-search-results]').inner_text()
   # 在同一真实控件销毁再挂载，MutationObserver使用现行公共JS。
   p.evaluate("""()=>{const old=document.querySelector('[data-site-search]');old.replaceWith(old.cloneNode(true));}""")
   expect(p.locator('[data-site-search]')).not_to_have_attribute('aria-busy','true')
   expect(p.locator('.sky-search-title')).to_have_count(2)
   p.locator('input[name=q]').fill('完全不存在')
   p.get_by_role('button',name='搜索',exact=True).click()
   expect(p.locator('.sky-search-title')).to_have_count(0)
   expect(p.locator('[data-site-status]')).to_contain_text('没有找到')
   p.locator('input[name=q]').fill('同词')
   p.get_by_role('button',name='搜索',exact=True).click()
   expect(p.locator('.sky-search-title')).to_have_count(2)
   # 真实浏览器直接请求恶意参数，不能覆盖Host可信site，跨工程明确拒绝。
   result=p.evaluate('''async x=>{let r=await fetch('/api/site/search?q=同词&lang=zh-CN&siteId='+x);return {status:r.status,body:await r.json()}}''',f['siteB'])
   assert result['status']==200 and len(result['body']['data']['articles'])==1
   assert result['body']['data']['articles'][0]['url'].startswith('/'+tag+'/')
   result=p.evaluate('''async()=>{let r=await fetch('/api/site/search?q=同词&projectId=00000000-0000-4000-8000-000000000001');return {status:r.status,body:await r.json()}}''')
   assert result['status']==403 and result['body']['code']==403
   if out:p.screenshot(path=str(out/f'{tag}-search.png'),full_page=True)
  with p.expect_response(lambda r:urlsplit(r.url).hostname=='unknown.search.test') as unknown:
   try:p.goto(f'http://unknown.search.test:{f["port"]}/')
   except Error as err:
    assert 'ERR_HTTP_RESPONSE_CODE_FAILURE' in str(err),str(err)
  assert unknown.value.status==404
  assert not errors,errors
  if out:(out/'network.json').write_text(json.dumps(network,ensure_ascii=False,indent=2))
  print('PASS A/B首次加载、单次提交、本站文章商品DOM/URL、刷新、销毁重挂、空结果再搜索、site参数忽略、跨工程403、未知Host404；真实请求数',len(network))
 finally:b.close()
