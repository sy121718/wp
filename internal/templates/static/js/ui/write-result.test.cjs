const test = require('node:test');
const assert = require('node:assert/strict');
const { env } = require('./write-base-test-env.cjs');

const visitor = { 'data-write-session': 'visitor' };
const rotate = { 'X-CSRF-Token': 'rotated' };

test('访客事件只给提交标识，不复制请求正文、令牌或响应上下文', async () => {
    for (const onForm of [true, false]) {
        const e = env(onForm ? visitor : {});
        e.window.WPSiteSession = { csrfToken: 'visitor-token' };
        const body = new URLSearchParams('password=secret');
        body.toString = () => assert.fail('访客事件不可另行序列化正文');
        const send = () => e.start({submitter:onForm ? null : e.node(visitor), body});
        assert.equal(await e.finish(send()), true);
        assert.equal(await e.finish(send()), true);
        assert.deepEqual(e.events.map(ev => ev.type), ['write:start','write:success','write:start','write:success']);
        for (const {bubbles, detail} of e.events) {
            assert.equal(bubbles, true);
            assert.equal(detail.owner, e.form);
            assert.deepEqual(Object.keys(detail).sort(), ['owner','requestKey']);
            assert.equal(Object.isFrozen(detail.requestKey), true);
            assert.deepEqual(Object.keys(detail.requestKey), []);
        }
        const [a, b, c, d] = e.events.map(ev => ev.detail.requestKey);
        assert.equal(a, b); assert.equal(c, d); assert.notEqual(a, c);
    }
});

test('后台只有显式声明快照才保留提交时的非令牌字段', async () => {
    const e = env({'data-write-snapshot':''});
    const call = e.start({body:new URLSearchParams('title=keep&csrf_token=secret')});
    call.request.body.set('title', 'edited');
    assert.equal(await e.finish(call), true);
    assert.equal(e.events[0].detail.requestBody, 'title=keep');
});

test('响应中的 HX 指令拒绝交换、导航及成功通知', async () => {
    const e = env({'data-write-reload':''});
    assert.equal(await e.finish(e.start(), {'HX-Redirect':'/wrong','HX-Trigger':'wrong'}), false);
    assert.match(e.status.textContent, /不得携带/);
    assert.deepEqual(e.events, []); assert.deepEqual(e.nav, []); assert.equal(e.toasts.length, 1);
});

test('访客轮换只更新明确访客会话，后台请求不混用 token', async () => {
    for (const isVisitor of [true, false]) {
        const e = env(isVisitor ? visitor : {});
        e.window.WPSiteSession = { csrfToken: 'visitor-token' };
        const call = e.start();
        assert.equal(call.request.headers['X-CSRF-Token'], isVisitor ? 'visitor-token' : 'csrf-token');
        assert.equal(await e.finish(call, rotate), true);
        assert.equal(e.window.WPSiteSession.csrfToken, isVisitor ? 'rotated' : 'visitor-token');
    }
});

test('不同表单乱序响应不能用旧令牌覆盖已完成的访客轮换', async () => {
    const e = env(visitor);
    const session = e.window.WPSiteSession = { csrfToken: 'visitor-token' };
    const old = e.start();
    const other = e.node({ 'data-write': '', ...visitor });
    const login = e.start({form:other, target:e.node(), action:'/login'});
    assert.equal(await e.finish(login, rotate), true);
    assert.equal(await e.finish(old, {'X-CSRF-Token':'visitor-token'}), true);
    assert.equal(session.csrfToken, 'rotated');
    const next = e.start();
    assert.equal(next.request.headers['X-CSRF-Token'], 'rotated');
    await e.finish(next);
});

test('表单移除或结果过期不阻断会话轮换，但旧会话响应不能更新替换后的会话', async () => {
    for (const kind of ['removed', 'stale', 'replaced']) {
        const e = env(visitor);
        e.window.WPSiteSession = { csrfToken: 'visitor-token' };
        const call = e.start();
        if (kind === 'removed') e.form.isConnected = false;
        const next = kind === 'stale' ? e.start() : null;
        if (kind === 'replaced') e.window.WPSiteSession = { csrfToken: 'visitor-token' };
        assert.equal(await e.finish(call, rotate), false);
        assert.equal(e.window.WPSiteSession.csrfToken, kind === 'replaced' ? 'visitor-token' : 'rotated', kind);
        assert.equal(e.events.some(ev => ev.type === 'write:success'), false);
        assert.deepEqual(e.nav, []);
        if (next) await e.finish(next);
    }
});

test('重复加载不清除请求对象注册，也不恢复 JSON 结果处理 API', async () => {
    const e = env({ 'data-write-builder': 'rows' });
    e.base.registerPayloadBuilder('rows', () => ({ rows: [] }));
    e.reload();
    const call = e.start();
    assert.deepEqual(JSON.parse(call.request.body), { rows: [] });
    assert.equal(e.base.registerResultHandler, undefined);
    assert.equal(await e.finish(call), true);
});

test('只读预览在请求发送前拒绝写入，同时拦截普通 POST 和按钮改写的 POST', async () => {
    const e = env({}, { preview: true });
    assert.equal(await e.start().done, false);
    assert.equal(e.sends.length, 0);
    assert.match(e.status.textContent, /模拟预览/);
    for (const [method, override, expected] of [['post',null,true],['get','post',true],['get',null,false]]) {
        let stopped = false;
        const form = e.node({method});
        e.listeners.submit({target:form, submitter:e.node({formmethod:override}), preventDefault() { stopped = true; }});
        assert.equal(stopped, expected);
    }
});

test('传输异常只提示一次且不泄漏内部异常', async () => {
    const e = env();
    assert.equal(await e.error(e.start()), false);
    assert.equal(e.status.getAttribute('data-tone'), 'error');
    assert.doesNotMatch(e.status.textContent, /private-network-detail/);
    assert.equal(e.toasts.length, 1);
});
