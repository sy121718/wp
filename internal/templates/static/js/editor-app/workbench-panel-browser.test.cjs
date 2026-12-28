// Run with: node --test internal/templates/static/js/editor-app/workbench-panel-browser.test.cjs
//
// 工作台三块业务面板的浏览器契约：取数与保存都走共享写基座，
// 客户端只提供请求对象。这里用真实 Chrome 跑真实编辑器模块与基座，不替换 fetch，
// 覆盖六种真实结局：成功、业务失败保留输入、非 HTML、整页响应、重定向、网络失败，
// 以及「新请求先返回、旧请求后返回」的迟到覆盖。
const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const http = require('node:http');
const path = require('node:path');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || path.join(require('node:os').homedir(), '.dsh/profiles/desktop/node_modules/puppeteer-core'));

const ROOT = path.resolve(__dirname, '../../../../..');
const UI_SRC = path.join(__dirname, '../ui');
const APP_SRC = __dirname;

// 与 workbench/layout.html 同形的三块面板外壳（少了它，测的就不是生产形状）。
const PANEL_HTML = `
<meta name="csrf-token" content="panel-token">
<script type="application/json" id="wb-meta">{"entityType":"page","projectId":"project-1","themeId":"theme-1","themeSettings":{"colors":{"primary":"#111"},"headerBlockId":"blk-h"},"draftPath":"/about"}</script>
<section data-write-host id="wb-settings-body">
  <p class="form-hint" data-write-status role="status" hidden></p>
  <form id="wb-settings-form" data-write method="post" novalidate action="/workbench/settings"
        data-write-target="#wb-settings-content"
        data-write-swap="morph" data-write-sync="replace" data-write-builder="workbench-settings"></form>
  <div id="wb-settings-content"><p data-panel>original settings</p></div>
  <form id="wb-settings-password-form" data-write method="post" novalidate action="/workbench/settings"
        data-write-target="#wb-settings-content" data-write-swap="morph" data-write-sync="replace"
        data-write-builder="workbench-settings"></form>
  <form id="wb-seo-form" data-write method="post" novalidate action="/workbench/seo-score-panel"
        data-write-target="#wb-seo-score"
        data-write-swap="morph" data-write-sync="replace" data-write-builder="workbench-seo"></form>
</section>
<section data-write-host id="wb-global-body">
  <p class="form-hint" data-write-status role="status" hidden></p>
  <form id="wb-global-load" data-write method="post" novalidate action="/workbench/global"
        data-write-target="#wb-global-content"
        data-write-swap="morph" data-write-sync="replace" data-write-builder="workbench-global"></form>
  <div id="wb-global-content"></div>
</section>
<section data-write-host>
  <p data-write-status hidden></p>
  <button type="button" id="wb-diagnostics-run">重新检查</button>
  <form id="wb-diagnostics-form" data-write method="post" novalidate action="/workbench/diagnostics"
        data-write-target="#wb-diagnostics-body" data-write-swap="morph" data-write-sync="replace"
        data-write-builder="workbench-diagnostics"></form>
  <div id="wb-diagnostics-body"></div>
</section>`;

function startServer() {
    const editor = path.join(ROOT, 'pkg/builder/editor/assets/js/editor');
    const scripts = new Map([
        ['/editor-app/methods/app-panels.js', path.join(APP_SRC, 'methods/app-panels.js')],
        ['/editor-app/panel-requests.js', path.join(APP_SRC, 'panel-requests.js')],
        ...['core.js','catalog.js','i18n.js'].map(file => ['/editor/' + file, path.join(editor, file)]),
    ]);
    const received = [];
    const server = http.createServer(async (req, res) => {
        let body = '';
        for await (const chunk of req) body += chunk;
        const url = new URL(req.url, 'http://localhost');
        if (scripts.has(url.pathname)) {
            res.setHeader('Content-Type','text/javascript');
            res.end(fs.readFileSync(scripts.get(url.pathname)));
            return;
        }
        received.push({ path: url.pathname, body, headers: req.headers });
        if (url.pathname === '/') {
            res.setHeader('Content-Type', 'text/html');
            res.end('<html><body></body></html>');
            return;
        }
        if (url.pathname === '/network') { req.socket.destroy(); return; }
        if (url.pathname === '/redirect') { res.writeHead(302, { Location: '/forbidden' }); res.end(); return; }
        const delay = Number(url.searchParams.get('delay')) || 0;
        if (delay) await new Promise((r) => setTimeout(r, delay));
        const mode = url.searchParams.get('mode') || '';
        if (mode === 'json') {
            res.setHeader('Content-Type', 'application/json');
            res.end('{"code":200}');
            return;
        }
        if (mode === 'fullpage') {
            res.setHeader('Content-Type', 'text/html');
            res.end('<!DOCTYPE html><html><body><p>full</p></body></html>');
            return;
        }
        if (mode === 'fail') {
            res.statusCode = 422;
            res.setHeader('Content-Type', 'text/html; charset=utf-8');
            res.end('<div role="alert" data-ui-error><p>字段不合法</p></div>');
            return;
        }
        res.setHeader('Content-Type', 'text/html; charset=utf-8');
        res.setHeader('X-CSRF-Token', 'rotated');
        // 成功片段：设置面板带回一个可观测标记；全局保存回共享成功提示。
        if (url.pathname === '/admin/themes/settings/save') {
            res.end('<p role="status" data-saved>主题已保存</p>');
            return;
        }
        if (url.pathname === '/workbench/global') {
            res.end(`
    <form id="wb-global-save" data-write data-write-snapshot method="post" novalidate action="/admin/themes/settings/save"
          data-write-target="#wb-global-save-result" data-write-swap="innerHTML"
          data-msg-failed="save failed">
      <input type="hidden" name="id" value="theme-1">
      <input type="hidden" name="headerBlockId" value="blk-h">
      <input type="hidden" name="colors.primary" data-wb-theme-path="colors.primary" value="#222">
      <div role="status" aria-live="polite" id="wb-global-save-result"></div>
      <button type="submit" id="wb-global-save-btn" data-wb-global-save>save</button>
    </form>`);
            return;
        }
        if (url.pathname === '/workbench/diagnostics') {
            res.end('<button data-wb-node="node-1">定位</button>');
            return;
        }
        if (mode === 'access') {
            const hash = JSON.parse(body).accessPassword ? '<input type="hidden" data-wb-setting="settings.access.passwordHash" data-wb-apply value="hash-only">' : '';
            res.end('<input name="wb-access-password" type="password" form="wb-settings-password-form"><button data-wb-access-set>设置</button><div id="wb-seo-score"></div>' + hash);
            return;
        }
        if (url.pathname === '/workbench/seo-score-panel') {
            res.end('<span data-score>90</span>');
            return;
        }
        const tag = url.searchParams.get('tag') || 'fresh';
        res.end('<p data-panel data-tag="' + tag + '">' + tag + '</p><div id="wb-seo-score"></div>');
    });
    return new Promise((resolve) => {
        server.listen(0, '127.0.0.1', () => resolve({ server, received, origin: `http://127.0.0.1:${server.address().port}` }));
    });
}

async function setup(browser, origin, opts = {}) {
    const page = await browser.newPage();
    await page.setViewport({ width: opts.width || 1440, height: 900 });
    await page.goto(origin);
    await page.setContent(PANEL_HTML);
    await page.evaluate(() => {
        window.successes = 0;
        document.addEventListener('write:success', () => window.successes++);
    });
    await page.addScriptTag({ path: path.join(UI_SRC, '../../vendor/idiomorph/idiomorph.min.js') });
    await page.addScriptTag({ path: path.join(UI_SRC, 'admin-ui.bundle.min.js') });
    await page.evaluate(async () => {
        const { morphHTML, meta } = await import('/editor/core.js');
        window.WBUI.morphHTML = morphHTML;
        await import('/editor-app/panel-requests.js');
        const { appPanelMethods } = await import('/editor-app/methods/app-panels.js');
        window.__wb = {
            ...appPanelMethods, meta, doc: { settings: { seo: { title: 'T' }, access: {} }, root: [] },
            snapshot() {}, setNotice() {}, refreshCanvas() {}, select(id) { this.selected = id; },
        };
    });
    assert.equal(await page.evaluate(() => typeof window.htmx), 'undefined');
    return page;
}

async function loadSettings(page) {
    await page.evaluate(() => window.__wb.renderSettingsPanel());
}

async function settle(page, count = 1) {
    await page.waitForFunction((n) => window.successes >= n, { timeout: 4000 }, count);
}

function state(page) {
    return page.evaluate(() => {
        const status = document.querySelector('#wb-settings-body [data-write-status]');
        const content = document.querySelector('#wb-settings-content');
        return {
            tag: content?.querySelector('[data-panel]')?.getAttribute('data-tag') || '',
            text: content?.textContent?.trim() || '',
            statusText: status?.textContent || '',
            statusHidden: status ? status.hidden : null,
            successes: window.successes,
        };
    });
}

test('工作台面板走共享写基座', async (t) => {
    const { server, received, origin } = await startServer();
    const browser = await puppeteer.launch({
        executablePath: process.env.GOWP_CHROME || '/usr/bin/google-chrome', headless: true,
        args: ['--no-sandbox', '--disable-gpu'],
    });
    try {
        await t.test('成功：JSON 请求对象 + CSRF 头，HTML 片段换进目标', async () => {
            for (const width of [1440, 768, 375]) {
                const page = await setup(browser, origin, { width });
                await loadSettings(page);
                await settle(page, 2);
                const sent = received.filter((r) => r.path === '/workbench/settings').at(-1);
                assert.equal(sent.headers['x-csrf-token'], 'panel-token', `宽度 ${width}`);
                assert.match(sent.headers['content-type'], /^application\/json/);
                const body = JSON.parse(sent.body);
                assert.deepEqual(Object.keys(body).sort(), ['accessPassword', 'document', 'entityType', 'projectId', 'themeId']);
                assert.equal(body.themeId, 'theme-1');
                assert.equal(body.entityType, 'page');
                assert.equal(body.projectId, 'project-1');
                assert.equal(body.accessPassword, '', '普通加载不应提交密码');
                assert.equal(body.document.settings.seo.title, 'T');
                const s = await state(page);
                assert.equal(s.tag, 'fresh');
                assert.equal(s.successes, 2);
                assert.equal(s.statusHidden, true);
                assert.equal(await page.$eval('#wb-seo-score [data-score]', el => el.textContent), '90');
                await page.close();
            }
        });

        await t.test('业务失败：错误进声明区，正在编辑的面板不被替换', async () => {
            const page = await setup(browser, origin);
            await loadSettings(page);
            await settle(page, 2);
            const s = await state(page);
            assert.equal(s.successes, 2);
            await page.evaluate(() => {
                document.querySelector('#wb-settings-form').setAttribute('action', '/workbench/settings?mode=fail');
            });
            await loadSettings(page);
            await new Promise((r) => setTimeout(r, 400));
            const after = await state(page);
            assert.equal(after.text, s.text, '失败不能替换已渲染的面板内容');
            assert.equal(after.statusHidden, false, '失败必须写进声明的状态行');
            assert.equal(after.successes, 2, '失败不得触发成功动作');
            await page.close();
        });

        await t.test('非 HTML 与整页响应都不算成功片段', async () => {
            for (const mode of ['json', 'fullpage']) {
                const page = await setup(browser, origin);
                await page.evaluate((m) => {
                    document.querySelector('#wb-settings-form').setAttribute('action', '/workbench/settings?mode=' + m);
                }, mode);
                await loadSettings(page);
                await new Promise((r) => setTimeout(r, 400));
                const s = await state(page);
                assert.equal(s.text, 'original settings', `${mode} 不得替换目标`);
                assert.equal(s.successes, 0, `${mode} 不得触发成功动作`);
                assert.equal(s.statusHidden, false, `${mode} 必须写失败状态`);
                await page.close();
            }
        });

        await t.test('重定向与网络失败：失败受控，不导航', async () => {
            for (const target of ['/redirect', '/network']) {
                const page = await setup(browser, origin);
                await page.evaluate((t) => {
                    document.querySelector('#wb-settings-form').setAttribute('action', t);
                }, target);
                await loadSettings(page);
                await new Promise((r) => setTimeout(r, 500));
                const s = await state(page);
                assert.equal(s.successes, 0, `${target} 不得成功`);
                assert.equal(s.text, 'original settings', `${target} 不得替换目标`);
                assert.equal(await page.evaluate(() => location.pathname), '/', `${target} 不得导航`);
                await page.close();
            }
        });

        await t.test('迟到响应：新请求先返回，旧请求后返回不覆盖', async () => {
            const page = await setup(browser, origin);
            // 先用慢请求（1.2s）触发一次，再用快请求覆盖同一表单。
            await page.evaluate(() => {
                const form = document.querySelector('#wb-settings-form');
                form.setAttribute('action', '/workbench/settings?tag=old&delay=1200');
            });
            await loadSettings(page);
            await new Promise((r) => setTimeout(r, 60));
            await page.evaluate(() => {
                const form = document.querySelector('#wb-settings-form');
                form.setAttribute('action', '/workbench/settings?tag=new');
            });
            await loadSettings(page);
            await new Promise((r) => setTimeout(r, 1800));
            const s = await state(page);
            assert.equal(s.tag, 'new', '旧响应不得覆盖新面板');
            await page.close();
        });

        await t.test('专用密码提交失败保留明文，成功仅回填哈希，常规刷新不携带明文', async () => {
            const page = await setup(browser, origin);
            const password = '[name=wb-access-password]';
            await page.evaluate(() => {
                document.querySelector('#wb-settings-form').action = '/workbench/settings?mode=access';
                document.querySelector('#wb-settings-password-form').action = '/workbench/settings?mode=fail';
            });
            await loadSettings(page);
            await settle(page, 2);
            await page.type(password, 'test-secret');
            await loadSettings(page);
            await settle(page, 4);
            const last = path => received.filter(r => r.path === path).at(-1).body;
            assert.equal(JSON.parse(last('/workbench/settings')).accessPassword, '');
            assert.ok(!last('/workbench/seo-score-panel').includes('test-secret'));
            await page.click('[data-wb-access-set]');
            await page.waitForSelector('#wb-settings-body [data-write-status]:not([hidden])');
            assert.equal(JSON.parse(last('/workbench/settings')).accessPassword, 'test-secret');
            assert.equal(await page.$eval(password, input => input.value), 'test-secret');
            assert.equal(await page.$$eval(password, inputs => inputs.length), 1);
            await page.$eval('#wb-settings-password-form', form => { form.action = '/workbench/settings?mode=access'; });
            await page.click('[data-wb-access-set]');
            await settle(page, 5);
            assert.equal(await page.$eval(password, input => input.value), '');
            const doc = await page.evaluate(() => window.__wb.doc);
            assert.equal(doc.settings.access.passwordHash, 'hash-only');
            assert.ok(!JSON.stringify(doc).includes('test-secret'));
            await page.close();
        });

        await t.test('重新检查提交当前文档，结果能跳到对应节点', async () => {
            const page = await setup(browser, origin);
            await page.evaluate(() => window.__wb.renderDiagnosticsPanel());
            await settle(page);
            await page.evaluate(() => { window.__wb.doc.settings.seo.title = 'updated'; });
            await page.click('#wb-diagnostics-run');
            await settle(page, 2);
            const sent = received.filter(r => r.path === '/workbench/diagnostics');
            assert.equal(sent.length, 2);
            assert.equal(JSON.parse(sent[1].body).document.settings.seo.title, 'updated');
            await page.click('[data-wb-node]');
            assert.equal(await page.evaluate(() => window.__wb.selected), 'node-1');
            await page.close();
        });

        await t.test('全局主题保存：标准表单编码 + 隐藏绑定事实，成功才合回状态', async () => {
            const page = await setup(browser, origin);
            await page.evaluate(() => window.__wb.renderGlobalPanel());
            await settle(page);
            assert.equal(await page.evaluate(() => window.__wb.meta.themeSettings.colors.primary), '#111');
            await page.click('#wb-global-save-btn');
            await settle(page, 2);
            const sent = received.filter((r) => r.path === '/admin/themes/settings/save').at(-1);
            assert.match(sent.headers['content-type'], /^application\/x-www-form-urlencoded/);
            const values = new URLSearchParams(sent.body);
            assert.equal(values.get('id'), 'theme-1');
            assert.equal(values.get('headerBlockId'), 'blk-h', '面板不渲染的绑定事实必须原样带回');
            assert.equal(values.get('colors.primary'), '#222');
            assert.equal(await page.evaluate(() => window.__wb.meta.themeSettings.colors.primary), '#222');
            assert.equal(await page.evaluate(() => window.__wb.doc.settings.theme.colors.primary), '#222');
            const s = await page.evaluate(() => ({
                result: document.querySelector('#wb-global-save-result')?.textContent || '',
                successes: window.successes,
                btnDisabled: document.querySelector('#wb-global-save-btn')?.disabled,
            }));
            assert.match(s.result, /主题已保存/, '成功回执必须换进结果区');
            assert.equal(s.successes, 2);
            assert.equal(s.btnDisabled, false, '成功收尾必须恢复按钮');
            await page.close();
        });
    } finally {
        await browser.close();
        await new Promise((r) => server.close(r));
    }
});
