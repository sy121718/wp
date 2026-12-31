const test = require('node:test');
const assert = require('node:assert/strict');
const { env } = require('./write-base-test-env.cjs');

test('请求基座公开原生请求与复杂请求对象注册，不提供结果解释器或兼容别名', async () => {
    const e = env();
    assert.deepEqual(Object.keys(e.base).sort(), ['readJSON', 'registerPayloadBuilder', 'request'].sort());
    assert.equal(e.window.WPJsonWrite, undefined);
    assert.equal(e.window.WBFormBody, undefined);
});

test('本站写端点不限路径前缀；设置 CSRF、HTML 和操作回执 Accept 与禁止跟随重定向', async () => {
    const e = env();
    for (const path of ['/write', '/admin/products', '/api/test']) {
        const call = e.start({action:path});
        assert.equal(call.request.headers['X-CSRF-Token'], 'csrf-token');
        assert.equal(call.request.headers.Accept, 'text/html, application/json');
        assert.equal(call.request.redirect, 'error');
        assert.equal(call.request.mode, 'same-origin');
        assert.equal(await e.finish(call), true);
    }
    const read = e.start({action:'/read', method:'GET'});
    assert.equal(read.request.headers['X-CSRF-Token'], undefined);
    assert.equal(read.request.headers.Accept, 'text/html');
    assert.equal(await e.finish(read), true);
    const invalid = e.start({action:'https://other.test/write'});
    assert.equal(await invalid.done, false);
    assert.equal(invalid.request, undefined);
    assert.match(e.status.textContent, /本站端点/);
});

test('复杂对象提供器接收真实表单与具名按钮，不处理结果或强制普通表单 JSON', async () => {
    const e = env({ 'data-write-builder': 'rows' });
    const button = e.node();
    e.base.registerPayloadBuilder('rows', (form, submitter) => {
        assert.equal(form, e.form); assert.equal(submitter, button);
        return { rows: [{ id: '9007199254740993', quantity: 0 }] };
    });
    const ctx = e.start({submitter:button});
    assert.deepEqual(JSON.parse(ctx.request.body), { rows: [{ id: '9007199254740993', quantity: 0 }] });
    assert.equal(ctx.request.headers['Content-Type'], 'application/json');
    assert.throws(() => e.base.registerPayloadBuilder('rows', () => ({})), /重复注册/);
    assert.throws(() => e.base.registerPayloadBuilder('', () => ({})), /名称和函数/);
    assert.equal(await e.finish(ctx), true);
    const unknown = env({ 'data-write-builder': 'missing' });
    assert.equal(await unknown.start().done, false);
    assert.equal(unknown.sends.length, 0);
});

test('普通表单保留原生 body，不另设 Content-Type 或执行器', async () => {
    const e = env(), body = new URLSearchParams('title=keep'), call = e.start({body});
    assert.equal(call.request.body, body);
    assert.equal(call.request.headers['Content-Type'], undefined);
    assert.equal(await e.finish(call), true);
});

test('后台成功事件默认只携带原 owner，无正文或请求上下文', async () => {
    const e = env();
    assert.equal(await e.finish(e.start()), true);
    assert.equal(e.events.length, 1);
    assert.equal(e.events[0].type, 'write:success');
    assert.equal(e.events[0].bubbles, true);
    assert.equal(e.events[0].detail.owner, e.form);
    assert.deepEqual(Object.keys(e.events[0].detail), ['owner']);
});

test('对象提供器拒绝空值、标量、数组和异步对象', async () => {
    for (const expression of ['null', 'false', '1', '"text"', '[]', 'Promise.resolve({})']) {
        const e = env({ 'data-write-builder': 'bad' });
        // 在不同 realm 中创建 Promise，确保异步对象不会因 instanceof 失效而被接纳。
        const vm = require('node:vm');
        e.base.registerPayloadBuilder('bad', vm.runInNewContext('() => ' + expression));
        assert.equal(await e.start().done, false);
        assert.equal(e.sends.length, 0);
    }
});

test('outerHTML 交换广播新节点，旧目标已脱离时仍通知内容就绪', async () => {
    const e = env();
    let card;
    e.target.replaceWith = fragment => { card = fragment.children[0]; e.target.isConnected = false; };
    assert.equal(await e.finish(e.start({swap:'outerHTML'})), true);
    assert.deepEqual(e.docEvents.map(ev => ev.type), ['wb:request-start','wb:rescan','wb:content-ready','wb:request-end']);
    assert.equal(e.docEvents[2].detail.el, card);
});

test('操作回执只按表单声明导航、刷新和转存提示，过期或拒绝时无成功动作', async () => {
    const action = (call, code = 200) => {
        call.resolve(new Response(JSON.stringify({code,message:'Saved'}), {status:code,
            headers:{'Content-Type':'application/json', 'X-UI-Action':'1'}}));
        return call.done;
    };
    for (const [attrs, expected] of [
        [{'data-write-next':'/done'},'https://example.test/done'],
        [{'data-write-reload':''},'reload'],
        [{'data-write-nav':'a'},null],
    ]) {
        const e = env(attrs);
        e.target.setAttribute('data-write-result','');
        const flashed = [];
        e.window.WBUI.toast.flash = text => flashed.push(text);
        assert.equal(await action(e.start({action:'/old', isCurrent:() => false})), false);
        assert.equal(await e.start({action:'/old'}).done, false);
        assert.equal(e.sends.length, 1);
        assert.equal(await action(e.start(),403), false);
        assert.equal(await action(e.start({method:'GET'})), false);
        assert.deepEqual(e.nav, []);
        assert.deepEqual(flashed, []);
        assert.equal(await action(e.start()), !!expected);
        assert.deepEqual(e.nav, expected ? [expected] : []);
        assert.deepEqual(flashed, expected ? ['Saved'] : []);
        assert.equal(e.docEvents.filter(event => event.type === 'wb:rescan').length,0);
        assert.equal(e.events.filter(event => event.type === 'write:success').length,Number(!!expected));
    }
});

test('表单或提交按钮声明非法固定去向时不发送写请求', async () => {
    for (const next of ['https://wrong.test', '//other.test/path', 'https://user@example.test', '   ']) {
        for (const override of [true, false]) {
            const e = env({'data-write-next': override ? '/done' : next});
            const submitter = e.node();
            if (override) submitter.setAttribute('data-write-next', next);
            assert.equal(await e.start({submitter}).done, false);
            assert.equal(e.sends.length, 0);
            assert.deepEqual(e.nav, []);
        }
    }
});
