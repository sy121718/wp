const test = require('node:test');
const assert = require('node:assert/strict');
const { env } = require('./write-base-test-env.cjs');

test('写基座仅公开归属与复杂请求对象注册，不提供结果解释器或兼容别名', () => {
    const e = env();
    assert.deepEqual(Object.keys(e.base).sort(), ['owns', 'registerPayloadBuilder'].sort());
    assert.equal(e.window.WPJsonWrite, undefined);
    assert.equal(e.window.WBFormBody, undefined);
});

test('本站写端点不限路径前缀；设置 CSRF、HTML Accept 与禁止跟随重定向', () => {
    const e = env();
    for (const path of ['/write', '/admin/products', '/api/test']) {
        const ctx = e.configure(null, path);
        e.hooks.htmx_before_request(e.form, { ctx });
        assert.equal(e.base.owns(ctx), true);
        assert.equal(ctx.request.headers['X-CSRF-Token'], 'csrf-token');
        assert.equal(ctx.request.headers.Accept, 'text/html');
        assert.equal(ctx.request.redirect, 'error');
        assert.equal(ctx.request.timeout, 30000);
        e.finish(ctx);
    }
    const read = e.configure(null, '/read', 'GET');
    assert.equal(e.base.owns(read), true);
    assert.equal(read.request.headers['X-CSRF-Token'], undefined);
    assert.equal(read.request.headers.Accept, 'text/html');
    const invalid = e.configure(null, 'https://other.test/write');
    assert.throws(() => e.hooks.htmx_before_request(e.form, { ctx: invalid }), /本站端点/);
});

test('复杂对象提供器接收真实表单与具名按钮，不处理结果或强制普通表单 JSON', () => {
    const e = env({ 'data-write-builder': 'rows' });
    const button = e.node();
    e.base.registerPayloadBuilder('rows', (form, submitter) => {
        assert.equal(form, e.form); assert.equal(submitter, button);
        return { rows: [{ id: '9007199254740993', quantity: 0 }] };
    });
    const ctx = e.start(button);
    assert.deepEqual(JSON.parse(ctx.request.body), { rows: [{ id: '9007199254740993', quantity: 0 }] });
    assert.equal(ctx.request.headers['Content-Type'], 'application/json');
    assert.throws(() => e.base.registerPayloadBuilder('rows', () => ({})), /重复注册/);
    assert.throws(() => e.base.registerPayloadBuilder('', () => ({})), /名称和函数/);
    const unknown = env({ 'data-write-builder': 'missing' });
    assert.throws(() => unknown.start(), /未注册/);
});

test('普通表单保留 HTMX 原生 body，不另设 Content-Type 或执行器', () => {
    const e = env(), ctx = e.configure(), body = ctx.request.body;
    e.hooks.htmx_before_request(e.form, { ctx });
    assert.equal(ctx.request.body, body);
    assert.equal(ctx.request.headers['Content-Type'], undefined);
});

test('成功事件保留正文快照并携带原 owner 与请求 ctx', () => {
    const e = env(), ctx = e.start();
    ctx.request.body.set('title', 'edited');
    ctx.text = '<p>saved</p>';
    ctx.response = { headers: new Headers({ 'Content-Type': 'text/html' }), raw: { ok: true, redirected: false } };
    e.hooks.htmx_before_response(e.form, { ctx });
    assert.notEqual(e.hooks.htmx_after_request(e.form, { ctx }), false);
    e.hooks.htmx_after_swap(e.form, { ctx });
    e.finish(ctx);
    assert.equal(e.events.length, 1);
    assert.equal(e.events[0].type, 'write:success');
    assert.equal(e.events[0].bubbles, true);
    assert.equal(e.events[0].detail.owner, e.form);
    assert.equal(e.events[0].detail.ctx, ctx);
    assert.equal(e.events[0].detail.requestBody, 'title=keep');
});

test('对象提供器拒绝空值、标量、数组和异步对象', () => {
    for (const expression of ['null', 'false', '1', '"text"', '[]', 'Promise.resolve({})']) {
        const e = env({ 'data-write-builder': 'bad' });
        // 在不同 realm 中创建 Promise，确保异步对象不会因 instanceof 失效而被接纳。
        const vm = require('node:vm');
        e.base.registerPayloadBuilder('bad', vm.runInNewContext('() => ' + expression));
        assert.throws(() => e.start(), /必须返回对象/);
    }
});

function createWidgetHarness(e) {
    const widgetEvents = [];
    const skeleton = Object.assign(e.node({ 'data-slot': 'skeleton' }), { hidden: false });
    const statusBox = Object.assign(e.node({ 'data-write-status': '', role: 'status' }), { hidden: true });
    statusBox.replaceChildren = child => { statusBox.textContent = child?.textContent ?? ''; };
    const errWrap = Object.assign(e.node({ 'data-widget-error': '' }), { hidden: true });
    const retryBtn = Object.assign(e.node({ 'data-widget-retry': '' }), { nodeType: 1 });
    const widget = e.node({ 'data-widget': '', 'data-widget-state': 'loading' });
    widget.matches = sel => sel === '[data-widget]';
    widget.closest = sel => sel === '[data-widget]' ? widget : null;
    widget.querySelector = sel => {
        if (sel === '[data-write-status]') return statusBox;
        if (sel === '[data-widget-error]') return errWrap;
        return null;
    };
    widget.querySelectorAll = sel => sel === '[data-slot="skeleton"]' ? [skeleton] : [];
    widget.dispatchEvent = ev => { widgetEvents.push(ev); };
    retryBtn.closest = sel => {
        if (sel === '[data-widget-retry]') return retryBtn;
        if (sel === '[data-widget]') return widget;
        return null;
    };
    return { widget, skeleton, statusBox, errWrap, retryBtn, widgetEvents };
}

test('懒加载组件 GET 失败（含 403/500 错误片段）时隐藏骨架、展示内联错误区且不弹全局 toast', () => {
    const e = env();
    const { widget, skeleton, statusBox, errWrap } = createWidgetHarness(e);
    const ctx = {
        request: { method: 'GET', action: '/admin/orders/widgets/recent', headers: {}, body: null },
        target: widget,
    };
    e.hooks.htmx_config_request(widget, { ctx });
    e.hooks.htmx_before_request(widget, { ctx });
    assert.equal(widget.getAttribute('data-widget-state'), 'loading');
    assert.equal(skeleton.hidden, false);
    assert.equal(errWrap.hidden, true);

    const errFrag = Object.assign(e.node(), {
        tagName: 'DIV',
        textContent: '没有权限查看该组件',
        matches: sel => sel === '[data-ui-error][role="alert"]',
        attributes: [],
        querySelectorAll: () => [],
    });
    const fakeFrag = { firstElementChild: errFrag, children: [errFrag] };
    e.document.createElement = tag => tag === 'template' ? { content: fakeFrag } : null;
    ctx.text = '<div data-ui-error role="alert">没有权限查看该组件</div>';
    ctx.response = { headers: new Headers({ 'Content-Type': 'text/html' }), raw: { ok: false, status: 403, redirected: false } };

    e.hooks.htmx_before_response(widget, { ctx });
    assert.equal(e.hooks.htmx_after_request(widget, { ctx }), false);
    e.finish(ctx);

    assert.equal(widget.getAttribute('data-widget-state'), 'error');
    assert.equal(skeleton.hidden, true);
    assert.equal(errWrap.hidden, false);
    assert.equal(statusBox.hidden, false);
    assert.equal(statusBox.getAttribute('role'), 'alert');
    assert.equal(statusBox.textContent, '没有权限查看该组件');
    assert.equal(e.toasts.length, 0);
});

test('懒加载组件 GET 网络异常时展示兜底错误文案与重试入口且不弹全局 toast', () => {
    const e = env();
    const { widget, skeleton, statusBox, errWrap } = createWidgetHarness(e);
    const ctx = {
        request: { method: 'GET', action: '/admin/orders/widgets/recent', headers: {}, body: null },
        target: widget,
    };
    e.hooks.htmx_config_request(widget, { ctx });
    e.hooks.htmx_before_request(widget, { ctx });
    e.hooks.htmx_error(widget, { ctx, error: new Error('network-down') });
    e.finish(ctx);

    assert.equal(widget.getAttribute('data-widget-state'), 'error');
    assert.equal(skeleton.hidden, true);
    assert.equal(errWrap.hidden, false);
    assert.equal(statusBox.hidden, false);
    assert.equal(statusBox.textContent, '请求失败，请重试');
    assert.equal(e.toasts.length, 0);
});

test('点击组件重试按钮派发 wb:widget-retry，并在下次请求前恢复骨架隐藏错误区', () => {
    const e = env();
    const { widget, skeleton, statusBox, errWrap, retryBtn, widgetEvents } = createWidgetHarness(e);

    // 忙碌中忽略重复点击。
    widget.setAttribute('aria-busy', 'true');
    e.listeners.click({ target: retryBtn });
    assert.equal(widgetEvents.length, 0);

    // 非忙碌状态点击后派发 wb:widget-retry。
    widget.removeAttribute('aria-busy');
    e.listeners.click({ target: retryBtn });
    assert.equal(widgetEvents.length, 1);
    assert.equal(widgetEvents[0].type, 'wb:widget-retry');

    // 模拟先进入错误态，再发起一次新的请求。
    skeleton.hidden = true;
    errWrap.hidden = false;
    statusBox.hidden = false;
    statusBox.textContent = '旧错误';
    statusBox.setAttribute('data-tone', 'error');

    const ctx = {
        request: { method: 'GET', action: '/admin/orders/widgets/recent', headers: {}, body: null },
        target: widget,
    };
    e.hooks.htmx_config_request(widget, { ctx });
    e.hooks.htmx_before_request(widget, { ctx });

    assert.equal(widget.getAttribute('data-widget-state'), 'loading');
    assert.equal(skeleton.hidden, false);
    assert.equal(errWrap.hidden, true);
    assert.equal(statusBox.hidden, true);
    assert.equal(statusBox.textContent, '');
    assert.equal(statusBox.getAttribute('role'), 'status');
});

test('htmx:after:swap 在 outerHTML 替换后回退 sourceElement 或 parentElement 广播 wb:content-ready', () => {
    const e = env();
    e.window.htmx = { config: {}, process: () => {}, registerExtension: () => {} };
    delete e.window.WBUI.writeBase;
    e.reload();
    const docEvents = [];
    e.document.dispatchEvent = ev => { docEvents.push(ev); };

    const oldTarget = Object.assign(e.node(), { isConnected: false, nodeType: 1 });
    const newCard = Object.assign(e.node(), { isConnected: true, nodeType: 1 });
    e.listeners['htmx:after:swap']({ detail: { ctx: { target: oldTarget, sourceElement: newCard } } });
    assert.equal(docEvents.length, 1);
    assert.equal(docEvents[0].type, 'wb:content-ready');
    assert.equal(docEvents[0].detail.el, newCard);

    // 若回退节点是前导文本节点（nodeType === 3），则取 parentElement。
    const textNode = { isConnected: true, nodeType: 3, parentElement: newCard };
    e.listeners['htmx:after:swap']({ detail: { ctx: { target: oldTarget, sourceElement: textNode } } });
    assert.equal(docEvents.length, 2);
    assert.equal(docEvents[1].detail.el, newCard);
});
