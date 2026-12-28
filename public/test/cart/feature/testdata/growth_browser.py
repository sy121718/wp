"""真实后台/访客登录与已激活账号页；所有操作只访问隔离本机Origin。"""
import json,os,sys
from urllib.parse import urlsplit
from playwright.sync_api import sync_playwright,expect
origin,project,site,cookie,main,bump,post=sys.argv[1:]
host=urlsplit(origin).hostname
with sync_playwright() as pw:
 browser=pw.chromium.launch(executable_path=os.environ.get('GOWP_CHROME','/usr/bin/google-chrome'),args=['--no-sandbox','--disable-background-networking','--no-proxy-server','--host-resolver-rules=MAP '+host+' 127.0.0.1'])
 admin=browser.new_context(viewport={'width':1366,'height':1000},locale='zh-CN',ignore_https_errors=True)
 name,value=cookie.split('=',1);admin.add_cookies([{'name':name,'value':value,'url':origin,'httpOnly':True,'sameSite':'Lax'}])
 def confine(context):context.route('**/*',lambda route:route.continue_() if urlsplit(route.request.url).netloc==urlsplit(origin).netloc else route.abort())
 confine(admin);page=admin.new_page();page.set_default_timeout(10000);errors=[];page.on('pageerror',lambda e:errors.append(str(e)))
 shots=os.environ.get('GOWP_GROWTH_SCREENSHOT_DIR')
 if shots:os.makedirs(shots,exist_ok=True)
 def submit(page,button,path):
  with page.expect_response(lambda r:urlsplit(r.url).path==path and r.request.method=='POST') as wait:button.click()
  r=wait.value
  assert r.status==200,(path,r.status,{'sentCSRF':bool(r.request.headers.get('x-csrf-token')),'sameCSRF':r.request.headers.get('x-csrf-token')==r.headers.get('x-csrf-token'),'cookies':[(c['name'],c['secure']) for c in page.context.cookies()]},r.text()[:500])
  assert r.request.headers.get('x-csrf-token'),path
  return r
 def choose(form,field,needle,variant):
  picker=form.locator('[data-variant-picker]').filter(has=form.locator('input[name='+field+']'))
  # 采用元素相对查询，确保多个角色的选品器不串输入。
  picker=form.locator('[data-variant-picker]:has(input[name='+field+'])')
  picker.locator('[data-vp-search]').fill(needle)
  hit=picker.locator('[data-vp-hit="'+variant+'"]')
  expect(hit).to_be_visible();hit.click();expect(picker.locator('input[name='+field+']')).to_have_value(variant)
 assert page.goto(origin+'/admin/subscriptions').ok
 assert page.locator('#sub-project').count()==1
 page.goto(origin+'/admin/subscriptions?projectId='+project+'&siteId='+site)
 form=page.locator('form[action="/admin/subscriptions/plans/save"]').first
 form.locator('[name=name]').fill('浏览器每月订阅')
 choose(form,'variantId','订阅主商品',main)
 form.locator('[name=intervalUnit]').select_option('month');form.locator('[name=intervalCount]').fill('1')
 submit(page,form.locator('button[type=submit]'),'/admin/subscriptions/plans/save')
 row=page.locator('.action-row').filter(has_text='浏览器每月订阅')
 expect(row).to_be_visible()
 expect(page.locator('#sub-edit-plan')).to_have_count(0)
 row.locator('[data-drawer-src^="/admin/subscriptions/plans/edit?"]').click()
 expect(page.locator('#sub-edit-plan [name=name]')).to_have_value('浏览器每月订阅')
 page.locator('#sub-edit-plan [data-drawer-close]').click()
 expect(page.locator('#sub-edit-plan')).not_to_be_visible()
 if shots:page.screenshot(path=os.path.join(shots,'subscriptions-admin.png'),full_page=True)
 assert page.goto(origin+'/admin/funnels').ok
 assert page.locator('#fun-project').count()==1
 page.goto(origin+'/admin/funnels?projectId='+project+'&siteId='+site)
 form=page.locator('form[action="/admin/funnels/save"]').first
 form.locator('[name=name]').fill('浏览器显式加购活动')
 choose(form,'mainVariantId','订阅主商品',main);choose(form,'bumpVariantId','活动搭配商品',bump);choose(form,'postVariantId','购后独立商品',post)
 submit(page,form.locator('button[type=submit]'),'/admin/funnels/save')
 row=page.locator('.action-row').filter(has_text='浏览器显式加购活动')
 expect(row).to_be_visible()
 expect(page.locator('#fun-edit')).to_have_count(0)
 row.locator('a[href*="edit="]').click()
 expect(page.locator('#fun-edit [name=name]')).to_have_value('浏览器显式加购活动')
 user=browser.new_context(viewport={'width':1366,'height':1000},locale='zh-CN',ignore_https_errors=True);confine(user)
 p=user.new_page();p.set_default_timeout(12000);p.on('pageerror',lambda e:errors.append(str(e)))
 assert p.goto(origin+'/growth-account').ok
 p.wait_for_load_state('networkidle')
 account=p.locator('[data-component-instance=account-growth]');peer=p.locator('[data-component-instance=account-peer]')
 login=account.locator('form[data-user-flow=login]');expect(login).to_be_visible()
 login.locator('[name=account]').fill('growthbuyer');login.locator('[name=password]').fill('IsolatedGrowth123!')
 submit(p,login.locator('button[type=submit]'),'/api/site/user/ui/login')
 expect(account.locator('[data-user-business-nav]')).to_be_visible()
 p.wait_for_load_state('networkidle')
 expect(peer.locator('[data-user-business-nav]')).to_be_visible()
 p.wait_for_load_state('networkidle')
 loader=account.locator('[data-read-src="/api/site/subscription/card"]').first
 assert loader.evaluate('(b)=>!!document.getElementById(b.dataset.readTarget.slice(1))'),loader.evaluate('(b)=>({target:b.dataset.readTarget,ids:Array.from(document.querySelectorAll("[data-user-business-result]"),e=>e.id)})')
 assert not errors,errors
 with p.expect_response(lambda r:urlsplit(r.url).path=='/api/site/subscription/card') as card_response:loader.click()
 assert card_response.value.status==200,(card_response.value.status,card_response.value.text()[:500])
 card=account.locator('[data-subscription-card]');expect(card).to_be_visible()
 source=card.locator('details').filter(has_text='订阅主商品').first;source.locator('summary').click()
 enroll=source.locator('form');enroll.locator('[name=maximumTotal]').fill('11.00');enroll.locator('[name=consent]').check()
 submit(p,enroll.locator('button[type=submit]'),'/api/site/subscription/enroll')
 contract=card.locator('[data-subscription-contract]');expect(contract).to_have_attribute('data-state','active');contract_id=contract.get_attribute('data-contract-id')
 peer.locator('[data-read-src="/api/site/subscription/card"]').first.click()
 peer_card=peer.locator('[data-subscription-card]');expect(peer_card.locator('[data-subscription-contract]')).to_have_attribute('data-state','active')
 assert card.get_attribute('id')!=peer_card.get_attribute('id')

 submit(p,contract.locator('button[value=pause]'),'/api/site/subscription/control');expect(card.locator('[data-subscription-contract]')).to_have_attribute('data-state','paused')
 expect(peer_card.locator('[data-subscription-contract]')).to_have_attribute('data-state','active')
 submit(p,card.locator('button[value=resume]'),'/api/site/subscription/control');expect(card.locator('[data-subscription-contract]')).to_have_attribute('data-state','active')
 renewed=p.evaluate('async (url)=>{const r=await fetch(url,{method:"POST"});return {status:r.status,text:await r.text()}}',origin+'/__test/growth/renew?id='+contract_id);assert renewed['status']==200,renewed
 card.locator('[data-read-src^="/api/site/subscription/card?"]').click();expect(card.locator('[data-subscription-period]')).to_have_count(1)
 expect(card.locator('[data-manual-payment]')).to_contain_text('TEST-ACCOUNT-NOT-PAYABLE')
 if shots:card.screenshot(path=os.path.join(shots,'subscription-period.png'))
 submit(p,card.locator('button[value=cancel]'),'/api/site/subscription/control');expect(card.locator('[data-subscription-contract]')).to_have_attribute('data-state','cancelled')
 expect(card.locator('[data-manual-payment]')).to_have_count(0)
 account.locator('[data-user-business-nav] [data-read-src="/api/site/funnel/card"]').click()
 activity=account.locator('[data-funnel-card]');expect(activity).to_be_visible()
 activity.get_by_role('button',name='浏览器显式加购活动',exact=True).click()
 quote=activity.locator('form[data-funnel-quote]');quote.locator('[name=bumpAccepted]').check()
 for key,value in {'email':'subscriber@example.invalid','name':'隔离测试收件人','phone':'13800000000','country':'CN','address':'隔离测试地址'}.items():quote.locator('[name='+key+']').fill(value)
 submit(p,quote.locator('button[type=submit]'),'/api/site/funnel/quote')
 expect(activity.locator('[data-funnel-quote-result]')).to_have_attribute('data-quote-total','1320')
 confirm=activity.locator('form[action="/api/site/funnel/confirm"]');confirm.locator('[name=consent]').check();submit(p,confirm.locator('button[type=submit]'),'/api/site/funnel/confirm')
 expect(activity.locator('[data-funnel-order]')).to_contain_text('13.20')
 expect(activity.locator('[data-manual-payment]')).to_contain_text('TEST-ACCOUNT-NOT-PAYABLE')
 run_id=activity.locator('[data-funnel-run]').get_attribute('data-run-id')
 assert activity.locator('form[action="/api/site/funnel/post-quote"]').count()==0
 settled=p.evaluate('async (url)=>{const r=await fetch(url,{method:"POST"});return {status:r.status,text:await r.text()}}',origin+'/__test/growth/settle?id='+run_id);assert settled['status']==200,settled
 activity.locator('[data-read-src="/api/site/funnel/card"]').click()
 activity.locator('[data-read-src*="runId='+run_id+'"]').click()
 offer=activity.locator('form[action="/api/site/funnel/post-quote"]');offer.locator('[name=consent]').check();submit(p,offer.locator('button[type=submit]'),'/api/site/funnel/post-quote')
 expect(activity.locator('[data-funnel-quote-result]')).to_have_attribute('data-quote-total','440')
 if shots:activity.screenshot(path=os.path.join(shots,'funnel-post-quote.png'))
 confirm=activity.locator('form[action="/api/site/funnel/post-confirm"]');confirm.locator('[name=consent]').check();submit(p,confirm.locator('button[type=submit]'),'/api/site/funnel/post-confirm')
 expect(activity.locator('[data-funnel-post-order]')).to_contain_text('4.40')
 expect(activity.locator('[data-funnel-order]')).to_contain_text('13.20')
 if shots:activity.screenshot(path=os.path.join(shots,'funnel-orders.png'))
 page.goto(origin+'/admin/funnels?projectId='+project+'&siteId='+site)
 if shots:page.screenshot(path=os.path.join(shots,'funnel-conversions.png'),full_page=True)
 assert not errors,errors
 print(json.dumps({'subscription':'cancelled','mainTotal':1320,'postTotal':440,'bankInstructions':True}))
 browser.close()
