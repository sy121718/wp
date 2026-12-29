// 真实 Shadow DOM 里验证原生折叠、会话慢响应、中文输入法和 SSE 增量消息。
const test = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || '/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core');

test('客服面板仅展开时建会话，消息不重绘或覆盖后续草稿', async t => {
    const browser = await puppeteer.launch({
        executablePath: process.env.GOWP_CHROME || '/usr/bin/google-chrome',
        headless: true, args: ['--no-sandbox', '--disable-gpu']
    });
    t.after(() => browser.close());
    const page = await browser.newPage();
    await page.evaluate(() => {
        window.part = selector => document.querySelector('#gowp-livechat-host')?.shadowRoot.querySelector(selector);
        window.sessions = 0;
        window.sent = [];
        window.EventSource = class extends EventTarget {
            constructor() { super(); window.stream = this; }
        };
        const ok = data => Response.json({code: 200, message: '', data});
        window.fetch = async (url, request) => {
            if (url.startsWith('/api/site/chat/config?')) return ok({enabled: true});
            if (url === '/api/site/chat/sessions') {
                window.sessions++;
                return new Promise(resolve => {
                    window.connected = () => resolve(ok({sessionId: 'one', messages: [{id: 1, senderType: 'system', content: '你好'}]}));
                });
            }
            if (url === '/api/site/chat/sessions/one/messages') {
                const {content} = JSON.parse(request.body);
                window.sent.push(content);
                return ok({messages: [{id: 2, senderType: 'visitor', content}]});
            }
            throw new Error(url);
        };
    });
    await page.addScriptTag({path: path.join(__dirname, 'site-chat-widget.js')});
    await page.waitForFunction(() => window.part('summary'));
    assert.equal(await page.evaluate(() => window.sessions), 0);
    await page.evaluate(() => window.part('summary').click());
    await page.waitForFunction(() => window.sessions === 1 && window.part('textarea').matches(':focus'));
    await page.evaluate(() => {
        const input = window.part('textarea');
        input.value = '拼音';
        input.dispatchEvent(new KeyboardEvent('keydown', {key: 'Enter', isComposing: true}));
        input.value = '<b>你好</b>\n下一行';
        window.part('#lc-send').click();
        window.part('#lc-send').click();
        input.value = '下一条草稿';
        window.connected();
    });
    await page.waitForFunction(() => window.part('.lc-bubble'));
    assert.deepEqual(await page.evaluate(() => window.sent), ['<b>你好</b>\n下一行']);
    assert.equal(await page.evaluate(() => window.part('textarea').value), '下一条草稿');
    assert.equal(await page.evaluate(() => window.part('.lc-bubble').childElementCount), 0);
    assert.equal(await page.evaluate(() => {
        const first = window.part('.lc-bubble');
        for (const id of [2, 3]) window.stream.dispatchEvent(new MessageEvent('message', {
            data: JSON.stringify({id, senderType: 'agent', content: '答复'})
        }));
        return first === window.part('.lc-bubble') && window.part('#lc-msgs').childElementCount === 3;
    }), true);
    await page.evaluate(() => window.part('#lc-close').click());
    await page.waitForFunction(() => !window.part('details').open && window.part('summary').matches(':focus'));
    await page.keyboard.press('Enter');
    await page.waitForFunction(() => window.part('details').open && window.part('textarea').matches(':focus'));
    assert.equal(await page.evaluate(() => window.sessions), 1);
});
