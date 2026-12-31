import json,sys,os
from urllib.parse import urlsplit,parse_qs
from playwright.sync_api import sync_playwright,expect
base,project,first,second,attachment=sys.argv[1:]
with sync_playwright() as pw:
    browser=pw.chromium.launch()
    page=browser.new_page(viewport={'width':1440,'height':1000})
    page.set_default_timeout(8000)
    requests=[];errors=[]
    page.on('request',lambda r:requests.append(r))
    page.on('pageerror',lambda e:errors.append(str(e)))
    url=base+'/admin/orders?project='+project
    assert page.goto(url).ok
    expect(page.locator('.orders-page .empty-state')).to_contain_text('这个工程还没有订单')
    assert not [r for r in requests if urlsplit(r.url).path=='/static/js/ui/order_import.js']
    trigger=page.locator('[data-drawer-src*="/orders/import/new"]').first
    # 首次加载及关闭重开，不重复注册监听器。
    for n in range(2):
        trigger.click()
        form=page.locator('#order-import-upload-form')
        expect(form).to_be_visible()
        if n==0:
            form.locator('[data-drawer-close]').click()
            expect(form).not_to_be_visible()
    form.locator('[data-attach-add]').click()
    grid=page.locator('[data-pick-grid]')
    expect(grid).to_contain_text('order-browser-import.csv')
    grid.get_by_text('order-browser-import.csv',exact=True).click()
    page.locator('[data-pick-confirm]').click()
    expect(form.locator('input[name=attachmentId]')).to_have_value(attachment)
    with page.expect_response(lambda r:urlsplit(r.url).path=='/admin/orders/import/preview') as response:
        form.locator('button[type=submit]').click()
    assert response.value.status==200,response.value.text()
    assert response.value.request.method=='GET'
    assert parse_qs(urlsplit(response.value.url).query)['attachmentId']==[attachment]
    preview=page.locator('#order-import-preview-form')
    expect(preview).to_be_visible()
    select=preview.locator('[data-import-variant]')
    price=preview.locator('[data-import-price]')
    expect(select).to_have_value(first)
    expect(price).to_have_value('12.50')
    def choose(name):
        control=select.locator('xpath=..')
        control.locator('.wbs-trigger').click()
        control.locator('.wbs-option').filter(has_text=name).first.click()
    choose('IMPORT-SECOND')
    expect(price).to_have_value('19.00')
    price.fill('13.01')
    choose('IMPORT-FIRST')
    expect(price).to_have_value('13.01')
    choose('IMPORT-SECOND')
    expect(price).to_have_value('13.01')
    price.fill('-1')
    before=len([r for r in requests if urlsplit(r.url).path=='/admin/orders/import/commit'])
    with page.expect_response(lambda r:urlsplit(r.url).path=='/admin/orders/import/commit') as rejected:
        preview.locator('button[type=submit]').click()
    bad=rejected.value
    assert bad.status==422,(bad.status,bad.text())
    assert 'ErrOrdImpPrice' not in bad.text() and '单价' in bad.text(),bad.text()
    expect(preview).to_be_visible()
    expect(price).to_have_value('-1')
    expect(select).to_have_value(second)
    expect(preview.locator('[data-write-status]')).to_be_visible()
    assert not page.locator('#order-import-result').count()
    price.fill('13.01')
    with page.expect_response(lambda r:urlsplit(r.url).path=='/admin/orders/import/commit') as committed:
        preview.locator('button[type=submit]').click()
    good=committed.value
    assert good.status==200,(good.status,good.text())
    payload=good.request.post_data_json
    assert good.request.method=='POST' and good.request.headers['content-type'].startswith('application/json')
    assert payload['projectId']==project and payload['orderMode']=='self'
    assert payload['orders'][0]['items']==[{'variantId':second,'quantity':2,'unitPrice':'13.01'}],payload
    result=page.locator('#order-import-result')
    expect(result).to_be_visible()
    expect(result.locator('tbody tr')).to_have_count(1)
    if os.getenv('GOWP_COMMERCE_SCREENSHOTS'):
        os.makedirs(os.environ['GOWP_COMMERCE_SCREENSHOTS'],exist_ok=True)
        page.screenshot(path=os.path.join(os.environ['GOWP_COMMERCE_SCREENSHOTS'],'order-import-success.png'),full_page=True)
    detail=result.locator('a[href*="/admin/orders/detail"]').first.get_attribute('href')
    order_id=parse_qs(urlsplit(detail).query)['orderId'][0]
    for path,key in [('/api/order/get','head'),('/api/order/item/list',None),('/api/order/log/list',None)]:
        r=page.request.get(base+path+'?projectId='+project+'&orderId='+order_id)
        assert r.status==200,(path,r.status,r.text())
        data=r.json()['data']
        assert isinstance(data,dict) if key else isinstance(data,list),(path,data)
        r=page.request.get(base+path+'?projectId='+project+'&orderId=999999999999')
        assert r.status==404,(path,r.status,r.text())
        r=page.request.get(base+path+'?projectId='+project+'&orderId=invalid')
        assert r.status==400,(path,r.status,r.text())
        r=page.request.get(base+path+'?projectId='+project+'&orderId='+order_id,headers={'X-Fixture-Deny':'1'})
        assert r.status==403,(path,r.status,r.text())
    denied=page.request.post(base+'/admin/orders/import/commit',data=payload,headers={'X-Fixture-Deny':'1','X-CSRF-Token':'workbench-browser-csrf'})
    assert denied.status==403,denied.text()
    missing_csrf=page.request.post(base+'/admin/orders/import/commit',data=payload)
    assert missing_csrf.status==403,missing_csrf.text()
    posts=[r for r in requests if urlsplit(r.url).path=='/admin/orders/import/commit']
    assert len(posts)==before+2,len(posts)
    assert len([r for r in requests if urlsplit(r.url).path=='/admin/orders/import/preview'])==1
    assert len([r for r in requests if urlsplit(r.url).path=='/static/js/ui/order_import.js'])==1
    assert page.goto(base+detail).ok
    expect(page.locator('body')).to_contain_text('import-browser@example.invalid')
    page.reload()
    expect(page.locator('body')).to_contain_text('IMPORT-SECOND')
    if os.getenv('GOWP_COMMERCE_SCREENSHOTS'):
        page.screenshot(path=os.path.join(os.environ['GOWP_COMMERCE_SCREENSHOTS'],'order-import-detail.png'),full_page=True)
    assert not [r for r in requests if urlsplit(r.url).path in ('/api/order/get','/api/order/item/list','/api/order/log/list')]
    assert not errors,errors
    print(json.dumps({'preview':'GET 200','commit':['POST 422 retained','POST 200 persisted'],'payload':payload,'orderId':order_id,'reopen':2,'scriptLoads':1,'jsonReads':'object/items/logs; missing 404; invalid 400; denied 403; SSR made no JSON calls','csrfDenied':403,'errors':errors},ensure_ascii=False))
    browser.close()
