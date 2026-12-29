"""用本机浏览器操作真实业务服务。阻断外站，仅模拟挑战脚本，不替换本机请求和响应。"""
import json
import os
import sys
from urllib.parse import parse_qs, urlsplit

from playwright.sync_api import expect, sync_playwright

fixture = json.load(sys.stdin)
origin = fixture['origin']
user_api = '/api/site/user/'
receipt = '[role="status"][data-user-receipt]'


def section(root, mode):
    return root.locator(f'[data-user-section="{mode}"]')


def roots(page):
    return (page.locator(f'[data-user-form][data-component-instance="{name}"]') for name in ('entry', 'neighbor'))


def facts(response, status=200):
    path = urlsplit(response.url).path
    assert response.status == status, f'{path} 应返回 {status}，实际 {response.status}'
    assert response.headers.get('content-type', '').split(';')[0] == 'application/json', f'{path} 未返回 JSON'
    envelope = response.json()
    assert envelope['code'] == status, f'{path} 信封状态与 HTTP 不一致'
    return envelope.get('data')


def submit(page, form, operation, status=200):
    endpoint = origin + user_api + 'ui/' + operation
    accepted = form.evaluate('f => f._testAccepted || 0')
    with page.expect_response(lambda r: r.request.method == 'POST' and r.url == endpoint) as pending:
        form.locator('button[type=submit]').click()
    r = pending.value
    assert r.status == status, f'{operation} 应返回 {status}，实际 {r.status}'
    assert page.evaluate("typeof window.htmx === 'undefined'")
    assert 'hx-request' not in r.request.headers, f'{operation} 不应带旧请求头'
    assert r.request.headers.get('content-type', '').startswith('application/x-www-form-urlencoded'), f'{operation} 不是普通表单编码'
    assert r.headers.get('content-type', '').split(';')[0] == 'text/html', f'{operation} 未返回 HTML'
    if status == 200:
        # 同时核验真实片段的根、实际交换位置，以及错误区并没有被当作成功目标。
        root_receipt = page.evaluate('''html => {
            const t = document.createElement('template'); t.innerHTML = html.trim();
            return t.content.children.length === 1 && t.content.firstElementChild.matches('[role="status"][data-user-receipt]');
        }''', r.text())
        assert root_receipt, f'{operation} 成功响应不是唯一的账号回执根'
        expect(form.locator(receipt)).to_have_count(1)
        expect(form.locator('[data-write-status] ' + receipt)).to_have_count(0)
        expect(form.locator('[data-write-status]')).to_have_text('')
        expect(form).to_have_js_property('_testAccepted', accepted + 1)
        if operation != 'register':
            assert form.locator(receipt).get_attribute('data-user-mail-queued') is None, '非注册回执不应含邮件状态'
    else:
        expect(form.locator('[data-write-status] [role=alert]')).to_be_visible()
        assert form.evaluate('f => f._testAccepted || 0') == accepted, '失败响应触发了成功事件'
    return r


def plain(page, requests):
    r = page.goto(origin + fixture['plain'], wait_until='networkidle')
    assert r.status == 200, f'普通发布页 HTTP {r.status}'
    expect(page.get_by_text('普通页面正文', exact=True)).to_be_visible()
    assert not page.evaluate('''() => window.__wpSiteUserReady === true || Array.from(document.scripts).some(
        s => s.src.includes('/site-user.js') || s.textContent.includes('__wpSiteUserReady'))'''), '普通页面加载了账号脚本'
    assert not any(path.startswith(user_api) for _, path in requests), '普通页面发出了账号请求'
    print('普通发布页：无账号脚本，账号请求 0', flush=True)


def preview(page, requests):
    # 只有这个独立浏览器上下文持有临时管理会话，用真实预览入口，不把后台身份交给访客用例。
    name, value = fixture['adminCookie'].split('=', 1)
    page.context.add_cookies([{'name': name, 'value': value, 'url': origin, 'httpOnly': True}])
    r = page.goto(origin + fixture['preview'])
    assert r.status == 200, f'独立预览入口 HTTP {r.status}'
    entry, neighbor = roots(page)
    login = section(entry, 'login').locator('form')
    login.locator('[name=account]').fill('previewmember')
    login.locator('[name=password]').fill(fixture['password'])
    login.locator('button[type=submit]').click()
    expect(login.locator('[data-write-status]')).to_contain_text('模拟预览')
    pref = section(neighbor, 'preference')
    expect(pref.locator('[name=pageSize]')).to_be_enabled()
    pref.locator('[name=pageSize]').fill('32')
    pref.locator('button[type=submit]').click()
    expect(pref.locator('[data-write-status]')).to_contain_text('模拟预览')
    pref.locator('[data-user-mode=account]').click()
    section(neighbor, 'account').locator('[data-user-mode=sessions]').click()
    expect(section(neighbor, 'sessions').locator('[data-device-agent]').first).to_be_visible()
    page.wait_for_load_state('networkidle')
    api_requests = [(method, path) for method, path in requests if path.startswith('/api/') or method != 'GET']
    assert not api_requests, f'独立预览触发了真实读写：{api_requests}'
    print('独立预览：登录、偏好提交和设备列表均为模拟；浏览器记录到业务请求 0', flush=True)


def session_failure(page, requests):
    page.set_viewport_size({'width': 375, 'height': 812})
    page.goto(origin + fixture['account'], wait_until='networkidle')
    entry, _ = roots(page)
    field = section(entry, 'login').locator('[name=account]')
    field.fill('断网前的输入')
    def top():
        return field.evaluate('el => el.getBoundingClientRect().top + scrollY')
    before = top()
    retry = entry.locator('[data-user-retry]')
    page.context.set_offline(True)
    try:
        entry.evaluate('el => window.WPSiteData.refresh(el)')
        expect(retry).to_be_visible()
        expect(entry.locator('[data-site-status]').first).not_to_be_empty()
        assert abs(top() - before) < 1, '会话读取失败导致输入框移位'
        expect(field).to_have_value('断网前的输入')
    finally:
        page.context.set_offline(False)
    with page.expect_response(origin + user_api + 'session'):
        retry.click()
    expect(retry).to_be_hidden()
    expect(field).to_have_value('断网前的输入')
    assert abs(top() - before) < 1, '重试后输入框移位'


def published(page, requests):
    path = origin + fixture['account']
    with page.expect_response(origin + user_api + 'session') as guest:
        r = page.goto(path)
    assert r.status == 200 and facts(guest.value)['authenticated'] is False, '初次打开不是访客发布页'
    entry, neighbor = roots(page)
    login = section(entry, 'login').locator('form')
    other_login = section(neighbor, 'login').locator('form')
    expect(login.locator('button[type=submit]')).to_be_enabled()
    other_login.locator('[name=account]').fill('邻近表单的未提交输入')
    login.locator('[name=account]').fill(fixture['username'])
    login.locator('[name=password]').fill('wrong-' + fixture['password'])
    before = len([p for _, p in requests if p == fixture['account']])
    submit(page, login, 'login', 401)
    expect(login.locator('[data-write-status] [data-ui-error][role=alert]')).to_contain_text('账号或密码不正确')
    expect(section(entry, 'login')).to_be_visible()
    assert login.locator('[name=password]').input_value() == 'wrong-' + fixture['password'], '校验失败清掉了输入'
    expect(login.locator('[name=account]')).to_have_value(fixture['username'])
    expect(other_login.locator('[name=account]')).to_have_value('邻近表单的未提交输入')
    expect(neighbor.locator('[data-ui-error], [data-user-receipt]')).to_have_count(0)
    assert page.url == path and before == len([p for _, p in requests if p == fixture['account']]), '失败后发生了导航或刷新'
    login.locator('[name=password]').fill(fixture['password'])
    submit(page, login, 'login')
    account = section(entry, 'account')
    expect(account.locator('[data-user-value=displayName]')).to_have_text(fixture['nickname'])
    expect(account).to_be_visible()
    expect(section(neighbor,'account')).to_be_visible()
    expect(section(neighbor,'account').locator('[data-user-value=displayName]')).to_have_text(fixture['nickname'])
    expect(section(neighbor,'login')).to_be_hidden()
    api = page.context.request
    info = facts(api.get(origin + user_api + 'account'))
    assert info['username'] == fixture['username'] and info['nickname'] == fixture['nickname'], '登录后的界面与本人资料不符'
    print('访客会话 200，登录校验 HTML 401 不导航且保留输入，真实原生表单登录 HTML 200 并显示本人账号', flush=True)
    expect(account.locator('[data-user-business-load]')).to_have_count(4)
    expect(neighbor.locator('[data-user-business-load]')).to_have_count(1)
    expect(neighbor.locator('[data-user-business-load]')).to_have_attribute('data-read-src', '/api/site/loyalty/card')
    for domain in ('loyalty','affiliate','subscription','funnel'):
        with page.expect_response(origin+'/api/site/'+domain+'/card') as card:
            account.locator('[data-user-business-load][data-read-src="/api/site/'+domain+'/card"]').click()
        assert card.value.status == 200, (domain,card.value.status,card.value.text())
        expect(account.locator('[data-'+domain+'-card]')).to_be_visible()
    print('账号内四个业务入口均按需读取真实固定片段 HTTP 200',flush=True)


    pref = section(entry, 'preference').locator('form')
    names = ('emailNotify', 'smsNotify', 'showOnline')
    mismatches = []
    for flags in ((False, True, False), (True, False, True)):
        account.locator('[data-user-mode=preference]').click()
        assert account.locator('[data-user-business-result]').evaluate_all('(hosts)=>hosts.every(host=>!host.childElementCount)'), '切走账号未清理私有卡片'
        expect(pref.locator('[name=pageSize]')).to_be_enabled()
        for key, checked in zip(names, flags):
            pref.locator(f'input[type=checkbox][name={key}]').set_checked(checked)
        response = submit(page, pref, 'account/preference')
        fields = parse_qs(response.request.post_data or '')
        assert tuple(k in fields for k in names) == flags, '真实表单勾选与字段编码不符'
        info = facts(api.get(origin + user_api + 'account'))
        persisted = tuple(info[k] for k in names)
        page.reload()
        expect(account.locator('[data-user-value=displayName]')).to_have_text(fixture['nickname'])
        account.locator('[data-user-mode=preference]').click()
        expect(pref.locator('[name=pageSize]')).to_be_enabled()
        reloaded = tuple(pref.locator(f'input[type=checkbox][name={k}]').is_checked() for k in names)
        if not flags == persisted == reloaded:
            mismatches.append(f'提交 {flags}，账号 API {persisted}，刷新回显 {reloaded}')
        section(entry, 'preference').locator('[data-user-mode=account]').click()
    if not mismatches:
        print('两次偏好保存均由原生表单提交并返回 HTML 200，三项复选框的勾选与取消均与账号 API、整页刷新回显一致', flush=True)
    # 同为已登录的真实换号必须换主体，并拒绝旧用户的真实迟到卡片。
    original_subject=facts(api.get(origin+user_api+'session'))['subject']
    assert isinstance(original_subject,str) and original_subject
    assert api.post(origin+'/__test/benefits/arm').status==204
    account.locator('[data-user-business-load][data-read-src="/api/site/loyalty/card"]').click()
    for _ in range(100):
        if api.get(origin+'/__test/benefits/entered').status==204:break
        page.wait_for_timeout(20)
    else:raise AssertionError('未捕获真实在途卡片')
    page.evaluate('(root)=>window._oldBenefitTarget=root.querySelector("[data-user-business-result]")',entry.element_handle())
    token=api.get(origin+user_api+'session').headers['x-csrf-token']
    changed=api.post(origin+user_api+'login',form={'account':fixture['secondUsername'],'password':fixture['password']},headers={'X-CSRF-Token':token})
    assert facts(changed)['authenticated'] is True
    switched_session=api.get(origin+user_api+'session')
    new_subject=facts(switched_session)['subject']
    assert new_subject and new_subject!=original_subject
    page.evaluate('(root)=>window.WPSiteData.refresh(root)',entry.element_handle())
    expect(account.locator('[data-user-value=displayName]')).to_have_text(fixture['secondNickname'])
    assert page.evaluate('!window._oldBenefitTarget.isConnected'),'换号未断开旧卡片宿主'
    assert api.post(origin+'/__test/benefits/release').status==204
    page.wait_for_timeout(200)
    expect(account.locator('[data-loyalty-card]')).to_have_count(0)
    assert account.locator('[data-user-business-result]').evaluate_all('(hosts)=>hosts.every(host=>!host.childElementCount)'), '迟到响应回填了前一会员卡片'
    print('真实JSON换号后主体字符串改变，旧卡片真实响应迟到释放仍未回填',flush=True)
    submit(page, account.locator('form[action="/api/site/user/ui/logout"]'), 'logout')
    expect(login.locator('button[type=submit]')).to_be_visible()
    expect(login.locator('button[type=submit]')).to_be_enabled()
    expect(account.locator('[data-user-value=displayName]')).to_have_text('')
    expect(section(neighbor,'login')).to_be_visible()
    expect(neighbor.locator('[data-user-value=displayName]')).to_have_text('')
    assert neighbor.locator('[data-user-business-result]').evaluate_all('(hosts)=>hosts.every(host=>!host.childElementCount)'), '退出后邻近实例还保留私有业务卡片'
    assert facts(api.get(origin + user_api + 'session'))['authenticated'] is False, '退出后会话不是匿名'
    facts(api.get(origin + user_api + 'account'), 401)
    posts = [p for method, p in requests if method == 'POST' and p.startswith(user_api)]
    assert posts == [user_api + 'ui/' + op for op in ('login', 'login', 'account/preference', 'account/preference', 'logout')], '发布页有遗漏或重复的账号写请求'
    print('退出 HTML 200，访客重新匿名、资料 API 401；主链5次原生表单提交与1次真实JSON换号', flush=True)
    assert not mismatches, f'偏好 {names}：' + '；'.join(mismatches)


def registration(page, requests):
    page.goto(origin + fixture['account'])
    entry, neighbor = roots(page)
    expect(section(entry, 'login').locator('button[type=submit]')).to_be_enabled()
    section(entry, 'login').locator('[data-user-mode=register]').click()
    reg = entry.locator('form[data-user-register-entry]')
    reg.locator('[name=username]').fill('pendingmember')
    reg.locator('[name=email]').fill(fixture['suppressed'])
    reg.locator('[name=password]').fill(fixture['password'])
    submit(page, reg, 'register')
    queued = reg.locator(receipt).get_attribute('data-user-mail-queued')
    assert queued == 'false', f'硬退信收件人未入队，注册回执 data-user-mail-queued 却为 {queued}'
    expect(entry.locator('[data-user-register-verify]')).to_be_visible()
    label = entry.locator('[data-user-flow-label=activation-mail-failed]').text_content()
    expect(entry.locator('[data-site-status]').first).to_have_text(label)
    expect(neighbor.locator('[data-user-register-verify]')).to_be_hidden()
    expect(neighbor.locator('[data-user-receipt]')).to_have_count(0)
    posts = [p for method, p in requests if method == 'POST' and p.startswith(user_api)]
    assert posts == [user_api + 'ui/register'], '注册产生了重复或意外的账号写请求'
    print('硬退信收件人真实注册 HTML 200，只有本组件显示未入队回执与验证步骤', flush=True)


def data_consumer(page, _requests):
    # 原路径的数据消费者仍以标准表单发请求、收 JSON；不与其他浏览器用例共用身份。
    api = page.context.request
    session = api.get(origin + user_api + 'session')
    response = api.post(origin + user_api + 'login', form={'account': fixture['username'], 'password': fixture['password']},
                        headers={'X-CSRF-Token': session.headers['x-csrf-token']})
    assert facts(response)['authenticated'] is True, '原登录 POST 的 JSON 未反映真实登录'
    logged_out = api.post(origin + user_api + 'logout', form={}, headers={'X-CSRF-Token': response.headers['x-csrf-token']})
    assert facts(logged_out)['authenticated'] is False, '原退出 POST 的 JSON 未反映真实退出'
    print('独立数据消费者原路径登录、退出各一次 JSON 200；没有替换任何本机响应', flush=True)


def challenge(page, requests):
    # 发布页与登录提交均走真实服务。仅用本地脚本替代外站，不传出凭据。
    page.set_extra_http_headers({'X-Test-Risk':'challenge'})
    sdk = 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit'
    page.route(sdk, lambda route: route.fulfill(content_type='application/javascript', body="""
        window.turnstile = {
          render(node, opts) {
            const input = document.createElement('input');
            input.name = opts['response-field-name'];
            input.type = 'hidden';
            input.value = opts.action;
            node.appendChild(input);
            return 'fixture';
          },
          remove() {}, reset() {}
        };
    """))
    r = page.goto(origin + fixture['account'])
    assert 'https://challenges.cloudflare.com' in r.headers.get('content-security-policy','')
    entry, neighbor = roots(page)
    login = section(entry, 'login').locator('form')
    expect(login.locator('button[type=submit]')).to_be_enabled()
    assert not any(p == '/turnstile/v0/api.js' for _, p in requests)
    login.locator('[name=account]').fill('temporaryvisitor')
    login.locator('[name=password]').fill('incorrect-fixture-password')
    for _ in range(6):
        with page.expect_response(origin + user_api + 'ui/login') as attempt:
            login.locator('button[type=submit]').click()
        if attempt.value.status == 428:
            break
        assert attempt.value.status == 401
        expect(login.locator('[data-write-status] [data-ui-error]')).to_be_visible()
    assert attempt.value.status == 428
    expect(login.locator('[name=challenge_token]')).to_have_value('site_login')
    expect(neighbor.locator('[name=challenge_token]')).to_have_count(0)
    expect(login.locator('[name=password]')).to_have_value('incorrect-fixture-password')
    assert len([p for _,p in requests if p == '/turnstile/v0/api.js']) == 1
    assert login.evaluate('f => new FormData(f).get("challenge_token")') == 'site_login'
    assert not login.evaluate('f => f._testAccepted || 0')
    section(entry, 'login').locator('[data-user-mode=register]').click()
    reg = entry.locator('form[data-user-register-entry]')
    reg.locator('[name=username]').fill(fixture['username'])
    reg.locator('[name=email]').fill('occupied@example.invalid')
    reg.locator('[name=password]').fill(fixture['password'])
    for _ in range(6):
        with page.expect_response(origin + user_api + 'ui/register') as attempt:
            reg.locator('button[type=submit]').click()
        if attempt.value.status == 428:
            break
        assert attempt.value.status == 409
        expect(reg.locator('[data-write-status] [data-ui-error]')).to_be_visible()
    assert attempt.value.status == 428
    expect(reg.locator('[name=challenge_token]')).to_have_value('register')
    assert len([p for _,p in requests if p == '/turnstile/v0/api.js']) == 1
    assert not reg.evaluate('f => f._testAccepted || 0')
    print('真实登录与注册风险升级均返回 428，脚本按需加载一次，表单回执按动作隔离', flush=True)


def run(browser, case):
    ctx = browser.new_context(ignore_https_errors=True, locale='zh-CN', service_workers='block')
    requests, replies, errors, external = [], [], [], []
    # 本机真实请求不匹配本规则，可直接由浏览器发送；意外的外站则阻断并判失败。
    def block(route):
        external.append(urlsplit(route.request.url).hostname)
        route.abort()
    ctx.route(lambda u: u.startswith(('http://', 'https://')) and not u.startswith(origin + '/'), block)
    ctx.on('request', lambda r: requests.append((r.method, urlsplit(r.url).path)))
    # 只旁听成功事件，不触发事件或介入写基座、网络和表单操作。
    ctx.add_init_script("document.addEventListener('write:success', e => { if (e.target instanceof HTMLFormElement) e.target._testAccepted = (e.target._testAccepted || 0) + 1; });")
    page = ctx.new_page()
    page.set_default_timeout(5000)
    page.on('pageerror', lambda err: errors.append(f'{err.name}: {str(err).splitlines()[0][:180]}'))
    page.on('response', lambda r: replies.append((r.request.method, urlsplit(r.url).path, r.status)))
    try:
        case(page, requests)
        assert not external and not errors, f'外站请求 {len(external)}，页面异常 {errors}'
    except Exception as err:
        # 只输出路径、状态与断言摘要，不转储请求头、表单值、会话或文档。
        msg = str(err).split('Call log:')[0].replace(fixture['password'], '[省略]').replace(fixture['adminCookie'].split('=', 1)[1], '[省略]')
        raise RuntimeError(f'{case.__name__}：{msg.strip()}；页面异常 {errors}；近期响应 {replies[-14:]}') from None
    finally:
        ctx.close()


with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.getenv('GOWP_CHROME', '/usr/bin/google-chrome'),
                                 args=['--disable-background-networking', '--no-proxy-server', '--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1'])
    failures = []
    try:
        for case in (plain, preview, session_failure, published, registration, data_consumer, challenge):
            try:
                run(browser, case)
            except RuntimeError as err:
                failures.append(str(err))
    finally:
        browser.close()
    if failures:
        sys.exit('\n'.join(failures))
