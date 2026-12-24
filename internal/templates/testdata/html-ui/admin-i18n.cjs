const { test } = require('node:test');
const assert = require('node:assert/strict');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || require('node:path').join(require('node:os').homedir(), '.dsh/profiles/desktop/node_modules/puppeteer-core'));

// 不替换 fetch 或业务响应：完整页面与局部写回执均由生产 Controller / Jet 输出。
test('词条标准表单、精确语言编辑、单语言和多语言删除的真实闭环', async t => {
    const origin = process.env.GOWP_HTML_UI_BASE_URL;
    assert.ok(origin);
    const browser = await puppeteer.launch({ executablePath: process.env.GOWP_CHROME || '/usr/bin/google-chrome',
        headless: true, args: ['--no-sandbox', '--disable-gpu'] });
    try {
        for (const width of [1440, 768, 375]) {
            await t.test(`${width}px：失败保留、转义、drop、确认取消与删除`, async t => {
                const page = await browser.newPage();
                page.setDefaultTimeout(7000);
                await page.setViewport({ width, height: 900, hasTouch: true });
                const errors = [], writes = [], reads = [];
                t.after(async () => {
                    if (!page.isClosed()) {
                        t.diagnostic(JSON.stringify({ url: page.url(), errors, writes: writes.map(r => r.body.get('action')) }));
                        await page.close();
                    }
                });
                page.on('pageerror', error => errors.push(error.message));
                page.on('request', request => {
                    if (request.method() === 'POST' && request.url() === origin + '/api/i18n/save') {
                        writes.push({ body: new URLSearchParams(request.postData()), headers: request.headers() });
                    }
                    if (request.url().startsWith(origin + '/admin/i18n/edit?')) reads.push(request);
                });
                const cookies = process.env.GOWP_HTML_UI_COOKIE.split(';').map(part => {
                    const [name, ...value] = part.trim().split('=');
                    return { name, value: value.join('='), url: origin };
                });
                await page.setCookie(...cookies);
                await page.evaluateOnNewDocument(() => {
                    window.finals = 0;
                    document.addEventListener('wb:request-end', () => window.finals++);
                    document.addEventListener('write:success', event => {
                        sessionStorage.setItem('successes', String(Number(sessionStorage.getItem('successes') || 0) + 1));
                        if (event.target.id === 'i18n-bulk') {
                            sessionStorage.setItem('receipt', document.querySelector('#i18n-write-result').innerHTML);
                        }
                    });
                });
                const key = 'uiEntry' + width;
                const value = '  </textarea><script>window.i18nXSS=1</script>&\"\'\n下一行  ';
                const path = '/admin/i18n?' + new URLSearchParams({ keyword: key });
                const initial = await page.goto(origin + path, { waitUntil: 'load' });
                assert.equal(initial.status(), 200);
                const csrf = await page.$eval('meta[name="csrf-token"]', node => node.content);
                assert.ok(csrf);
                const form = 'form#i18n-form[method="post"][action="/api/i18n/save"]';
                async function click(selector) {
                    await page.evaluate(() => document.fonts.ready);
                    await page.$eval(selector, node => node.scrollIntoView({block:'center', inline:'center', behavior:'instant'}));
                    await page.waitForFunction(sel => {
                        const node = document.querySelector(sel);
                        if (!node || node.disabled) return false;
                        const r = node.getBoundingClientRect();
                        return node.contains(document.elementFromPoint(r.x + r.width/2, r.y + r.height/2));
                    }, {}, selector);
                    if (width === 375) await page.tap(selector);
                    else await page.click(selector);
                }
                async function navigate(selector, dest) {
                    const [response] = await Promise.all([page.waitForNavigation(), click(selector)]);
                    assert.equal(response.status(), 200);
                    assert.equal(new URL(page.url()).pathname, dest);
                }
                async function filteredList() {
                    const response = await page.goto(origin + path);
                    assert.equal(response.status(), 200);
                    assert.equal(await page.evaluate(() => window.i18nXSS), undefined);
                }
                async function fill(name, text) {
                    await page.$eval(`${form} [name="${name}"]`, (node, value) => {
                        node.value = value;
                        node.dispatchEvent(new Event('input', { bubbles: true }));
                    }, text);
                }
                const writeResponse = () => page.waitForResponse(r => r.url() === origin + '/api/i18n/save');
                async function save() {
                    const [result] = await Promise.all([writeResponse(), navigate(form + ' [type="submit"]', '/admin/i18n')]);
                    assert.equal(result.status(), 200);
                    assert.match(result.headers()['content-type'], /^text\/html/);
                    await filteredList();
                }
                async function edit() {
                    await navigate('a.row-title-link[href^="/admin/i18n/edit"]', '/admin/i18n/edit');
                    for (const name of ['key', 'lang', 'category', 'remark']) {
                        assert.equal(await page.$eval(form + ' [name="' + name + '"]', node => node.readOnly), true);
                    }
                }
                await navigate('a[href="/admin/i18n/new"]', '/admin/i18n/new');
                await fill('key', key);
                assert.deepEqual(await page.select(form + ' [name="lang"]', 'zh-CN'), ['zh-CN']);
                await fill('value', '   ');
                await fill('category', 'browser');
                await fill('remark', '备注<&\"\'');
                await page.focus(form + ' [name="value"]');
                const beforeSave = await page.evaluate(() => window.finals);
                await page.evaluate(selector => {
                    window.savedForm = document.querySelector(selector);
                    window.savedFocus = document.activeElement;
                    window.savedForm.requestSubmit();
                    window.savedForm.requestSubmit();
                }, form);
                await page.waitForFunction(n => window.finals > n, {}, beforeSave);
                assert.equal(writes.length, 1, '在途重复提交必须 drop');
                assert.equal(await page.evaluate(selector => window.savedForm === document.querySelector(selector), form), true);
                assert.equal(await page.evaluate(() => document.activeElement === window.savedFocus), true);
                assert.equal(await page.$eval(form + ' [name="value"]', node => node.value), '   ');
                assert.equal(await page.$eval(form + ' [type="submit"]', node => node.disabled), false);
                assert.ok(await page.$eval(form + ' [data-write-status] [data-ui-error]', node => node.textContent.trim()));
                assert.equal(await page.evaluate(() => sessionStorage.getItem('successes')), null);
                await fill('value', value);
                await save();
                assert.equal(await page.evaluate(() => window.i18nXSS), undefined);
                await edit();
                assert.equal(await page.$eval(form + ' [name="key"]', node => node.value), key);
                assert.equal(await page.$eval(form + ' [name="lang"]', node => node.value), 'zh-CN');
                assert.equal(await page.$eval(form + ' [name="value"]', node => node.value), value);
                assert.equal(await page.$eval(form + ' [name="remark"]', node => node.value), '备注<&\"\'');
                await fill('value', value + ' updated');
                await save();
                await edit();
                assert.equal(await page.$eval(form + ' [name="value"]', node => node.value), value + ' updated');
                assert.equal(await page.$eval(form + ' [name="category"]', node => node.value), 'browser');
                assert.equal(await page.$eval(form + ' [name="remark"]', node => node.value), '备注<&"\'');
                await navigate('.page-actions a[href="/admin/i18n"]', '/admin/i18n');
                await filteredList();
                const cell = lang => 'form[data-write="save"]:has([name="lang"][value="' + lang + '"])';
                const selection = lang => 'input[name="ids"][value="' + key + '|' + lang + '"]';
                const inline = cell('en-US');
                assert.equal(await page.$eval(inline + ' [name="value"]', n => n.value), '保留其它语言 en-US');
                await page.$eval(inline + ' [name="value"]', n => { n.value = 'updated inline'; });
                const [saved] = await Promise.all([writeResponse(), page.waitForNavigation(), click(inline + ' button')]);
                assert.equal(saved.status(), 200);
                assert.equal(page.url(), origin + path);
                assert.equal(await page.$eval(inline + ' [name="value"]', n => n.value), 'updated inline');
                assert.equal(writes.length, 4);
                assert.equal(writes[3].body.get('action'), 'update');
                assert.equal(writes[3].body.get('key'), key);
                assert.equal(writes[3].body.get('lang'), 'en-US');
                assert.deepEqual(writes[3].body.getAll('ids'), []);
                async function remove(langs) {
                    // 手机卡片视图没有表头，逐个点选语言。表格视图还要验证全选会排除缺译项。
                    if (langs.length > 1 && width !== 375) await click('[data-check-all]');
                    else for (const lang of langs) await click(selection(lang));
                    assert.equal(await page.$eval('[data-bulk-bar]', node => node.hidden), false);
                    assert.equal(await page.$eval('[data-bulk-count]', (n, count) => n.textContent.includes(String(count)), langs.length), true);
                    const button = '[data-bulk-bar] [type="submit"]';
                    const dialog = 'dialog.wb-confirm[open]';
                    const before = writes.length;
                    await click(button);
                    await page.waitForSelector(dialog);
                    assert.ok(await page.$eval(dialog + ' .wb-confirm-msg', node => node.textContent.trim()));
                    await click(dialog + ' .wb-confirm-cancel');
                    await page.waitForSelector(dialog, {hidden:true});
                    assert.equal(writes.length, before, '取消确认不得发请求');
                    await click(button);
                    await page.waitForSelector(dialog);
                    const [result] = await Promise.all([writeResponse(), page.waitForNavigation(), click(dialog + ' .wb-confirm-ok')]);
                    assert.equal(result.status(), 200);
                    assert.match(result.headers()['content-type'], /^text\/html/);
                    const receipt = await page.evaluate(() => sessionStorage.getItem('receipt'));
                    assert.match(receipt, /<p role="status">[^<]+<\/p>/);
                    assert.doesNotMatch(receipt, /：2/);
                    assert.equal(writes.length, before + 1);
                    const body = writes[before].body;
                    assert.equal(body.get('action'), 'bulkDelete');
                    assert.deepEqual(body.getAll('ids').sort(), langs.map(lang => key + '|' + lang).sort());
                    assert.equal(body.has('value'), false);
                }
                await remove(['zh-CN']);
                assert.equal(await page.$eval(cell('zh-CN') + ' [name="action"]', node => node.value), 'create');
                assert.equal(await page.$eval(inline + ' [name="value"]', node => node.value), 'updated inline');
                assert.equal(await page.$eval(cell('ja-JP') + ' [name="value"]', node => node.value), '保留其它语言 ja-JP');
                assert.equal(await page.$(selection('zh-CN')), null, '缺译项不能再参与删除');
                await remove(['en-US', 'ja-JP']);
                assert.equal(await page.$$eval('tbody [name="ids"]', nodes => nodes.length), 0);
                assert.equal(reads.length, 2);
                for (const request of writes) {
                    assert.ok(request.headers['x-csrf-token'] === csrf, '标准写请求必须携带页面 CSRF');
                    assert.match(request.headers['content-type'], /^application\/x-www-form-urlencoded/);
                }
                for (const request of reads) {
                    assert.equal(new URL(request.url()).searchParams.get('key'), key);
                    assert.equal(new URL(request.url()).searchParams.get('lang'), 'zh-CN');
                    assert.equal(request.headers()['x-csrf-token'], undefined);
                }
                assert.equal(await page.evaluate(() => sessionStorage.getItem('successes')), '5');
                assert.equal(await page.evaluate(() => window.i18nXSS), undefined);
                assert.deepEqual(errors, []);
                await page.close();
            });
        }
    } finally { await browser.close(); }
});
