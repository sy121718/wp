"""在隔离应用真实保存规则并重开，验证表单权限与空态，保存桌面和窄屏证据。"""
import json,os,sys
from pathlib import Path
from urllib.parse import urlsplit
from playwright.sync_api import sync_playwright,expect
f=json.load(sys.stdin)
with sync_playwright() as p:
 b=p.chromium.launch(executable_path=os.environ.get('GOWP_CHROME','/usr/bin/google-chrome'),args=['--no-sandbox'])
 context=b.new_context(viewport={'width':1366,'height':900},locale='zh-CN')
 name,value=f['cookie'].split('=',1)
 context.add_cookies([{'name':name,'value':value,'url':f['origin']}])
 page=context.new_page()
 for domain,values in [('loyalty',{'currency':'CNY','earnPer100':'7','maxOrderPoints':'1000','maxBalance':'2000','expiryDays':'45','redeemMin':'100','redeemMax':'500','centsPerPoint':'1','couponDays':'30'}),('affiliate',{'rateBP':'750','holdDays':'14','windowDays':'30'})]:
  page.goto(f['origin']+'/admin/'+domain+'?projectId='+f['project']+'&siteId='+f['site'])
  form=page.locator('form[action="/admin/'+domain+'/settings"]')
  expect(form).to_be_visible()
  expect(form.locator('[name="projectId"]')).to_have_value(f['project'])
  expect(form.locator('[name="siteId"]')).to_have_value(f['site'])
  form.locator('[name="enabled"]').check()
  for key,value in values.items():form.locator('[name="'+key+'"]').fill(value)
  with page.expect_navigation(wait_until='domcontentloaded'):
   with page.expect_response(lambda r:urlsplit(r.url).path=='/admin/'+domain+'/settings' and r.request.method=='POST') as response:
    form.get_by_role('button',name='保存规则',exact=True).click()
  assert response.value.status==200,(domain,response.value.status,response.value.text())
  assert response.value.headers.get('x-ui-action')=='1'
  for key,value in values.items():expect(page.locator('form[action="/admin/'+domain+'/settings"] [name="'+key+'"]').first).to_have_value(value)
  expect(page.get_by_text('暂无记录。',exact=True).first).to_be_visible()
  target=Path(f['screenshots']);target.mkdir(parents=True,exist_ok=True)
  for width in [1366,390]:
   page.set_viewport_size({'width':width,'height':900})
   page.screenshot(path=str(target/(domain+'-admin-'+str(width)+'.png')),full_page=True)
 print(json.dumps({'saved':['loyalty','affiliate'],'project':f['project'],'site':f['site']}))
 b.close()
