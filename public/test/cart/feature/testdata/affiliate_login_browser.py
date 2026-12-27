"""真实访客先跟随推荐链接，再由已发布账号表单登录、调用正式购物车下单。"""
import json,os,sys,uuid
from urllib.parse import urlsplit
from playwright.sync_api import sync_playwright,expect
f=json.load(sys.stdin)
def data(response):
 assert response.status==200,(response.url,response.status,response.text())
 result=response.json();assert result['code']==200
 return result['data']
with sync_playwright() as p:
 browser=p.chromium.launch(executable_path=os.environ.get('GOWP_CHROME','/usr/bin/google-chrome'),args=['--no-sandbox'])
 def login(context,username):
  page=context.new_page();page.goto(f['origin']+'/affiliate-login')
  form=page.locator('form[data-user-flow="login"]')
  expect(form.get_by_role('button',name='登录',exact=True)).to_be_enabled()
  form.locator('[name="account"]').fill(username);form.locator('[name="password"]').fill(f['password'])
  with page.expect_response(lambda r:urlsplit(r.url).path=='/api/site/user/ui/login' and r.request.method=='POST') as logged:
   form.get_by_role('button',name='登录',exact=True).click()
  assert logged.value.status==200,(logged.value.status,logged.value.text())
  expect(page.locator('[data-user-section="account"]')).to_be_visible()
  return page
 def checkout(context):
  session=context.request.get(f['origin']+'/api/site/user/session');assert data(session)['authenticated']
  token=session.headers['x-csrf-token'];headers={'X-CSRF-Token':token}
  data(context.request.post(f['origin']+'/api/site/cart/add',form={'projectId':f['project'],'variantId':f['variant'],'quantity':'1'},headers=headers))
  req={'projectId':f['project'],'requestId':str(uuid.uuid4()),'paymentMethod':'bacs','email':f['email'],'name':'真实测试买家','phone':'123','shipName':'真实测试买家','shipPhone':'123','address':'隔离测试地址','country':'CN'}
  order=data(context.request.post(f['origin']+'/api/site/cart/checkout',form=req,headers=headers))
  return int(order['orderId'])
 context=browser.new_context(ignore_https_errors=True)
 guest=context.request.get(f['origin']+'/api/site/user/session');assert not data(guest)['authenticated'];before=guest.headers['x-csrf-token']
 referral=context.new_page();response=referral.goto(f['origin']+'/api/site/affiliate/invite?code='+f['code']);assert response.status==200
 expect(referral.locator('[data-affiliate-invite]')).to_be_visible()
 cookie=next(c for c in context.cookies() if c['name']=='gw_aff')
 login(context,f['buyer']);after=context.request.get(f['origin']+'/api/site/user/session');assert data(after)['authenticated'];assert before!=after.headers['x-csrf-token'],'必须保留登录CSRF真实轮换'
 first=checkout(context)
 other=browser.new_context(ignore_https_errors=True);other.add_cookies([cookie]);login(other,f['buyer']);copied=checkout(other)
 self_context=browser.new_context(ignore_https_errors=True);page=self_context.new_page();assert page.goto(f['origin']+'/api/site/affiliate/invite?code='+f['code']).status==200;login(self_context,f['seller']);self_order=checkout(self_context)
 print(json.dumps({'First':first,'Copied':copied,'Self':self_order}))
 browser.close()
