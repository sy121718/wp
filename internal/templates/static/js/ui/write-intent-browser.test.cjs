const { test } = require('node:test');
const assert = require('node:assert/strict');
const http = require('node:http');
const path = require('node:path');
const fs = require('node:fs');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || path.join(require('node:os').homedir(), '.dsh/profiles/desktop/node_modules/puppeteer-core'));

test('后台同源页面共用提交意图，浏览器持久化不包含表单或用户明文', async t => {
    const script = fs.readFileSync(path.join(__dirname, 'admin-ui.bundle.min.js'));
    const posts = [];
    const server = http.createServer(async (req, res) => {
        if (req.url === '/app.js') {
            res.writeHead(200, {'Content-Type':'text/javascript'});
            return res.end(script);
        }
        if (req.method === 'GET') {
            res.writeHead(200, {'Content-Type':'text/html; charset=utf-8'});
            return res.end(`<!doctype html><meta name="write-actor" content="test-owner">
              <meta name="csrf-token" content="csrf"><form method="post" data-write action="/save"
                data-write-target="result" data-write-swap="innerHTML" data-write-feedback="inline">
                <input name="projectId" value="project-A"><input name="siteId" value="site-A">
                <input name="title" value="private-value"><input type="hidden" name="csrf_token" value="${Math.random()}">
                <input name="tag" value="a"><input name="tag" value="b">
                <div data-write-result></div><p data-write-status hidden></p>
                <button type="submit">保存</button></form><script src="/app.js"></script>`);
        }
        let body = '';
        for await (const chunk of req) body += chunk;
        const key = req.headers['idempotency-key'];
        const count = posts.filter(p => p.url === req.url).length;
        posts.push({url:req.url, key, body});
        if (req.url === '/invalid-html' && !count) {
            res.writeHead(422, {'Content-Type':'text/html','Idempotency-Status':'rejected'});
            return res.end('<p>未声明错误片段</p>');
        }
        if (req.url === '/invalid-success' && !count) {
            res.writeHead(200, {'Content-Type':'application/json','X-UI-Action':'1','Idempotency-Status':'accepted'});
            return res.end(JSON.stringify({code:422, message:'状态不一致'}));
        }
        if (req.url === '/invalid' && !count) {
            res.writeHead(422, {'Content-Type':'application/json','X-UI-Action':'1','Idempotency-Status':'rejected'});
            return res.end(JSON.stringify({code:200, message:'状态不一致'}));
        }
        if (req.url === '/auth' && !count) {
            res.writeHead(403, {'Content-Type':'application/json','X-UI-Action':'1'});
            return res.end(JSON.stringify({code:403, message:'操作被拒绝'}));
        }
        if (req.url === '/timeout' && !count) await new Promise(resolve => setTimeout(resolve, 600));
        if (req.url === '/concurrent') await new Promise(resolve => setTimeout(resolve, 200));
        if (req.url === '/lost' && !count) {
            res.writeHead(200, {'Content-Length':'500','Content-Type':'application/json','X-UI-Action':'1','Idempotency-Status':'accepted'});
            res.write('{');
            setTimeout(() => req.socket.destroy(), 30);
            return;
        }
        const status = ['/pending','/conflict','/unavailable','/completed','/rejected'].includes(req.url)
            ? req.url.slice(1) : 'accepted';
        const code = status === 'accepted' ? 200 : status === 'rejected' ? 422 : 409;
        res.writeHead(code, {'Content-Type':'application/json','X-UI-Action':'1','Idempotency-Status':status,
            'Idempotency-Replayed': count ? 'true' : 'false'});
        res.end(JSON.stringify({code, message:code === 200 ? '已保存' : '已拒绝'}));
    });
    await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
    const origin = 'http://127.0.0.1:' + server.address().port;
    const browser = await puppeteer.launch({executablePath:process.env.GOWP_CHROME || '/usr/bin/google-chrome', headless:true, args:['--no-sandbox']});
    const pages = await Promise.all([browser.newPage(), browser.newPage()]);
    const [first, second] = pages;
    async function load(page, action, actor='test-owner') {
        await page.goto(origin + '/form');
        await page.evaluate((action, actor) => {
            document.forms[0].action = action;
            document.querySelector('meta[name=write-actor]').content = actor;
            window.successes = 0;
            document.addEventListener('write:success', () => window.successes++);
        }, action, actor);
    }
    async function submit(page) {
        return page.evaluate(() => new Promise((resolve, reject) => {
            setTimeout(() => reject(new Error("提交未收尾")), 3000);
            document.addEventListener('wb:request-end', () => resolve({
                successes:window.successes, text:document.querySelector('[data-write-status]').textContent,
                title:document.querySelector('[name=title]').value
            }), {once:true});
            document.querySelector('button[type=submit]').click();
        }));
    }
    async function release(page) {
        await page.bringToFront();
        await page.click('[data-write-status] button');
    }
    const keys = url => posts.filter(p => p.url === url).map(p => p.key);
    try {
        await t.test('两个标签同时提交共享 UUID，明确完成后另页必须显式发起新操作', async () => {
            await Promise.all(pages.map(p => load(p, '/concurrent')));
            const results = await Promise.all(pages.map(submit));
            assert.match(keys('/concurrent')[0], /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/);
            assert.equal(new Set(keys('/concurrent')).size, 1);
            assert.equal(results[0].successes + results[1].successes, 2);
            await load(second, '/concurrent');
            const repeated = await submit(second);
            assert.equal(repeated.successes, 0);
            assert.match(repeated.text, /开始新操作/);
            assert.equal(keys('/concurrent').length, 2);
            await release(second);
            assert.equal(keys('/concurrent').length, 2);
            assert.equal((await submit(second)).successes, 1);
            assert.notEqual(keys('/concurrent')[2], keys('/concurrent')[0]);
            assert.equal((await submit(second)).successes, 2);
            assert.notEqual(keys('/concurrent')[3], keys('/concurrent')[2]);
        });
        await t.test('已写入后丢失回执，刷新并轮换令牌，再提交仍复用原键', async () => {
            await load(first, '/lost');
            const lost = await submit(first);
            assert.match(lost.text, /无法确认/);
            assert.equal(lost.title, 'private-value');
            await submit(first);
            assert.equal(keys('/lost').length, 1);
            await load(first, '/lost');
            assert.equal((await submit(first)).successes, 1);
            assert.equal(keys('/lost')[0], keys('/lost')[1]);
            assert.equal(keys('/lost').length, 2);
            assert.notEqual(...posts.filter(p => p.url === '/lost').map(p => p.body));
        });
        await t.test('超时中止后另一页同键重试，旧页不触发成功动作', async () => {
            await load(first, '/timeout');
            await first.evaluate(() => {
                const schedule = window.setTimeout;
                window.setTimeout = (fn, ms, ...args) => schedule(fn, ms === 30000 ? 200 : ms, ...args);
            });
            assert.match((await submit(first)).text, /无法确认/);
            assert.equal(keys('/timeout').length, 1);
            await load(second, '/timeout');
            assert.equal((await submit(second)).successes, 1);
            assert.equal(keys('/timeout')[0], keys('/timeout')[1]);
            await new Promise(resolve => setTimeout(resolve, 600));
            assert.equal(await first.evaluate(() => window.successes), 0);
        });
        await t.test('未确认与存储不可用仅同键重试，冲突与已完成片段不会记成成功', async () => {
            for (const action of ['/pending', '/unavailable', '/conflict', '/completed']) {
                await load(first, action);
                const r = await submit(first);
                assert.equal(r.successes, 0);
                assert.match(r.text, /核实/);
                await release(first);
                await submit(first);
                assert.equal(keys(action)[0] === keys(action)[1], ['/pending','/unavailable'].includes(action));
            }
        });
        await t.test('同一请求按账号、工程、站点和重复字段顺序隔离，轮换 CSRF 不换键', async () => {
            for (const change of ['none','reorder','projectId','siteId','tag','actor']) {
                await load(first, '/pending', change === 'actor' ? 'other-user' : 'test-owner');
                await first.evaluate(change => {
                    const form = document.forms[0];
                    if (change === 'reorder') form.append(form.querySelector('[name=projectId]'));
                    if (change === 'tag') form.append(form.querySelector('[name=tag]'));
                    if (change.endsWith('Id')) form.elements[change].value = 'B';
                }, change);
                await submit(first);
            }
            const values = keys('/pending').slice(-6);
            assert.equal(values[0], values[1]);
            assert.equal(new Set(values).size, 5);
        });
        await t.test('未进台账的权限拒绝不会丢弃原标识', async () => {
            await load(first, '/auth');
            assert.match((await submit(first)).text, /操作被拒绝/);
            await load(second, '/auth');
            assert.equal((await submit(second)).successes, 1);
            assert.equal(keys('/auth')[0], keys('/auth')[1]);
        });
        await t.test('JSON 依实际编码，文件按内容区分且不受 multipart 边界影响', async () => {
            for (const type of ['json','file']) {
                for (const content of ['a','a','b']) {
                    await load(first, '/pending');
                    await first.evaluate((type, content) => {
                        const form = document.forms[0];
                        if (type === 'json') {
                            form.dataset.writeBuilder = 'probe';
                            WBUI.writeBase.registerPayloadBuilder('probe', () => ({projectId:'project-A', content}));
                        } else {
                            const input = document.createElement('input');
                            input.type = 'file';
                            input.name = 'image';
                            const transfer = new DataTransfer();
                            transfer.items.add(new File([content], 'same.png', {type:'image/png'}));
                            input.files = transfer.files;
                            form.enctype = 'multipart/form-data';
                            form.append(input);
                        }
                    }, type, content);
                    await submit(first);
                }
                const [a,b,c] = keys('/pending').slice(-3);
                assert.equal(a,b);
                assert.notEqual(a,c);
            }
        });
        await t.test('旧页迟到的终态不能覆盖新意图，24 小时外未确认不自动换键', async () => {
            await load(first, '/stale');
            const state = await first.evaluate(async () => {
                const args = ['test-owner','/stale',new URLSearchParams({title:'v'})];
                const make = owner => WBUI.writeIntent(owner,...args);
                const a = document.createElement('form');
                const b = document.createElement('form');
                const old = await make(a);
                const late = await make(b);
                await old.finish(true);
                old.startNew();
                const recent = await make(a);
                await late.finish(false);
                const other = await make(b);
                const realNow = Date.now;
                try {
                    Date.now = () => realNow() + 24 * 3600 * 1000 + 1;
                    const expired = await make(b);
                    return [old.key, late.key, recent.key, other.key, expired.key, expired.blocked];
                } finally { Date.now = realNow; }
            });
            assert.equal(state[0],state[1]);
            assert.notEqual(state[0],state[2]);
            assert.equal(state[2],state[3]);
            assert.equal(state[3],state[4]);
            assert.equal(state[5],'expired');
        });
        await t.test('状态头与正文不一致时另页只允许同键复核', async () => {
            for (const action of ['/invalid', '/invalid-html', '/invalid-success']) {
                await load(first, action);
                const invalid = await submit(first);
                assert.equal(invalid.successes, 0);
                assert.match(invalid.text, /无法确认/);
                await load(second, action);
                assert.equal((await submit(second)).successes, 1);
                assert.equal(keys(action)[0], keys(action)[1]);
            }
        });
        await t.test('明确拒绝后允许纠正，存储不可用时停止发送', async () => {
            await load(first, '/rejected');
            assert.match((await submit(first)).text, /已拒绝/);
            await submit(first);
            assert.notEqual(keys('/rejected')[0], keys('/rejected')[1]);
            await load(first, '/blocked');
            await first.evaluate(() => Object.defineProperty(window, 'indexedDB', {get(){throw new Error('disabled');}}));
            assert.match((await submit(first)).text, /浏览器存储/);
            assert.equal(keys('/blocked').length, 0);
        });
        await t.test('非安全 HTTP 必须先确认降级，取消不发送，同表单重试不换键', async () => {
            const page = await browser.newPage();
            try {
                await page.setRequestInterception(true);
                page.on('request', req => req.respond({contentType:'text/html', body:'<!doctype html><meta name="write-actor" content="user"><meta name="csrf-token" content="csrf"><form action="/pending" method="post" data-write data-write-target="result" data-write-swap="innerHTML"><input name="title" value="private-value"><div data-write-result></div><p data-write-status hidden></p><button type="submit">保存</button></form>'}));
                await page.goto('http://demo.test/form');
                await page.addScriptTag({content:script.toString()});
                await page.evaluate(() => {
                    window.successes = 0;
                    window.keys = [];
                    window.alerts = [];
                    WBUI.confirm = (msg, ok, opts) => {
                        alerts.push(msg);
                        if (alerts.length === 1) opts.onCancel();
                        else ok();
                    };
                    window.fetch = async (_, init) => {
                        keys.push(init.headers['Idempotency-Key']);
                        return new Response('', {status:409, headers:{'Idempotency-Status':'pending'}});
                    };
                });
                assert.equal(await page.evaluate(() => isSecureContext), false);
                await submit(page);
                assert.equal(await page.evaluate(() => keys.length),0);
                await submit(page);
                await release(page);
                await submit(page);
                const result = await page.evaluate(() => ({keys, alerts}));
                assert.equal(result.alerts.length,2);
                assert.match(result.alerts[0],/跨页面/);
                assert.equal(result.keys.length,2);
                assert.ok(result.keys[0]);
                assert.equal(result.keys[0], result.keys[1]);
            } finally { await page.close(); }
        });
        await t.test('存储只保留摘要、随机键和时间', async () => {
            const rows = await second.evaluate(() => new Promise((resolve, reject) => {
                const open = indexedDB.open('gowp-write-intents');
                open.onerror = () => reject(open.error);
                open.onsuccess = () => {
                    const db = open.result;
                    const store = db.transaction('requests').objectStore('requests');
                    const all = store.getAll();
                    const ids = store.getAllKeys();
                    store.transaction.oncomplete = () => { db.close(); resolve([ids.result, all.result]); };
                };
            }));
            assert.ok(rows[0].length > 0);
            assert.ok(rows[0].every(id => /^[a-f0-9]{64}$/.test(id)));
            assert.doesNotMatch(JSON.stringify(rows), /test-owner|private-value|project-A|site-A|csrf|pending/);
        });
    } finally {
        await browser.close();
        await new Promise(resolve => server.close(resolve));
    }
});
