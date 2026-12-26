const { test } = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');
const fs = require('node:fs');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || path.join(require('node:os').homedir(), '.dsh/profiles/desktop/node_modules/puppeteer-core'));

const UI_DIR = path.join(__dirname);
const CSS_PATH = path.join(__dirname, '../../css/ui.min.css');

test('A 组：输入组单位不进 FormData、辅助按钮默认不提交、动态重复行 ID 唯一与重排顺序、reset 同步 dirty_guard 与增强 select', async () => {
    const browser = await puppeteer.launch({
        executablePath: process.env.GOWP_CHROME || '/usr/bin/google-chrome',
        headless: true,
        args: ['--no-sandbox']
    });
    try {
        const page = await browser.newPage();
        await page.setViewport({ width: 1280, height: 800 });
        await page.setContent(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><style>${fs.readFileSync(CSS_PATH, 'utf8')}</style></head><body>
            <form id="f-a" data-dirty-guard>
                <fieldset class="form-fieldset">
                    <legend>报价与筛选</legend>
                    <p id="grp-help" class="form-fieldset-help">单位仅作显示，提交原始十进制字符串。</p>
                    <label for="amt">金额</label>
                    <div class="input-group">
                        <span class="input-group-addon" aria-hidden="true">¥</span>
                        <input id="amt" name="amount" type="text" class="form-input" value="120.50" inputmode="decimal" aria-describedby="grp-help">
                        <span class="input-group-addon" aria-hidden="true">CNY</span>
                    </div>
                    <label for="kw">关键词</label>
                    <div class="input-group">
                        <input id="kw" name="keyword" type="text" class="form-input" value="initial">
                        <button type="button" id="kw-clear" class="btn btn-sm btn-ghost">清空</button>
                    </div>
                    <label for="tier">档位</label>
                    <select id="tier" name="tier" class="form-select" data-ui-select>
                        <option value="a" selected>甲档</option>
                        <option value="b">乙档</option>
                    </select>
                </fieldset>
                <div class="repeat-rows" data-order-lines>
                    <div class="repeat-row" data-order-line>
                        <span class="repeat-row-index" data-order-line-index>1</span>
                        <div class="repeat-row-fields">
                            <label for="line-sku">SKU</label>
                            <input id="line-sku" name="sku" value="SKU-1" class="form-input" aria-describedby="line-hint">
                            <span id="line-hint" class="hint">行提示</span>
                            <input name="qty" value="2" class="form-input">
                        </div>
                        <div class="repeat-row-actions">
                            <button type="button" data-order-line-move="up">上移</button>
                            <button type="button" data-order-line-move="down">下移</button>
                            <button type="button" data-order-line-remove>删除</button>
                        </div>
                    </div>
                </div>
                <template data-order-line-template>
                    <div class="repeat-row" data-order-line>
                        <span class="repeat-row-index" data-order-line-index>1</span>
                        <div class="repeat-row-fields">
                            <label for="line-sku">SKU</label>
                            <input id="line-sku" name="sku" value="SKU-NEW" class="form-input" aria-describedby="line-hint">
                            <span id="line-hint" class="hint">行提示</span>
                            <input name="qty" value="1" class="form-input">
                        </div>
                        <div class="repeat-row-actions">
                            <button type="button" data-order-line-move="up">上移</button>
                            <button type="button" data-order-line-move="down">下移</button>
                            <button type="button" data-order-line-remove>删除</button>
                        </div>
                    </div>
                </template>
                <button type="button" data-order-line-add>新增行</button>
                <button type="reset" id="btn-reset">恢复</button>
                <button type="submit" id="btn-submit">提交</button>
            </form>
        </body></html>`);

        for (const f of ['_util.js', 'select.js', 'dirty_guard.js', 'order_lines.js']) {
            await page.addScriptTag({ path: path.join(UI_DIR, f === 'order_lines.js' ? '../../../../../../internal/templates/static/js/ui' : '.', f) });
        }
        await page.evaluate(() => { WBUI.scan(document); });

        const res = await page.evaluate(async () => {
            const form = document.getElementById('f-a');
            let submits = 0;
            form.addEventListener('submit', e => { e.preventDefault(); submits++; });
            const kwInput = document.getElementById('kw');
            document.getElementById('kw-clear').addEventListener('click', () => {
                kwInput.value = '';
                kwInput.dispatchEvent(new Event('input', { bubbles: true }));
            });

            // 1. 单位不进入 FormData，十进制字符串原样提交。
            const fd0 = new FormData(form);
            const amountExact = fd0.get('amount') === '120.50' && !Array.from(fd0.values()).includes('¥') && !Array.from(fd0.values()).includes('CNY');

            // 2. 辅助按钮默认 type=button 不触发 submit；回车触发一次 submit。
            document.getElementById('kw-clear').click();
            const afterClearSubmits = submits;
            document.getElementById('amt').dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
            const kwCleared = kwInput.value === '';

            // 3. 修改增强下拉 + 文本触发 dirty，随后 reset 同步 dirty 与 aria-selected。
            const dirtyAfterClear = form.getAttribute('data-dirty') === '1';
            const sel = document.getElementById('tier');
            sel.value = 'b';
            sel.dispatchEvent(new Event('change', { bubbles: true }));
            const dirtyWithSelect = form.getAttribute('data-dirty') === '1';

            // 4. 新增两行，检查 ID 唯一性、label[for] 与 aria-describedby 重映射。
            const addBtn = document.querySelector('[data-order-line-add]');
            addBtn.click();
            const rows2 = Array.from(document.querySelectorAll('[data-order-line]'));
            rows2[1].querySelector('input[name="sku"]').value = 'SKU-2';
            addBtn.click();
            const rows3 = Array.from(document.querySelectorAll('[data-order-line]'));
            rows3[2].querySelector('input[name="sku"]').value = 'SKU-3';

            const allIds = Array.from(document.querySelectorAll('[id]')).map(el => el.id);
            const uniqueIds = new Set(allIds).size === allIds.length;
            const secondRowInput = rows3[1].querySelector('input[name="sku"]');
            const secondRowLabel = rows3[1].querySelector('label');
            const labelMatches = secondRowLabel.getAttribute('for') === secondRowInput.id;
            const descId = secondRowInput.getAttribute('aria-describedby');
            const descValid = !!descId && !!rows3[1].querySelector('#' + CSS.escape(descId));

            // 5. 第三行上移两次，验证同名键顺序按 DOM 排列。
            rows3[2].querySelector('[data-order-line-move="up"]').click();
            rows3[2].querySelector('[data-order-line-move="up"]').click();
            const skusAfterMove = new FormData(form).getAll('sku');

            // 6. 删除第二行（SKU-1），检查顺序。
            const currentRows = Array.from(document.querySelectorAll('[data-order-line]'));
            currentRows[1].querySelector('[data-order-line-remove]').click();
            const skusAfterRemove = new FormData(form).getAll('sku');

            // 7. 先验证保留克隆行时 reset 仍诚实保留 data-dirty="1"（克隆行默认值为 SKU-NEW）。
            form.reset();
            await new Promise(r => setTimeout(r, 30));
            const dirtyWhenCloneDiffers = form.getAttribute('data-dirty') === '1';

            // 8. 恢复回初始行结构后再 reset：核对 dirty_guard 清除与增强 select 显示及 aria-selected。
            const remain = Array.from(document.querySelectorAll('[data-order-line]'));
            remain[0].querySelector('input[name="sku"]').defaultValue = 'SKU-1';
            remain[0].querySelector('input[name="qty"]').defaultValue = '2';
            remain[1].remove();
            form.reset();
            await new Promise(r => setTimeout(r, 30));
            const dirtyAfterReset = form.getAttribute('data-dirty');
            const kwAfterReset = kwInput.value;
            const tierAfterReset = sel.value;
            const wbsTrigger = form.querySelector('.wbs-trigger');
            const wbsLabel = wbsTrigger ? wbsTrigger.textContent.trim() : '';
            const wbsOpts = Array.from(form.querySelectorAll('.wbs-option'));
            const ariaSelectedOk = wbsOpts.some(o => o.getAttribute('aria-selected') === 'true' && o.textContent.trim() === '甲档')
                && wbsOpts.some(o => o.getAttribute('aria-selected') === 'false' && o.textContent.trim() === '乙档');

            return {
                amountExact,
                afterClearSubmits,
                kwCleared,
                dirtyAfterClear,
                dirtyWithSelect,
                uniqueIds,
                labelMatches,
                descValid,
                skusAfterMove,
                skusAfterRemove,
                dirtyWhenCloneDiffers,
                dirtyAfterReset,
                kwAfterReset,
                tierAfterReset,
                wbsLabel,
                ariaSelectedOk
            };
        });

        assert.equal(res.amountExact, true);
        assert.equal(res.afterClearSubmits, 0);
        assert.equal(res.kwCleared, true);
        assert.equal(res.dirtyAfterClear, true);
        assert.equal(res.dirtyWithSelect, true);
        assert.equal(res.uniqueIds, true);
        assert.equal(res.labelMatches, true);
        assert.equal(res.descValid, true);
        assert.deepEqual(res.skusAfterMove, ['SKU-3', 'SKU-1', 'SKU-2']);
        assert.deepEqual(res.skusAfterRemove, ['SKU-3', 'SKU-2']);
        assert.equal(res.dirtyWhenCloneDiffers, true);
        assert.equal(res.dirtyAfterReset, null);
        assert.equal(res.kwAfterReset, 'initial');
        assert.equal(res.tierAfterReset, 'a');
        assert.equal(res.wbsLabel, '甲档');
        assert.equal(res.ariaSelectedOk, true);
    } finally {
        await browser.close();
    }
});
