// 编辑器宿主行为夹具：真实 Chrome + 真实静态资产 + 宿主桩端点。
// 覆盖 page / block / template / instance 四种宿主 × 1440 / 768 / 375 三视口。
// 只验证「工具运行机制 + 应用宿主适配」的行为闭环；生产后台鉴权环境不可得时，
// 不把它当登录链路的验收。
const { launch } = require('./puppeteer.cjs');

const origin = process.env.GOWP_EDITOR_BASE_URL;
if (!origin) throw new Error('缺少 GOWP_EDITOR_BASE_URL');

// 每种宿主的预览端点与保存端点：预览只能打自己的预览端点。
const MODES = {
    page: { preview: '/workbench/preview', save: /\/api\/page\/draft\/save/, publish: true },
    block: { preview: '/workbench/block/preview', save: /\/admin\/blocks\/save-content/, publish: false, returns: '/admin/blocks' },
    template: { preview: '/workbench/template/preview', save: /\/api\/contenttemplate\/update/, publish: false },
    instance: { preview: '/workbench/template/preview', save: /\/workbench\/instance\/save/, publish: false }
};

const WRITE_PATH = /draft\/save|blocks\/save-content|contenttemplate\/update|\/workbench\/instance\/save|page\/build|page\/publish/;

// 反复撤销同一笔修改，不累计撤销历史；回到同一文档和设备后再比较存活资源。
async function checkEditorRetention(page, writes) {
    const client = await page.createCDPSession();
    await client.send('Performance.enable');
    const initial = await page.evaluate(() => JSON.stringify(window.__wb.doc));
    const start = writes.length;
    const samples = [];
    try {
        for (let round = 1; round <= 75; round++) {
            if (round <= 45) {
                await page.click('#wb-undo');
                await page.waitForFunction(() => window.__wb.doc.root[0].props.text === '你好');
                await page.click('#wb-redo');
            } else {
                // 每次真实复制再删除副本，覆盖组件树、检查器、预览 iframe 的反复装卸。
                await page.evaluate(() => window.__wb.select('n1'));
                await page.keyboard.down('Control');
                await page.keyboard.press('KeyD');
                await page.keyboard.up('Control');
                await page.waitForFunction(() => window.__wb.doc.root.length === 2 && window.__wb.selectedId === window.__wb.doc.root[1].id);
                // 只有结构树或画布持有焦点时，删除快捷键才操作当前选中项。
                await page.waitForNetworkIdle({idleTime: 100});
                await page.waitForFunction(() => {
                    const row = document.querySelector('#wb-tree .wb-node');
                    row?.focus();
                    return !!row && row === document.activeElement;
                });
                await page.keyboard.press('Delete');
            }
            await page.waitForFunction(expected => JSON.stringify(window.__wb.doc) === expected, {}, initial).catch(async error => {
                const state = await page.evaluate(() => ({ doc: window.__wb.doc, selected: window.__wb.selectedId, active: document.activeElement.tagName }));
                throw new Error(`第 ${round} 轮未恢复文档，预期 ${initial}，实际 ${JSON.stringify(state)}。
${error}`);
            });
            if (round > 45) await page.evaluate(() => window.__wb.select('n1'));
            if (round % 5 !== 0) continue;
            await page.waitForNetworkIdle({idleTime: 300});
            for (const device of ['mobile', 'tablet', 'desktop']) {
                await page.click('#wb-device-' + device);
                const state = await page.$eval('#wb-device-' + device, el => {
                    const r = el.getBoundingClientRect();
                    return {pressed: el.getAttribute('aria-pressed'), device: window.__wb.device,
                        hit: document.elementFromPoint(r.x + r.width/2, r.y + r.height/2)?.closest('button')?.id};
                });
                if (state.pressed !== 'true' || state.device !== device) throw new Error(`第 ${round} 轮切换 ${device} 失败：${JSON.stringify(state)}`);
            }
            await page.waitForNetworkIdle({idleTime: 500});
            await client.send('HeapProfiler.collectGarbage');
            const {metrics} = await client.send('Performance.getMetrics');
            const values = Object.fromEntries(metrics.map(m => [m.name, m.value]));
            const sample = {round};
            for (const key of ['JSHeapUsedSize','Nodes','Documents','JSEventListeners']) {
                if (!Number.isFinite(values[key])) throw new Error(`缺少资源指标 ${key}`);
                sample[key] = values[key];
            }
            const {result} = await client.send('Runtime.evaluate', {expression: `document.querySelector('#inspector-panel')`});
            try {
                const {listeners} = await client.send('DOMDebugger.getEventListeners', {objectId: result.objectId, depth: 0});
                const errors = listeners.filter(l => l.type === 'error' && l.useCapture);
                if (errors.length !== 1) throw new Error(`第 ${round} 轮检查器图片错误监听器应为 1 个，实际 ${errors.length}`);
            } finally {
                await client.send('Runtime.releaseObject', {objectId: result.objectId});
            }
            samples.push(sample);
        }
    } finally {
        await client.detach();
    }
    // 每条指标独立输出，避免 go test 将长 JSON 拆成多个事件。
    for (const sample of samples) console.log('EDITOR-RETENTION ' + JSON.stringify(sample));
    // 首轮五次预热；允许浏览器保留一个替换中的画布文档，不允许随每次重绘持续积累。
    const limits = {JSHeapUsedSize: 2 * 1024 * 1024, Nodes: 200, Documents: 1, JSEventListeners: 20};
    for (const [key, limit] of Object.entries(limits)) {
        if (samples.at(-1)[key] - samples[0][key] > limit) throw new Error(`工作台 ${key} 留存超过 ${limit}`);
    }
    if (writes.slice(start).some(req => WRITE_PATH.test(req.url))) throw new Error('撤销重做意外触发持久化');
}

(async () => {
    const browser = await launch({
        headless: true,
        args: ['--no-sandbox', '--disable-gpu', '--disable-background-networking', '--disable-component-update', '--disable-sync', '--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1']
    });
    const results = [];
    try {
        for (const modeName of Object.keys(MODES)) {
            const mode = MODES[modeName];
            for (const width of [1440, 768, 375]) {
                const label = `${modeName}/${width}`;
                const page = await browser.newPage();
                await page.setRequestInterception(true);
                page.on('request', req => req.url().startsWith(origin + '/') || req.url().startsWith('data:') ? req.continue() : req.abort());
                page.setDefaultTimeout(8000);
                const errors = [];
                const writes = [];
                page.on('pageerror', error => errors.push(error.message));
                page.on('console', msg => { if (msg.type() === 'error') errors.push(msg.text()); });
                page.on('response', res => { if (res.status() >= 400) errors.push(res.status() + ' ' + res.url()); });
                page.on('request', req => { if (req.method() === 'POST') writes.push({ url: req.url(), body: req.postData() }); });
                // 原生对话框不应替代工作台的统一确认控件。
                const dialogs = [];
                page.on('dialog', async dialog => { dialogs.push(dialog.message()); await dialog.accept(); });
                await page.setViewport({ width, height: 900, hasTouch: true });
                await page.goto(origin + '/' + modeName, { waitUntil: 'networkidle0' });

                // 等待编辑器装配。
                try {
                    await page.waitForFunction(() => window.__wb && window.__wb.doc && window.__wb.doc.root.length > 0);
                } catch (e) {
                    throw new Error(`${label} 编辑器未装配；控制台：${JSON.stringify(errors.slice(0, 8))}`);
                }

                if (await page.evaluate(() => typeof window.htmx !== 'undefined')) throw new Error(label + ' 加载了 HTMX');

                await page.evaluate(() => {
                    const wb = window.__wb;
                    const placement = document.querySelector('#wb-insert-placement');
                    if (placement.labels.length !== 1 || placement.value !== 'root' ||
                        [...placement.options].slice(1).some(option => !option.disabled)) throw Error('默认落点或标签错误');
                    const diagnostics = document.querySelector('#wb-orphan-diagnostics');
                    if (diagnostics) {
                        const button = diagnostics.querySelector('button');
                        wb.doc.root.push({id:'test-orphan', type:'core.tabs', props:{tabs:[{}]}, children:[]});
                        wb.renderOrphanDiagnostics();
                        if (diagnostics.hidden || !diagnostics.textContent.includes('test-orphan')) throw Error('游离节点未显示');
                        wb.doc.root.pop();
                        wb.renderOrphanDiagnostics();
                        if (!diagnostics.hidden || !button.isConnected) throw Error('诊断按钮未复用');
                    }
                    localStorage.setItem(wb.backupKey(), JSON.stringify({doc:{root:[]}}));
                    wb.maybeOfferBackup();
                    document.querySelector('.wb-backup-banner [data-discard]').click();
                    if (document.querySelector('.wb-backup-banner') || localStorage.getItem(wb.backupKey())) throw Error('备份未清除');
                    const panel = document.querySelector('#inspector-panel');
                    wb.selectedSlot = {slot:'header',ref:'block&1'};
                    wb.renderSlotPanel();
                    const link = panel.querySelector('.wb-slot-card a');
                    if (!link || new URL(link.href).searchParams.get('block') !== 'block&1') throw Error('槽位编辑目标错误');
                    wb.selectedSlot.degradable = true;
                    wb.renderSlotPanel();
                    if (panel.querySelector('.wb-slot-card a') || !panel.querySelector('[data-empty]')) throw Error('失效引用仍显示编辑入口');
                    wb.selectedSlot = null;
                    panel.replaceChildren();
                });

                const preset = await page.evaluate(() => {
                    const nav = document.querySelector('#wb-inspector-navigation')?.content;
                    const product = document.querySelector('#wb-inspector-product').content;
                    const cart = document.querySelector('#wb-inspector-cart').content;
                    if (!product.querySelector('select') || product.querySelectorAll('.wb-seg-btn').length !== 2 ||
                        !cart.querySelector('[data-cart-upgrade][hidden] button')) throw new Error('检查器控件缺失');
                    const content = document.querySelector('#wb-business-preset').content;
                    const form = content.querySelector('form');
                    const submit = content.querySelector('[type=submit]');
                    return {
                        nav:!!nav?.querySelector('[data-wb-nav-create]'),
                        action:form?.getAttribute('action'), submit:submit?.getAttribute('form'),
                        target:form?.dataset.writeTarget, swap:form?.dataset.writeSwap,
                        fields:form && [...new FormData(form).keys()].sort(),
                        choice:!!content.querySelector('[data-preset-choice]'),
                    };
                });
                if (preset.nav !== (modeName === 'page') || !preset.choice || (modeName === 'page'
                    ? (preset.action !== '/api/block/create' || preset.submit !== 'wb-preset-create' || preset.target !== 'result'
                       || preset.swap !== 'innerHTML' || preset.fields.join(',') !== 'category,csrf_token,kind,name,presetKey,presetVersion,projectId,reuseMode')
                    : (preset.action || preset.submit))) throw new Error(label+' 预设权限或字段错误 '+JSON.stringify(preset));

                // 三视口都必须无横向溢出。
                const overflow = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
                if (overflow > 1) {
                    const boxes = await page.evaluate(() => Array.from(document.body.querySelectorAll('*'))
                        .filter(n => n.getBoundingClientRect().right > innerWidth + 1 && n.checkVisibility())
                        .slice(0, 12).map(n => [n.id || n.className, n.getBoundingClientRect().right]));
                    throw new Error(`${label} 横向溢出 ${overflow}px：${JSON.stringify(boxes)}`);
                }

                // 组件库与结构树：工具契约数据（由应用 generated-contracts 注入）必须出现。
                await page.waitForSelector('#wb-palette .wb-palette-item');
                const paletteCount = await page.$$eval('#wb-palette .wb-palette-item', nodes => nodes.length);
                if (paletteCount === 0) throw new Error(`${label} 组件库为空`);

                // 树点击 → 画布选中联动 + 属性面板字段。
                const input = width === 375 ? 'touch' : width === 768 ? 'keyboard' : 'mouse+wheel+keyboard';
                if (input === 'touch') await page.tap('#wb-navigator-toggle');
                else await page.click('#wb-navigator-toggle');
                await page.waitForSelector('#wb-tree .wb-node');
                if (input === 'touch') await page.tap('#wb-tree .wb-node');
                else await page.click('#wb-tree .wb-node');
                await page.waitForFunction(() => window.__wb.selectedId === 'n1');
                await page.waitForSelector('#inspector-panel [data-wb-path="text"]');
                if ((await page.evaluate(() => window.__wb.selectedId)) !== 'n1') {
                    throw new Error(`${label} 画布/树选择未联动`);
                }

                await page.$eval('#wb-insert-placement', select => {
                    const [,inside,before,after] = select.options;
                    if (!inside.disabled || before.disabled || after.disabled || before.label === before.textContent)
                        throw Error('选中文本组件后落点或选项名称不正确');
                });

                // 真实输入：1440 鼠标+滚轮+键盘；768 键盘；375 触摸点击。
                const target = '#inspector-panel [data-wb-path="text"]';
                if (input === 'mouse+wheel+keyboard') {
                    await page.mouse.wheel({ deltaY: 240 });
                    await page.focus(target);
                    await page.keyboard.down('Control');
                    await page.keyboard.press('KeyA');
                    await page.keyboard.up('Control');
                    await page.keyboard.type('新的正文');
                    await page.keyboard.press('Tab');
                } else if (input === 'keyboard') {
                    await page.focus(target);
                    await page.keyboard.down('Control');
                    await page.keyboard.press('KeyA');
                    await page.keyboard.up('Control');
                    await page.keyboard.type('键盘输入');
                    await page.keyboard.press('Tab');
                } else {
                    const box = await page.$eval(target, el => { const r = el.getBoundingClientRect(); return { x: r.x + r.width / 2, y: r.y + r.height / 2 }; });
                    await page.touchscreen.tap(box.x, box.y);
                    await page.$eval(target, el => {
                        el.value = '触摸输入';
                        el.dispatchEvent(new Event('change', { bubbles: true }));
                    });
                }
                await page.waitForFunction(() => {
                    const node = window.__wb.doc.root[0];
                    return node.props.text === '新的正文' || node.props.text === '键盘输入' || node.props.text === '触摸输入';
                });

                // 撤销 / 重做。
                if (await page.$eval('#wb-undo', el => el.disabled)) throw new Error(`${label} 修改后撤销按钮仍禁用`);
                await page.click('#wb-undo');
                await page.waitForFunction(() => window.__wb.doc.root[0].props.text === '你好');
                await page.click('#wb-redo');
                await page.waitForFunction(() => {
                    const t = window.__wb.doc.root[0].props.text;
                    return t === '新的正文' || t === '键盘输入' || t === '触摸输入';
                });

                // 预览不允许写：刷新画布会提交预览表单，但除本宿主预览端点外不得出现任何写请求，
                // 也不得改变文档版本。
                if (modeName === 'page' && width === 1440) await checkEditorRetention(page, writes);
                const versionBeforePreview = await page.evaluate(() => window.__wb.draftVersion);
                const beforePreview = writes.length;
                const currentText = await page.evaluate(() => window.__wb.doc.root[0].props.text);
                // 先挂监听再触发：预览是 iframe 表单提交，帧里的旧内容会让「等旧文本」立刻返回。
                const previewRequest = page.waitForRequest(
                    req => req.method() === 'POST' && req.url().includes(mode.preview),
                    { timeout: 6000 });
                await page.evaluate(() => window.__wb.flushCanvas());
                // sandbox 不允许宿主直接读取预览 DOM，在该次请求对应的帧内核对回显。
                const request = await previewRequest;
                const payload = new URLSearchParams(request.postData());
                const idKey = modeName === 'instance' ? 'instance' : 'id';
                const entity = modeName === 'template' || modeName === 'instance';
                const expected = { [idKey]: {page:'p1',block:'b1',template:'t1',instance:'i1'}[modeName],
                    projectId: 'proj', lang: 'zh-CN', csrf_token: 'csrf-test', editor: '1' };
                if (entity) Object.assign(expected, {entityType:'product', entityId:'e1'});
                for (const [key, value] of Object.entries(expected)) {
                    if (payload.getAll(key).length !== 1 || payload.get(key) !== value) throw new Error(label + ' 预览字段 ' + key + '=' + payload.get(key));
                }
                if (payload.has(idKey === 'id' ? 'instance' : 'id') || payload.has('expectedVersion') === entity || !payload.get('draftDocument')) {
                    throw new Error(label + ' 预览提交范围错误');
                }
                const frame = request.frame();
                await frame.waitForFunction(text => {
                    const body = document.body;
                    return body && body.textContent.includes('预览正文') && body.textContent.includes(text);
                }, { timeout: 6000 }, currentText);
                const previewWrites = writes.slice(beforePreview);
                const stray = previewWrites.filter(w => !w.url.includes(mode.preview) || WRITE_PATH.test(w.url));
                if (stray.length) throw new Error(`${label} 预览触发了写入：${JSON.stringify(stray.map(w => w.url))}`);
                if ((await page.evaluate(() => window.__wb.draftVersion)) !== versionBeforePreview) {
                    throw new Error(`${label} 预览改变了草稿版本`);
                }

                // 保存冲突：每个视口开始新一代，第一次 409。
                // 实例宿主按业务语义弹 confirm「转为独立文档」并自动重试；
                // 其余宿主进入错误态保留输入，由作者再点一次保存。
                await page.evaluate(() => fetch('/qa/reset', { method: 'POST' }));
                if (modeName === 'instance') {
                    await page.click('#wb-save-draft');
                    const confirm = 'dialog.wb-confirm[open]';
                    await page.waitForSelector(confirm);
                    const message = await page.$eval(confirm, el => el.textContent);
                    if (!message.includes('转为独立文档')) throw new Error(label + ' 未提示独立文档冲突');
                    if (width === 768) await page.keyboard.press('Escape');
                    else await page.click(confirm + ' .wb-confirm-cancel');
                    await page.waitForFunction(() => !window.__wb.busy && !document.querySelector('dialog.wb-confirm[open]'));
                    const attempts = writes.filter(w => mode.save.test(w.url));
                    if (attempts.length !== 1 || /"confirmDetach":true/.test(attempts[0].body)) throw new Error(label + ' 取消时意外确认分离');
                    if (await page.evaluate(() => window.__wb.doc.root[0].props.text) !== currentText) throw new Error(label + ' 取消后输入丢失');
                    await page.click('#wb-save-draft');
                    await page.waitForSelector(confirm);
                    await page.click(confirm + ' .wb-confirm-ok');
                    try {
                        await page.waitForFunction(() => window.__wb && window.__wb.saveState === 'saved' && !window.__wb.busy);
                    } catch (e) {
                        const dbg = await page.evaluate(() => ({ saveState: window.__wb && window.__wb.saveState, busy: window.__wb && window.__wb.busy }));
                        throw new Error(label + ' 实例冲突未按确认重试 ' + JSON.stringify(dbg) + ' dialogs=' + JSON.stringify(dialogs));
                    }
                    if (dialogs.length !== 0) {
                        throw new Error(`${label} 实例 409 不应弹原生确认：${JSON.stringify(dialogs)}`);
                    }
                    const retry = writes.filter(w => mode.save.test(w.url)).pop();
                    if (!retry || !/"confirmDetach":true/.test(retry.body || '')) {
                        throw new Error(`${label} 确认后重试未带 confirmDetach`);
                    }
                    if (await page.$('#wb-alert[data-scope=save]:not([hidden])')) throw new Error(label + ' 保存重试成功后仍显示错误');
                        if ((await page.evaluate(() => window.__wb.draftVersion)) !== 2) throw new Error(`${label} 实例保存后版本未更新`);
                } else {
                    await page.click('#wb-save-draft');
                    if (modeName !== 'block') {
                        const dialog = 'dialog.wb-conflict-dialog[open]';
                        await page.waitForSelector(dialog);
                        const message = await page.$eval(dialog, el => el.textContent);
                        if (!message.includes('版本冲突')) throw new Error(label + ' 未提示版本冲突');
                        if (width === 768) await page.keyboard.press('Escape');
                        else await page.click(dialog + ' button:first-child');
                        await page.waitForFunction(() => !window.__wb.busy && !document.querySelector('.wb-conflict-dialog'));
                    }
                    try {
                        await page.waitForFunction(() => window.__wb && window.__wb.saveState === 'error', { timeout: 5000 });
                    } catch (e) {
                        const dbg = await page.evaluate(() => ({ saveState: window.__wb && window.__wb.saveState, busy: window.__wb && window.__wb.busy, notice: window.__wb && window.__wb.notice }));
                        throw new Error(label + ' 首次保存未进入错误态 ' + JSON.stringify(dbg));
                    }
                    const conflictText = await page.$eval('#wb-alert[data-scope=save]:not([hidden]) [role=alert]', el => el.textContent);
                    // 区块保存消费 HTML，只以状态码提示；其他宿主保留 JSON message。
                    const expectedConflict = mode.returns ? /保存失败（HTTP 409）/ : /版本冲突/;
                    if (!expectedConflict.test(conflictText)) throw new Error(`${label} 冲突后错误文案未保留: ${conflictText}`);
                    const retained = await page.evaluate(() => window.__wb.doc.root[0].props.text);
                    if (!['新的正文', '键盘输入', '触摸输入'].includes(retained)) throw new Error(`${label} 冲突后输入丢失`);
                    if (mode.returns) {
                        // 块宿主保存必须真实回跳：这条链路正是「工具 saveDraft → 应用 afterSave」的参数契约。
                        // 回跳是整页导航，必须与点击同时等待，不能在旧上下文里等 location。
                        const navigated = page.waitForNavigation({ waitUntil: 'domcontentloaded', timeout: 8000 });
                        await page.click('#wb-save-draft');
                        await navigated;
                        const landed = new URL(page.url()).pathname;
                        if (landed !== mode.returns) throw new Error(`${label} 块保存未回跳：${landed}`);
                    } else {
                        await page.click('#wb-save-draft');
                        await page.waitForFunction(() => window.__wb && window.__wb.saveState === 'saved').catch(async error => {
                            const status = await page.evaluate(() => ({state:window.__wb.saveState,busy:window.__wb.busy,notice:window.__wb.notice,version:window.__wb.draftVersion}));
                            throw new Error(label + ' 重试保存未完成 ' + JSON.stringify({status,errors,attempts:writes.filter(w=>mode.save.test(w.url)).length}) + ' ' + error.message);
                        });
                        if (await page.$('#wb-alert[data-scope=save]:not([hidden])')) throw new Error(label + ' 保存重试成功后仍显示错误');
                        if ((await page.evaluate(() => window.__wb.draftVersion)) !== 2) throw new Error(`${label} 保存后版本未更新`);
                    }
                }

                // 发布失败（仅页面宿主有发布入口）：保存成功但构建失败，按钮恢复且错误提示保留。
                if (mode.publish) {
                    await page.click('#wb-publish');
                    await page.waitForSelector('.wb-confirm-ok');
                    await page.click('.wb-confirm-ok');
                    await page.waitForFunction(() => window.__wb && window.__wb.saveState === 'error');
                    await page.waitForFunction(() => !window.__wb.busy);
                    const publishText = await page.$eval('#wb-alert[data-scope=publish]:not([hidden]) [role=alert]', el => el.textContent);
                    if (!/构建失败|失败/.test(publishText)) throw new Error(`${label} 发布失败未反馈: ${publishText}`);
                }

                const realErrors = errors.filter(e => /Uncaught|TypeError|ReferenceError|SyntaxError/.test(e));
                if (realErrors.length) throw new Error(`${label} 控制台错误: ${realErrors.join(' | ')}`);
                results.push({ mode: modeName, width, input, writes: writes.length });
                await page.close();
            }
        }
        console.log('EDITOR-BROWSER-OK');
        console.log(JSON.stringify(results));
    } finally {
        await browser.close();
    }
})().catch(err => {
    console.error('EDITOR-BROWSER-FAILED', err && err.stack || err);
    process.exit(1);
});
