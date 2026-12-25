const { test } = require('node:test');
const assert = require('node:assert/strict');
const { execFileSync, spawn } = require('node:child_process');
const fs = require('node:fs');
const net = require('node:net');
const os = require('node:os');
const path = require('node:path');

const REPO_ROOT = path.resolve(__dirname, '../../../../../..');
const PUPPETEER_MODULE = process.env.GOWP_PUPPETEER_MODULE
    || '/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core';
const CHROME = process.env.GOWP_CHROME || '/usr/bin/google-chrome';

let puppeteer = null;
try {
    puppeteer = require(PUPPETEER_MODULE);
} catch (_) {
    puppeteer = null;
}
const skipReason = !puppeteer
    ? `缺少 puppeteer 模块（${PUPPETEER_MODULE}）`
    : (!fs.existsSync(CHROME) ? `缺少 Chrome（${CHROME}）` : false);

function getFreePort() {
    return new Promise((resolve, reject) => {
        const srv = net.createServer();
        srv.listen(0, '127.0.0.1', () => {
            const addr = srv.address();
            srv.close(() => resolve(addr.port));
        });
        srv.on('error', reject);
    });
}

async function waitForServer(url, timeoutMs = 8000) {
    const start = Date.now();
    while (Date.now() - start < timeoutMs) {
        try {
            const res = await fetch(url);
            if (res.ok) return;
        } catch (_) {}
        await new Promise(r => setTimeout(r, 80));
    }
    throw new Error(`等待展示页超时: ${url}`);
}

async function startShowcase(t) {
    const tmpDir = fs.mkdtempSync(path.join(os.tmpdir(), 'gowp-ui-showcase-'));
    const bin = path.join(tmpDir, 'ui-showcase');
    execFileSync('go', ['build', '-o', bin, './cmd/ui-showcase'], { cwd: REPO_ROOT, stdio: 'pipe' });
    const port = await getFreePort();
    const addr = `127.0.0.1:${port}`;
    const baseURL = `http://${addr}`;
    const child = spawn(bin, ['-addr', addr], { cwd: REPO_ROOT, stdio: 'ignore' });
    t.after(() => {
        child.kill('SIGTERM');
        fs.rmSync(tmpDir, { recursive: true, force: true });
    });
    await waitForServer(baseURL + '/');
    return baseURL;
}

async function openBrowser(t) {
    const browser = await puppeteer.launch({
        executablePath: CHROME,
        headless: true,
        args: ['--no-sandbox', '--disable-gpu', '--disable-dev-shm-usage'],
    });
    t.after(() => browser.close());
    return browser;
}

test('设计系统与四个微交互真实 Chrome 验收（基于回环模拟展示页）', { skip: skipReason, timeout: 60000 }, async t => {
    const baseURL = await startShowcase(t);
    const browser = await openBrowser(t);
    const page = await browser.newPage();
    page.setDefaultTimeout(8000);
    await page.setViewport({ width: 1440, height: 900 });

    const pageErrors = [];
    const consoleErrors = [];
    page.on('pageerror', err => pageErrors.push(err.message));
    page.on('console', msg => {
        if (msg.type() === 'error') {
            const text = msg.text();
            // 模拟 403 / 409 / 422 触发浏览器网络层资源错误日志，属于预期行为。
            if (!text.includes('403') && !text.includes('409') && !text.includes('422')) {
                consoleErrors.push(text);
            }
        }
    });

    await page.goto(baseURL + '/', { waitUntil: 'networkidle0' });

    // --- 0. 同行尺寸对齐（sm=28px, md=36px, lg=42px）---
    const heights = await page.evaluate(() => {
        const readRow = (key) => {
            const row = document.querySelector(`[data-align-row="${key}"]`);
            if (!row) return [];
            return Array.from(row.querySelectorAll('button.btn, input.form-input:not(.wb-stepper-input), select.form-select:not(.wbs-native), .wb-stepper, .wbd-trigger, .wbs-trigger'))
                .map(el => ({ tag: el.tagName, cls: el.className, h: Math.round(el.getBoundingClientRect().height * 10) / 10 }));
        };
        return { sm: readRow('sm'), md: readRow('md'), lg: readRow('lg') };
    });
    for (const [tier, expected] of [['sm', 28], ['md', 36], ['lg', 42]]) {
        assert.ok(heights[tier].length >= 3, `对齐行 ${tier} 至少 3 个控件`);
        for (const item of heights[tier]) {
            assert.ok(Math.abs(item.h - expected) <= 1, `${tier} 行控件高度不齐: ${JSON.stringify(item)} 期望 ${expected}`);
        }
    }

    // --- 1. 场景① 拆分按钮 ---
    const splitState = await page.evaluate(() => ({
        singleAttr: document.querySelector('#sc-split-single-wrap [data-wb-split-btn]').getAttribute('data-split-single'),
        singleToggleHidden: document.querySelector('#sc-split-single-wrap [data-split-toggle]').hidden,
        emptyAttr: document.querySelector('#sc-split-empty-wrap [data-wb-split-btn]').getAttribute('data-split-single'),
        emptyToggleHidden: document.querySelector('#sc-split-empty-wrap [data-split-toggle]').hidden,
    }));
    assert.equal(splitState.singleAttr, '1');
    assert.equal(splitState.singleToggleHidden, true);
    assert.equal(splitState.emptyAttr, '1', '空菜单必须在运行时收敛为单按钮');
    assert.equal(splitState.emptyToggleHidden, true);

    await page.click('#sc-split-full-wrap [data-split-primary]');
    assert.match(await page.$eval('#sc-split-log', el => el.textContent), /publish/);

    await page.click('#sc-split-full-wrap [data-split-toggle]');
    await page.keyboard.press('ArrowDown');
    await page.keyboard.press('ArrowDown');
    await page.keyboard.press('ArrowDown');
    const focusedVal = await page.evaluate(() => document.activeElement?.getAttribute('data-split-value') || document.activeElement?.tagName);
    assert.notEqual(focusedVal, 'schedule', '键盘漫游必须跳过 disabled 项');
    await page.keyboard.press('Escape');
    const focusAfterEsc = await page.evaluate(() => document.activeElement?.hasAttribute('data-split-toggle'));
    assert.equal(focusAfterEsc, true, '拆分按钮按 Esc 必须恢复焦点到切换按钮');

    await page.click('#sc-split-full-wrap [data-split-toggle]');
    await page.click('#sc-split-full-wrap [data-split-value="draft"]');
    assert.equal(await page.$eval('#sc-split-full-wrap [data-split-primary]', el => el.value), 'draft');

    // --- 2. 场景② 数值精调与复位 ---
    await page.focus('#sc-num-val');
    await page.keyboard.press('ArrowUp');
    assert.equal(await page.$eval('#sc-num-val', el => el.value), '42.5');
    assert.equal(await page.$eval('#sc-num-reset', el => el.hidden), false, '改动后复位点应显示');
    await page.focus('#sc-num-reset');
    await page.keyboard.press('Enter');
    assert.equal(await page.$eval('#sc-num-val', el => el.value), '42', '复位点应恢复默认值');
    assert.equal(await page.$eval('#sc-num-reset', el => el.hidden), true);

    await page.$eval('#sc-num-val', el => { el.type = 'text'; el.value = '10+5'; el.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true })); el.type = 'number'; });
    assert.equal(await page.$eval('#sc-num-val', el => el.value), '15', '四则算式回车应求值为 15');
    await page.$eval('#sc-num-val', el => { el.type = 'text'; el.value = '100+200'; el.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true })); el.type = 'number'; });
    assert.equal(await page.$eval('#sc-num-val', el => el.value), '100', '算式超上限应钳位到 max=100');
    await page.click('#item-scenario-numeric-reset [data-stepper-inc]');
    assert.equal(await page.$eval('#sc-num-val', el => el.value), '100', '步进按钮到上限不得越界');

    // 游标拖动按 Esc 取消恢复初值且不发 change
    const vernierResult = await page.evaluate(() => {
        const el = document.getElementById('sc-vernier-val');
        el.value = '42';
        let changes = 0;
        el.addEventListener('change', () => { changes++; });
        const rect = el.getBoundingClientRect();
        el.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, cancelable: true, pointerId: 1, button: 0, clientX: rect.left + 20, clientY: rect.top + 8 }));
        el.value = '75';
        el.dispatchEvent(new Event('input', { bubbles: true }));
        document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }));
        return { value: el.value, changes };
    });
    assert.equal(vernierResult.value, '42', '游标拖动中 Esc 必须恢复初值');
    assert.equal(vernierResult.changes, 0, '游标取消不得派发 change');

    // --- 3. 场景③ 表格跨行勾选 + 树表隐藏 + 外部批量表单 + 触屏不误选 ---
    assert.equal(await page.$eval('#sc-ext-bulk-form [data-check-count]', el => el.textContent.trim()), '已选 0 项');
    await page.click('#item-scenario-table-check [data-check-all]');
    assert.equal(await page.$eval('#sc-ext-bulk-form [data-check-count]', el => el.textContent.trim()), '已选 3 项', '应排除禁用行 r3 与折叠隐藏行 r5');
    await page.click('#sc-bulk-submit');
    assert.match(await page.$eval('#sc-bulk-log', el => el.textContent), /r1, r2, r4/);

    // 展开 r4 -> 勾选 r5 -> 再折叠 r4，r5 自动取消勾选且计数回落
    await page.click('tr[data-tree-id="r4"] [data-tree-toggle]');
    await page.click('tr[data-tree-id="r5"] input[type="checkbox"]');
    assert.equal(await page.$eval('#sc-ext-bulk-form [data-check-count]', el => el.textContent.trim()), '已选 4 项');
    await page.click('tr[data-tree-id="r4"] [data-tree-toggle]');
    assert.equal(await page.$eval('#sc-ext-bulk-form [data-check-count]', el => el.textContent.trim()), '已选 3 项');
    assert.equal(await page.$eval('tr[data-tree-id="r5"] input[type="checkbox"]', el => el.checked), false);

    // 触屏划动不误选
    const touchRes = await page.evaluate(() => {
        const box1 = document.querySelector('tr[data-tree-id="r1"] input[type="checkbox"]');
        const box2 = document.querySelector('tr[data-tree-id="r2"] input[type="checkbox"]');
        box1.checked = false; box2.checked = false;
        box1.dispatchEvent(new Event('change', { bubbles: true }));
        const cell2 = box2.closest('td.col-check');
        box1.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, cancelable: true, pointerId: 9, pointerType: 'touch', button: 0 }));
        cell2.dispatchEvent(new PointerEvent('pointermove', { bubbles: true, cancelable: true, pointerId: 9, pointerType: 'touch' }));
        cell2.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, cancelable: true, pointerId: 9, pointerType: 'touch' }));
        return { b1: box1.checked, b2: box2.checked };
    });
    assert.deepEqual(touchRes, { b1: false, b2: false }, 'touch 划动不得误选复选框');

    // --- 4. 场景④ 乐观状态开关（等待 / 成功 / 失败回滚 / 迟到响应）与保护盖 ---
    await page.select('#sc-opt-mode', 'slow-ok');
    await page.click('#sc-opt-switch-input');
    assert.equal(await page.$eval('#sc-opt-switch', el => el.getAttribute('aria-busy')), 'true');
    await page.waitForFunction(() => document.getElementById('sc-opt-switch').getAttribute('data-switch-pending') === '1', { timeout: 1000 });
    await page.waitForFunction(() => document.getElementById('sc-opt-switch').getAttribute('data-switch-state') === 'ok', { timeout: 3000 });
    assert.equal(await page.$eval('#sc-opt-switch', el => el.getAttribute('aria-busy')), null);
    assert.equal(await page.$eval('#sc-opt-switch-input', el => el.checked), true);

    await page.select('#sc-opt-mode', 'fail');
    await page.click('#sc-opt-switch-input');
    await page.waitForFunction(() => document.getElementById('sc-opt-switch').getAttribute('data-switch-state') === 'error', { timeout: 3000 });
    assert.equal(await page.$eval('#sc-opt-switch-input', el => el.checked), true, '失败必须回滚到切换前状态');

    // 迟到乱序响应丢弃（直接派发 wbui:switch-pending/ok 验证 seq 保护）
    const staleRes = await page.evaluate(() => {
        const host = document.getElementById('sc-opt-switch');
        const inp = document.getElementById('sc-opt-switch-input');
        inp.checked = true;
        host.dispatchEvent(new CustomEvent('wbui:switch-pending', { detail: { seq: 100 } }));
        host.dispatchEvent(new CustomEvent('wbui:switch-pending', { detail: { seq: 101 } }));
        host.dispatchEvent(new CustomEvent('wbui:switch-ok', { detail: { seq: 101, checked: true } }));
        host.dispatchEvent(new CustomEvent('wbui:switch-fail', { detail: { seq: 100 } }));
        return { state: host.getAttribute('data-switch-state'), seq: host.getAttribute('data-switch-seq'), checked: inp.checked };
    });
    assert.equal(staleRes.state, 'ok', '旧 seq 迟到失败不得覆盖新 seq 成功态');
    assert.equal(staleRes.seq, '101');
    assert.equal(staleRes.checked, true);

    // 保护盖 Esc 合盖并恢复焦点
    await page.click('.wb-guarded-lid');
    assert.equal(await page.$eval('[data-wb-guarded-switch]', el => el.getAttribute('data-lid')), 'open');
    await page.keyboard.press('Escape');
    assert.equal(await page.$eval('[data-wb-guarded-switch]', el => el.getAttribute('data-lid')), 'closed');
    assert.equal(await page.evaluate(() => document.activeElement?.hasAttribute('data-switch-lid')), true);

    // --- 5. 弹层嵌套（Drawer -> Modal -> Esc 仅关顶层；脏改取消后 Esc 仍有效）---
    await page.click('#sc-open-remote-drawer-btn');
    await page.waitForSelector('#sc-drawer-open-modal', { visible: true });
    await new Promise(r => setTimeout(r, 320));
    await page.click('#sc-drawer-open-modal');
    await page.waitForFunction(() => document.getElementById('sc-nested-modal').open === true);
    await page.keyboard.press('Escape');
    assert.equal(await page.$eval('#sc-nested-modal', el => el.open), false, 'Esc 应只关闭最上层 Dialog');
    assert.equal(await page.$eval('[data-drawer]', el => el.hidden), false, '下层 Drawer 应保持打开');

    // 脏表单取消关闭后 Esc 仍能再次触发 Drawer 关闭确认
    await page.type('#sc-drw-title', '（已修改）');
    await page.keyboard.press('Escape');
    await page.waitForFunction(() => document.querySelector('.wb-confirm')?.open === true, { timeout: 2000 });
    await page.keyboard.press('Escape'); // 取消确认
    await page.waitForFunction(() => document.querySelector('.wb-confirm')?.open === false, { timeout: 2000 });
    assert.equal(await page.$eval('[data-drawer]', el => el.hidden), false, '取消放弃修改后 Drawer 应保持打开');
    await page.keyboard.press('Escape');
    await page.waitForFunction(() => document.querySelector('.wb-confirm')?.open === true, { timeout: 2000 });
    await page.click('.wb-confirm .wb-confirm-ok');
    await page.waitForFunction(() => document.querySelector('[data-drawer]').hidden === true);

    // --- 6. 取消确认零提交、403 保留输入、成功单次提交 ---
    const hitsBefore = (await (await fetch(baseURL + '/showcase/hits')).json()).hits;
    await page.click('#sc-confirm-cancel-btn');
    await page.waitForFunction(() => document.querySelector('.wb-confirm')?.open === true, { timeout: 2000 });
    await page.keyboard.press('Escape');
    await page.waitForFunction(() => document.querySelector('.wb-confirm')?.open === false, { timeout: 2000 });
    assert.equal((await (await fetch(baseURL + '/showcase/hits')).json()).hits, hitsBefore, '取消确认必须零提交');

    await page.$eval('#sc-write-title', el => { el.value = '保留输入验证'; el.dispatchEvent(new Event('input', { bubbles: true })); });
    await page.select('#sc-write-mode', '403');
    await page.click('#sc-write-form button[type="submit"]');
    await page.waitForFunction(() => (document.querySelector('#sc-write-form [data-write-status]')?.textContent || '').includes('403'));
    assert.equal(await page.$eval('#sc-write-title', el => el.value), '保留输入验证', '403 必须保留用户输入');

    const hitsBeforeOk = (await (await fetch(baseURL + '/showcase/hits')).json()).hits;
    await page.select('#sc-write-mode', 'ok');
    await page.click('#sc-write-form button[type="submit"]');
    await page.waitForFunction(() => {
        const els = document.querySelectorAll('#sc-write-form [data-write-result], #sc-write-form [data-write-status], .wb-toast');
        return Array.from(els).some(el => (el.textContent || '').includes('成功'));
    });
    assert.equal((await (await fetch(baseURL + '/showcase/hits')).json()).hits, hitsBeforeOk + 1, '成功应仅提交一次');

    // --- 7. 局部替换 + WBUI.dispose + 重挂载无重复监听 ---
    const remountCount = await page.evaluate(() => {
        const wrap = document.getElementById('sc-split-full-wrap');
        const html = wrap.innerHTML;
        window.WBUI.dispose(wrap);
        wrap.innerHTML = html;
        window.WBUI.scan(wrap);
        let hits = 0;
        wrap.addEventListener('wbui:split-change', () => { hits++; });
        const toggle = wrap.querySelector('[data-split-toggle]');
        toggle.click();
        wrap.querySelector('[data-split-value="publish"]').click();
        return hits;
    });
    assert.equal(remountCount, 1, '重挂载后单次菜单点击只能触发一次事件');

    // --- 8. 响应式视口溢出检查（1440 / 768 / 390）与英文暗色减动效 ---
    for (const width of [1440, 768, 390]) {
        await page.setViewport({ width, height: 900 });
        await new Promise(r => setTimeout(r, 120));
        const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
        assert.ok(overflow <= 1, `视口 ${width}px 出现页面横向溢出: +${overflow}px`);
    }

    await page.emulateMediaFeatures([{ name: 'prefers-reduced-motion', value: 'reduce' }]);
    await page.goto(baseURL + '/?lang=en-US&theme=dark&palette=amber&motion=reduce', { waitUntil: 'networkidle0' });
    const enState = await page.evaluate(() => ({
        lang: document.documentElement.lang,
        theme: document.documentElement.getAttribute('data-theme'),
        palette: document.documentElement.getAttribute('data-ui-palette'),
        reduced: document.documentElement.getAttribute('data-showcase-reduced'),
        overflow: document.documentElement.scrollWidth - window.innerWidth,
        spinnerAnim: getComputedStyle(document.querySelector('.ui-spinner')).animationName,
    }));
    assert.equal(enState.lang, 'en-US');
    assert.equal(enState.theme, 'dark');
    assert.equal(enState.palette, 'amber');
    assert.equal(enState.reduced, '1');
    assert.equal(enState.spinnerAnim, 'none', '减少动态效果模式下加载环必须静止');
    assert.ok(enState.overflow <= 1, `英文暗色 390px 溢出: +${enState.overflow}px`);

    // 200% 缩放检查（CSS zoom 2 在 1440 下等价 720 有效宽度）
    await page.setViewport({ width: 1440, height: 900 });
    await page.evaluate(() => { document.documentElement.style.zoom = '2'; });
    await new Promise(r => setTimeout(r, 100));
    const zoomOverflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
    assert.ok(zoomOverflow <= 2, `200% 缩放页面横向溢出: +${zoomOverflow}px`);

    assert.deepEqual(pageErrors, [], `出现未捕获页面错误: ${pageErrors.join('; ')}`);
    assert.deepEqual(consoleErrors, [], `出现意外 console.error: ${consoleErrors.join('; ')}`);
});
