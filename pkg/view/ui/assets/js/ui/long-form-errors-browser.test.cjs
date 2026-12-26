const test = require('node:test');
const assert = require('node:assert/strict');
const http = require('node:http');
const fs = require('node:fs');
const path = require('node:path');

const chromePath = process.env.GOWP_CHROME || '/usr/bin/google-chrome';
const puppeteerModule = process.env.GOWP_PUPPETEER_MODULE || '/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core';
const puppeteer = require(puppeteerModule);

const repoRoot = path.resolve(__dirname, '../../../../../..');
const bundleJs = fs.readFileSync(path.join(repoRoot, 'internal/templates/static/js/ui/admin-ui.bundle.min.js'), 'utf8');
const orderLinesJs = fs.readFileSync(path.join(repoRoot, 'internal/templates/static/js/ui/order_lines.js'), 'utf8');
const uiCss = fs.readFileSync(path.join(repoRoot, 'pkg/view/ui/assets/css/ui.min.css'), 'utf8');
const themeCss = fs.readFileSync(path.join(repoRoot, 'pkg/view/ui/assets/css/theme.min.css'), 'utf8');

function pageHtml() {
    return `<!doctype html><html><head><meta charset="utf-8"><style>${themeCss}\n${uiCss}</style></head>
<body>
<form id="long-form" data-write data-dirty-guard method="post" action="/save" data-write-target="result" data-write-swap="innerHTML">
  <div data-write-result role="status"></div>
  <p class="form-hint" data-write-status role="status" hidden></p>
  <input type="hidden" name="csrf_token" value="tok">
  <details id="seo-fold">
    <summary>SEO</summary>
    <div class="form-field"><label for="seo-title">SEO 标题</label><input id="seo-title" name="seoTitle" type="text"></div>
  </details>
  <div data-tabs>
    <div role="tablist">
      <button type="button" role="tab" id="tab-a" aria-selected="true" aria-controls="panel-a">基础</button>
      <button type="button" role="tab" id="tab-b" aria-selected="false" aria-controls="panel-b" tabindex="-1">高级</button>
    </div>
    <div role="tabpanel" id="panel-a" aria-labelledby="tab-a">
      <div class="form-field"><label for="title-in">商品标题</label><input id="title-in" name="title" type="text"></div>
    </div>
    <div role="tabpanel" id="panel-b" aria-labelledby="tab-b" hidden>
      <div class="form-field"><label for="sku-in">SKU</label><input id="sku-in" name="sku" type="text"></div>
    </div>
  </div>
  <details id="authz-fold" data-authz-hidden>
    <summary>受限区</summary>
    <div class="form-field"><label for="secret-in">内部字段</label><input id="secret-in" name="secret" type="text"></div>
  </details>
  <table><tbody data-order-lines>
    <tr data-order-line>
      <td><select name="variantId" aria-label="变体"><option value="v1">SKU-1</option><option value="v2">SKU-2</option></select></td>
      <td><input name="quantity" type="number" value="2" aria-label="数量"></td>
      <td>
        <span data-order-line-index></span>
        <button type="button" data-order-line-move="up">上移</button>
        <button type="button" data-order-line-move="down">下移</button>
        <button type="button" data-order-line-remove>删除</button>
      </td>
    </tr>
    <tr data-order-line>
      <td><select name="variantId" aria-label="变体"><option value="v1">SKU-1</option><option value="v2" selected>SKU-2</option></select></td>
      <td><input name="quantity" type="number" value="5" aria-label="数量"></td>
      <td>
        <span data-order-line-index></span>
        <button type="button" data-order-line-move="up">上移</button>
        <button type="button" data-order-line-move="down">下移</button>
        <button type="button" data-order-line-remove>删除</button>
      </td>
    </tr>
  </tbody></table>
  <button type="button" data-order-line-add>加一行</button>
  <template data-order-line-template>
    <tr data-order-line>
      <td><select name="variantId" aria-label="变体"><option value="v1">SKU-1</option><option value="v2">SKU-2</option></select></td>
      <td><input name="quantity" type="number" value="1" aria-label="数量"></td>
      <td>
        <span data-order-line-index></span>
        <button type="button" data-order-line-move="up">上移</button>
        <button type="button" data-order-line-move="down">下移</button>
        <button type="button" data-order-line-remove>删除</button>
      </td>
    </tr>
  </template>
  <button type="submit" id="save-btn">保存</button>
</form>
<script>${bundleJs}</script>
</body></html>`;
}

test('Group B: 可点击错误摘要、跨折叠区与页签定位、禁展开权限区、逐字段清除、无三重播报与动态行重排', async () => {
    const server = http.createServer((req, res) => {
        if (req.url.startsWith('/static/js/ui/order_lines.js')) {
            res.writeHead(200, { 'Content-Type': 'application/javascript; charset=utf-8' });
            res.end(orderLinesJs);
            return;
        }
        if (req.url === '/save' && req.method === 'POST') {
            res.writeHead(422, {
                'Content-Type': 'application/json',
                'X-UI-Action': '1',
            });
            res.end(JSON.stringify({
                code: 422,
                message: '请修正以下错误',
                data: {
                    fields: {
                        seoTitle: 'SEO 标题不能为空',
                        sku: 'SKU 格式无效',
                        secret: '权限字段错误',
                        'quantity[1]': '第 2 行数量无效',
                        unmappedKey: '库存锁定冲突',
                    },
                },
            }));
            return;
        }
        res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
        res.end(pageHtml());
    });
    await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
    const url = `http://127.0.0.1:${server.address().port}/`;
    const browser = await puppeteer.launch({ executablePath: chromePath, headless: true, args: ['--no-sandbox'] });
    try {
        const page = await browser.newPage();
        await page.goto(url, { waitUntil: 'domcontentloaded' });
        await page.waitForSelector('[data-order-line-pos]');

        // 记录 toast 调用次数（确保有可见错误区时不重复播报 toast）。
        await page.evaluate(() => {
            window.__toasts = 0;
            const orig = window.WBUI && window.WBUI.toast;
            if (orig) {
                window.WBUI.toast = (...args) => { window.__toasts++; return orig.apply(this, args); };
            }
        });

        await page.click('#save-btn');
        await page.waitForSelector('[data-error-summary]');

        const after422 = await page.evaluate(() => {
            const links = Array.from(document.querySelectorAll('.form-error-summary-link')).map(el => el.textContent.trim());
            const unmapped = Array.from(document.querySelectorAll('.form-error-summary-unmapped')).map(el => el.textContent.trim());
            return {
                links,
                unmapped,
                toasts: window.__toasts,
                authzOpen: document.getElementById('authz-fold').open,
                secretInvalid: document.getElementById('secret-in').getAttribute('aria-invalid'),
                qty1Invalid: document.querySelectorAll('[name="quantity"]')[0].getAttribute('aria-invalid'),
                qty2Invalid: document.querySelectorAll('[name="quantity"]')[1].getAttribute('aria-invalid'),
            };
        });
        assert.equal(after422.toasts, 0, '有可见状态区时不得重复弹出 toast');
        assert.equal(after422.authzOpen, false, '权限隐藏区严禁自动展开');
        assert.equal(after422.secretInvalid, 'true');
        assert.equal(after422.qty1Invalid, null, '第 1 行数量不应被误标错误');
        assert.equal(after422.qty2Invalid, 'true', '第 2 行数量应精准关联错误');
        assert.ok(after422.unmapped.some(t => t.includes('库存锁定冲突')), '未映射错误应保留在摘要可见区');
        assert.ok(after422.links.some(t => t.includes('SEO 标题')), '应渲染 SEO 折叠区可点击摘要');
        assert.ok(after422.links.some(t => t.includes('SKU')), '应渲染隐藏页签可点击摘要');

        // 点击 SEO 错误摘要链接：展开 <details> 并聚焦 #seo-title。
        await page.evaluate(() => {
            Array.from(document.querySelectorAll('.form-error-summary-link')).find(b => b.textContent.includes('SEO 标题')).click();
        });
        const seoState = await page.evaluate(() => ({
            open: document.getElementById('seo-fold').open,
            focused: document.activeElement?.id,
        }));
        assert.equal(seoState.open, true, '点击摘要应展开折叠区');
        assert.equal(seoState.focused, 'seo-title');

        // 点击 SKU 错误摘要链接：切换页签并聚焦 #sku-in。
        await page.evaluate(() => {
            Array.from(document.querySelectorAll('.form-error-summary-link')).find(b => b.textContent.includes('SKU')).click();
        });
        const tabState = await page.evaluate(() => ({
            panelHidden: document.getElementById('panel-b').hidden,
            focused: document.activeElement?.id,
        }));
        assert.equal(tabState.panelHidden, false, '点击摘要应切换到对应页签');
        assert.equal(tabState.focused, 'sku-in');

        // 点击权限区错误链接：绝不展开 data-authz-hidden 折叠区。
        await page.evaluate(() => {
            Array.from(document.querySelectorAll('.form-error-summary-link')).find(b => b.textContent.includes('权限字段')).click();
        });
        assert.equal(await page.evaluate(() => document.getElementById('authz-fold').open), false, '点击权限字段摘要仍不得展开');

        // 逐字段清除：修改第 2 行数量仅清除第 2 行错误，保留 SEO 与 SKU 错误。
        await page.evaluate(() => {
            const q2 = document.querySelectorAll('[name="quantity"]')[1];
            q2.value = '3';
            q2.dispatchEvent(new Event('input', { bubbles: true }));
        });
        const afterClearOne = await page.evaluate(() => ({
            qty2Invalid: document.querySelectorAll('[name="quantity"]')[1].getAttribute('aria-invalid'),
            skuInvalid: document.getElementById('sku-in').getAttribute('aria-invalid'),
            seoInvalid: document.getElementById('seo-title').getAttribute('aria-invalid'),
        }));
        assert.equal(afterClearOne.qty2Invalid, null, '修改第 2 行数量后应清除自身错误');
        assert.equal(afterClearOne.skuInvalid, 'true', '其他字段错误应保留');
        assert.equal(afterClearOne.seoInvalid, 'true', '其他字段错误应保留');

        // 动态行重排与增删一致性：上移第 2 行，值跟随移动且边界按钮禁用；新增一行后 index 更新；标记 form dirty。
        await page.evaluate(() => {
            document.querySelectorAll('[data-order-line]')[1].querySelector('[data-order-line-move="up"]').click();
        });
        const reordered = await page.evaluate(() => {
            const rows = Array.from(document.querySelectorAll('[data-order-line]'));
            return {
                qtys: rows.map(r => r.querySelector('[name="quantity"]').value),
                vars: rows.map(r => r.querySelector('[name="variantId"]').value),
                indices: rows.map(r => r.querySelector('[data-order-line-index]').textContent),
                firstUpDisabled: rows[0].querySelector('[data-order-line-move="up"]').disabled,
                lastDownDisabled: rows[rows.length - 1].querySelector('[data-order-line-move="down"]').disabled,
                dirty: document.getElementById('long-form').getAttribute('data-dirty'),
            };
        });
        assert.deepEqual(reordered.qtys, ['3', '2']);
        assert.deepEqual(reordered.vars, ['v2', 'v1']);
        assert.deepEqual(reordered.indices, ['1', '2']);
        assert.equal(reordered.firstUpDisabled, true);
        assert.equal(reordered.lastDownDisabled, true);
        assert.equal(reordered.dirty, '1');

        await page.click('[data-order-line-add]');
        assert.equal(await page.evaluate(() => document.querySelectorAll('[data-order-line]').length), 3);
    } finally {
        await browser.close();
        server.close();
    }
});

test('Group B (Fragment): 真实 failure.html HTML 错误片段（/admin/orders/create 形态）摘要定位、保留帮助与输入、成功链接不破坏', async () => {
    const server = http.createServer((req, res) => {
        if (req.url.startsWith('/static/js/ui/order_lines.js')) {
            res.writeHead(200, { 'Content-Type': 'application/javascript; charset=utf-8' });
            res.end(orderLinesJs);
            return;
        }
        if (req.url === '/admin/orders/create' && req.method === 'POST') {
            res.writeHead(422, { 'Content-Type': 'text/html; charset=utf-8' });
            res.end(`<div role="alert" data-ui-error data-request-id="req-ord-99">
                <p>部分字段校验未通过</p>
                <ul class="form-error-list">
                    <li data-error-field="17"><span data-error-label>导航甲</span>：<span data-error-msg>路径冲突</span></li>
                    <li data-error-field="17"><span data-error-label>导航甲</span>：<span data-error-msg>来源无效</span></li>
                    <li><span data-error-label>导航乙</span>：<span data-error-msg>地址无效</span></li>
                    <li data-error-field="customerEmail"><span data-error-label>customerEmail</span>：<span data-error-msg>邮箱格式不正确</span></li>
                    <li data-error-field="shippingTotal"><span data-error-label>shippingTotal</span>：<span data-error-msg>运费最多两位小数</span></li>
                    <li data-error-field="items"><span data-error-label>items</span>：<span data-error-msg>至少添加一条商品明细</span></li>
                </ul>
                <small>req-ord-99</small>
            </div>`);
            return;
        }
        res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
        res.end(`<!doctype html><html><head><meta charset="utf-8"><style>${themeCss}\n${uiCss}</style></head>
<body>
<form id="ord-form" data-write method="post" action="/admin/orders/create" data-write-target="result" data-write-swap="innerHTML">
  <div data-write-result role="status"></div>
  <p class="form-hint" data-write-status role="status" hidden></p>
  <input type="hidden" name="csrf_token" value="tok">
  <div class="form-field">
    <label for="order-new-email">客户邮箱</label>
    <input id="order-new-email" name="customerEmail" type="text" value="bad-email">
  </div>
  <div class="form-field">
    <label for="order-new-shipping-total">运费（元）</label>
    <input id="order-new-shipping-total" name="shippingTotal" type="text" value="12.345" aria-describedby="ship-hint">
    <span id="ship-hint" class="hint">按元填写</span>
  </div>
  <button type="submit" id="ord-submit">创建订单</button>
</form>
<script>${bundleJs}</script>
</body></html>`);
    });
    await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
    const url = `http://127.0.0.1:${server.address().port}/`;
    const browser = await puppeteer.launch({ executablePath: chromePath, headless: true, args: ['--no-sandbox'] });
    try {
        const page = await browser.newPage();
        await page.goto(url, { waitUntil: 'domcontentloaded' });
        await page.evaluate(() => {
            window.__toasts = 0;
            const orig = window.WBUI && window.WBUI.toast;
            if (orig) window.WBUI.toast = (...args) => { window.__toasts++; return orig.apply(this, args); };
        });

        await page.click('#ord-submit');
        await page.waitForSelector('[data-error-summary]');

        const state = await page.evaluate(() => ({
            toasts: window.__toasts,
            links: Array.from(document.querySelectorAll('.form-error-summary-link')).map(b => b.textContent.trim()),
            unmapped: Array.from(document.querySelectorAll('.form-error-summary-unmapped')).map(li => li.textContent.trim()),
            emailVal: document.getElementById('order-new-email').value,
            shipVal: document.getElementById('order-new-shipping-total').value,
            shipDesc: document.getElementById('order-new-shipping-total').getAttribute('aria-describedby') || '',
            reqIdText: document.querySelector('[data-error-summary]')?.parentElement?.textContent || '',
        }));
        assert.equal(state.toasts, 0, 'HTML 片段有可见错误区时不得重复弹 toast');
        for (const label of ['导航甲', '路径冲突', '来源无效', '导航乙', '地址无效']) {
            assert.ok(state.reqIdText.includes(label), `混合错误明细必须保留 ${label}`);
        }
        assert.ok(state.unmapped.some(t => t.includes('导航甲') && t.includes('路径冲突')), '重复 ID 第一条必须保留名称');
        assert.ok(state.unmapped.some(t => t.includes('导航甲') && t.includes('来源无效')), '重复 ID 第二条不得覆盖第一条');
        assert.ok(state.unmapped.some(t => t.includes('导航乙') && t.includes('地址无效')), '无 ID 明细必须保留');
        assert.equal(state.emailVal, 'bad-email', '用户输入必须保留');
        assert.equal(state.shipVal, '12.345', '用户输入必须保留');
        assert.ok(state.shipDesc.includes('ship-hint'), '原帮助关联 aria-describedby 必须保留');
        assert.ok(state.links.some(t => t.includes('邮箱格式不正确')), '应生成可点击邮箱错误摘要');
        assert.ok(state.links.some(t => t.includes('运费最多两位小数')), '应生成可点击运费错误摘要');
        assert.ok(state.unmapped.some(t => t.includes('至少添加一条商品明细')), '未映射 items 错误应保留可见');
        assert.ok(state.reqIdText.includes('req-ord-99'), 'requestId 应保留');

        // 点击运费错误摘要链接 -> 聚焦 #order-new-shipping-total；修改后清除自身错误且保留 ship-hint。
        await page.evaluate(() => {
            Array.from(document.querySelectorAll('.form-error-summary-link')).find(b => b.textContent.includes('运费最多两位小数')).click();
        });
        assert.equal(await page.evaluate(() => document.activeElement?.id), 'order-new-shipping-total');

        await page.evaluate(() => {
            const inp = document.getElementById('order-new-shipping-total');
            inp.value = '12.50';
            inp.dispatchEvent(new Event('input', { bubbles: true }));
        });
        const afterEdit = await page.evaluate(() => ({
            shipInvalid: document.getElementById('order-new-shipping-total').getAttribute('aria-invalid'),
            shipDesc: document.getElementById('order-new-shipping-total').getAttribute('aria-describedby') || '',
            emailInvalid: document.getElementById('order-new-email').getAttribute('aria-invalid'),
        }));
        assert.equal(afterEdit.shipInvalid, null);
        assert.equal(afterEdit.shipDesc, 'ship-hint', '清除错误后必须完整恢复原帮助 aria-describedby');
        assert.equal(afterEdit.emailInvalid, 'true', '未修改字段错误必须保留');
    } finally {
        await browser.close();
        server.close();
    }
});
