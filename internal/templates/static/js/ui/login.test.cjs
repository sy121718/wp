const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

const loginJS = fs.readFileSync(__dirname + '/login.js', 'utf8');

function createHarness(fetchImpl, options = {}) {
    const handlers = {};
    const scripts = [];
    const storage = new Map();
    const navigations = [];
    const makeEl = (id, dataset = {}) => {
        const classes = new Set();
        const attrs = {};
        const el = {
            id,
            dataset: { ...dataset },
            textContent: '',
            value: '',
            src: options.initCaptchaSrc ?? 'data:image/png;base64,old',
            type: id === 'password' ? 'password' : 'text',
            checked: false,
            disabled: false,
            title: '',
            open: false,
            offsetWidth: 0,
            classList: {
                add: (c) => classes.add(c),
                remove: (c) => classes.delete(c),
                toggle: (c, on) => (on ? classes.add(c) : classes.delete(c)),
                contains: (c) => classes.has(c),
            },
            getAttribute: (k) => (k === 'src' ? el.src : attrs[k] ?? null),
            setAttribute: (k, v) => { attrs[k] = String(v); },
            addEventListener: (ev, fn) => { handlers[id + ':' + ev] = fn; },
            focus() {},
            contains: () => false,
        };
        return el;
    };

    const elements = {
        'captcha-img': makeEl('captcha-img', { msgBusy: '刷新过快', msgFailed: '验证码失败', msgTtl: '%s秒有效' }),
        'captcha-id': makeEl('captcha-id'),
        'login-msg': makeEl('login-msg'),
        'login-form': makeEl('login-form', { writeNext: options.next ?? '/admin', msgFailed: '登录失败', msgNetwork: '网络异常' }),
        'username': makeEl('username'),
        'password': makeEl('password'),
        'captcha': makeEl('captcha'),
        'remember-me': makeEl('remember-me'),
        'login-submit': makeEl('login-submit', { labelBusy: '登录中…', labelIdle: '登 录' }),
    };
    if (options.proofs) {
        elements['login-otp'] = { value: '001234' };
        if (options.adaptive) elements['login-challenge-retry'] = { ...makeEl('login-challenge-retry'), hidden: true };
        elements['login-challenge'] = { hidden: !!options.adaptive, querySelector: () => ({ value: options.proofs.token }) };
    }
    elements['captcha-id'].value = 'old-id';
    elements['username'].value = 'admin';
    elements['password'].value = 'fake-pass';
    elements['captcha'].value = '1234';

    const loc = { _href: 'http://site.test/login?next=https://other.test/', origin: 'http://site.test' };
    Object.defineProperty(loc, 'href', {
        get: () => loc._href,
        set: (v) => { loc._href = String(v); navigations.push(String(v)); },
    });

    const sandbox = {
        document: {
            createElement: tag => ({ tag }),
            head: {appendChild: script => scripts.push(script)},
            getElementById: (id) => elements[id] || null,
            querySelector: () => null,
            addEventListener: () => {},
        },
        window: { location: loc, turnstile: options.proofs },
        sessionStorage: {
            setItem: (k, v) => storage.set(k, v),
            getItem: (k) => storage.get(k) || null,
        },
        fetch: fetchImpl,
        URL,
        Node: class {},
        Error,
        Number,
        String,
        Boolean,
        Array,
        Object,
        RegExp,
        Promise,
    };

    vm.runInNewContext(loginJS, sandbox);

    async function submit() {
        let prevented = false;
        handlers['login-form:submit']({ preventDefault: () => { prevented = true; } });
        assert.equal(prevented, true);
        // flush promise microtasks
        for (let i = 0; i < 10; i++) await Promise.resolve();
    }

    async function refreshCaptcha() {
        handlers['captcha-img:click']();
        for (let i = 0; i < 10; i++) await Promise.resolve();
    }

    return { elements, storage, navigations, submit, refreshCaptcha, scripts };
}

function makeResp({ status = 200, ok = status >= 200 && status < 300, headers = { 'Content-Type': 'application/json; charset=utf-8' }, redirected = false, body = {}, jsonErr = null } = {}) {
    const map = new Map(Object.entries(headers).map(([k, v]) => [k.toLowerCase(), v]));
    return {
        status,
        ok,
        redirected,
        headers: { get: (k) => map.get(String(k).toLowerCase()) ?? null },
        json: jsonErr ? async () => { throw jsonErr; } : async () => body,
    };
}

test('登录拒绝空对象、非 200 code、空 data、缺 CSRF、错误头、重定向、Action 头、状态不符与网络异常', async () => {
    const cases = [
        ['空对象 {}', makeResp({ body: {} })],
        ['code=301', makeResp({ body: { code: 301, message: 'moved', data: { csrf_token: 't' } } })],
        ['code=200 但 data={}', makeResp({ body: { code: 200, message: 'ok', data: {} } })],
        ['csrf_token 为空白', makeResp({ body: { code: 200, message: 'ok', data: { csrf_token: '   ' } } })],
        ['csrf_token 非字符串', makeResp({ body: { code: 200, message: 'ok', data: { csrf_token: 123 } } })],
        ['缺少 message', makeResp({ body: { code: 200, data: { csrf_token: 'ok-token' } } })],
        ['缺少 Content-Type', makeResp({ headers: {}, body: { code: 200, message: 'ok', data: { csrf_token: 'ok-token' } } })],
        ['子串 Content-Type', makeResp({ headers: { 'Content-Type': 'text/plain; application/json' }, body: { code: 200, message: 'ok', data: { csrf_token: 'ok-token' } } })],
        ['unexpected redirected', makeResp({ redirected: true, body: { code: 200, message: 'ok', data: { csrf_token: 'ok-token' } } })],
        ['意外 X-UI-Action 头', makeResp({ headers: { 'Content-Type': 'application/json', 'X-UI-Action': '1' }, body: { code: 200, message: 'ok', data: { csrf_token: 'ok-token' } } })],
        ['HTTP 与 code 不符', makeResp({ status: 401, ok: false, body: { code: 200, message: 'ok', data: { csrf_token: 'ok-token' } } })],
        ['JSON 解析失败', makeResp({ jsonErr: new SyntaxError('bad') })],
        ['HTTP 500 JSON', makeResp({ status: 500, ok: false, body: { code: 500, message: '服务异常', data: null } })],
    ];

    for (const [name, resp] of cases) {
        const h = createHarness(async (url) => {
            if (url === '/api/admin/login') return resp;
            return makeResp({ body: { code: 200, message: '', data: { captcha_id: 'new-id', captcha_image: 'data:image/png;base64,new', expire_seconds: 60 } } });
        });
        await h.submit();
        assert.deepEqual(h.navigations, [], `${name}: 不应跳转 /admin`);
        assert.equal(h.storage.get('csrf_token') || null, null, `${name}: 不应写入 CSRF`);
        assert.equal(h.elements['login-submit'].disabled, false, `${name}: 应恢复登录按钮`);
        assert.ok(h.elements['login-msg'].textContent.length > 0, `${name}: 应显示可读错误`);
    }

    const net = createHarness(async (url) => {
        if (url === '/api/admin/login') throw new TypeError('network down');
        return makeResp({ body: {} });
    });
    await net.submit();
    assert.deepEqual(net.navigations, []);
    assert.equal(net.storage.get('csrf_token') || null, null);
    assert.equal(net.elements['login-submit'].disabled, false);
    assert.equal(net.elements['login-msg'].textContent, '网络异常');
});

test('登录仅在完整 200 信封且含非空 csrf_token 时写入存储并跳转 /admin', async () => {
    const h = createHarness(async (url) => {
        assert.equal(url, '/api/admin/login');
        return makeResp({ body: { code: 200, message: 'ok', data: { csrf_token: 'real-csrf-123' } } });
    });
    await h.submit();
    assert.equal(h.storage.get('csrf_token'), 'real-csrf-123');
    assert.deepEqual(h.navigations, ['http://site.test/admin']);
});

test('登录成功只进入表单声明的本站路径，缺少或非法目标时不发起登录', async () => {
    let calls = 0;
    const reply = async () => {
        calls++;
        return makeResp({body:{code:200, message:'ok', data:{csrf_token:'token', next:'https://other.test/'}}});
    };
    for (const next of ['', 'https://other.test/', '//other.test/', '/\\other.test', '/\t/other.test', 'javascript:alert(1)']) {
        const h = createHarness(reply, {next});
        await h.submit();
        assert.equal(calls, 0);
        assert.deepEqual(h.navigations, []);
        assert.equal(h.storage.size, 0);
    }
    const h = createHarness(reply, {next:'/admin?tab=overview'});
    await h.submit();
    assert.equal(calls, 1);
    assert.deepEqual(h.navigations, ['http://site.test/admin?tab=overview']);
});

test('验证码仅在图片与 ID 同时合法时更新，保留 429 提示并拒绝缺字段或错协议', async () => {
    const busy = createHarness(async () => makeResp({ status: 429, ok: false, body: { code: 429, message: 'too many', data: null } }));
    await busy.refreshCaptcha();
    assert.equal(busy.elements['captcha-img'].src, 'data:image/png;base64,old');
    assert.equal(busy.elements['captcha-id'].value, 'old-id');
    assert.equal(busy.elements['login-msg'].textContent, '刷新过快');

    const badCases = [
        makeResp({ body: { code: 200, message: '', data: { captcha_image: 'data:image/png;base64,onlyimg', captcha_id: '' } } }),
        makeResp({ body: { code: 200, message: '', data: { captcha_image: '', captcha_id: 'onlyid' } } }),
        makeResp({ headers: {}, body: { code: 200, message: '', data: { captcha_image: 'data:image/png;base64,x', captcha_id: 'id-x' } } }),
        makeResp({ redirected: true, body: { code: 200, message: '', data: { captcha_image: 'data:image/png;base64,x', captcha_id: 'id-x' } } }),
        makeResp({ body: { code: 301, message: '', data: { captcha_image: 'data:image/png;base64,x', captcha_id: 'id-x' } } }),
    ];
    for (const resp of badCases) {
        const h = createHarness(async () => resp);
        await h.refreshCaptcha();
        assert.equal(h.elements['captcha-img'].src, 'data:image/png;base64,old');
        assert.equal(h.elements['captcha-id'].value, 'old-id');
        assert.equal(h.elements['login-msg'].textContent, '验证码失败');
    }

    const ok = createHarness(async () => makeResp({
        body: { code: 200, message: '', data: { captcha_image: 'data:image/png;base64,fresh', captcha_id: 'fresh-id', expire_seconds: 120 } },
    }));
    await ok.refreshCaptcha();
    assert.equal(ok.elements['captcha-img'].src, 'data:image/png;base64,fresh');
    assert.equal(ok.elements['captcha-id'].value, 'fresh-id');
    assert.equal(ok.elements['captcha-img'].title, '120秒有效');
});

test('挑战未完成不提交，失败后更新图形验证码并清除一次性凭据', async () => {
    let resets = 0;
    const proofs = { token: '', reset() { resets++; this.token = ''; } };
    const requests = [];
    const h = createHarness(async (url, init) => {
        requests.push(url);
        if (url === '/api/admin/login') {
            const body = JSON.parse(init.body);
            assert.equal(body.challenge_token, 'site-proof');
            assert.equal(body.otp, '001234');
            return makeResp({ status: 401, ok: false, body: { code: 401, message: '请重新验证' } });
        }
        return makeResp({body: {code:200, message:'',data:{captcha_id:'second',captcha_image:'new'}}});
    }, {proofs});
    await h.submit();
    assert.equal(requests.length, 0);
    proofs.token = 'site-proof';
    await h.submit();
    assert.deepEqual(requests, ['/api/admin/login','/api/captcha']);
    assert.equal(resets,1);
    assert.equal(h.elements['login-otp'].value,'');
    assert.equal(h.elements['login-msg'].textContent,'请重新验证');
    assert.equal(h.storage.size,0);
    assert.equal(h.elements['captcha-id'].value,'second');
});

test('自适应登录仅在可信 428 后加载挑战，保留图形题且不自动重放凭据', async () => {
    for (const [status, code] of [[429,429],[403,403],[428,403],[403,428],[428,428]]) {
        const requests = [];
        const proofs = {token:'', reset() {}};
        const h = createHarness(async url => {
            requests.push(url);
            return makeResp({ status, body:{code, message:'响应'} });
        }, {proofs, adaptive:true});
        await h.submit();
        assert.deepEqual(h.navigations, []);
        assert.equal(h.storage.size, 0);
        if (status !== 428 || code !== 428) {
            assert.equal(h.scripts.length, 0);
            assert.equal(h.elements['login-challenge'].hidden, true);
            continue;
        }
        assert.equal(h.scripts.length, 1);
        assert.equal(h.scripts[0].src, 'https://challenges.cloudflare.com/turnstile/v0/api.js');
        assert.equal(h.elements['captcha-id'].value, 'old-id');
        assert.equal(h.elements.captcha.value, '1234');
        assert.equal(h.elements['login-otp'].value, '');
        await h.submit();
        assert.deepEqual(requests, ['/api/admin/login']);
        assert.equal(h.scripts.length, 1);
    }
});
