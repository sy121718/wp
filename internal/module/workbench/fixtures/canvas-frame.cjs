const assert = require('node:assert/strict');

async function canvasFrame(page) {
    const element = await page.waitForSelector('#wb-canvas');
    const frame = await element.contentFrame();
    assert.ok(frame, '画布帧存在');
    return frame;
}

// 画布隔离，工具状态和组件 DOM 分别在对应文档中观察。
async function canvasReady(page, ...selectors) {
    const frame = await canvasFrame(page);
    await frame.waitForFunction(list => list.every(s => document.querySelector(s)), {}, selectors);
    await page.waitForFunction(() => !!window.__wb && !window.__wb._geometryPendingPatch &&
        !document.querySelector('#wb-canvas').dataset.geometryValidating);
    return frame;
}

// 桌面画布按容器内容区铺满。按父级独立测量，不从被测 iframe 反推期望值。
async function desktopWidth(page) {
    const width = await page.$eval('[data-wb-viewport-shell]', el => {
        const css = getComputedStyle(el);
        return Math.round(el.clientWidth - parseFloat(css.paddingLeft) - parseFloat(css.paddingRight));
    });
    assert.ok(width > 0, '桌面画布有可用宽度');
    return width;
}

async function deviceState(page, device, width) {
    await page.waitForFunction(d => window.__wb?.device === d, {}, device);
    const frame = await canvasFrame(page);
    const expected = device === 'desktop' ? await desktopWidth(page) : width;
    await frame.waitForFunction(w => innerWidth === w, {timeout: 3200}, expected);
    const state = await page.evaluate(() => ({device: window.__wb.device, shell: innerWidth}));
    const actual = await frame.evaluate(() => innerWidth);
    assert.equal(actual, expected, device + ' 画布视口宽度');
    return {...state, width: actual};
}

async function tabAfterSkip(page) {
    await page.keyboard.press('Tab');
    if (await page.evaluate(() => document.activeElement?.matches('a[href="#main-content"]'))) {
        await page.keyboard.press('Tab');
    }
}
// 收起的 details 内控件可能仍能取得矩形，但点击会落到下一组。
// 从外到内真实点击标题展开，最后将控件放到滚动区域中部。
async function revealControl(handle) {
    const closed = await handle.evaluateHandle(el => {
        let outer = null;
        for (let p = el.parentElement; p; p = p.parentElement) {
            if (p.matches('details:not([open])')) outer = p;
        }
        return outer?.querySelector(':scope > summary') || null;
    });
    const summary = closed.asElement();
    if (summary) {
        await summary.click();
        assert.equal(await summary.evaluate(el => el.parentElement.open), true, '检查器分组已展开');
        return revealControl(handle);
    }
    await handle.evaluate(el => el.scrollIntoView({block:'center', behavior:'instant'}));
    return handle;
}
module.exports = {revealControl, canvasFrame, canvasReady, desktopWidth, deviceState, tabAfterSkip};
