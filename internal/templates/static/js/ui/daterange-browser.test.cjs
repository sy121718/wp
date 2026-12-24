const { test } = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || path.join(require('node:os').homedir(), '.dsh/profiles/desktop/node_modules/puppeteer-core'));
const ui = path.join(__dirname, '../../../../..', 'pkg/view/ui/assets/js/ui');

test('日期区间在手动销毁、范围卸载、克隆和表单重置后保留原生结构与单次提交', async () => {
    const browser = await puppeteer.launch({ executablePath: process.env.GOWP_CHROME || '/usr/bin/google-chrome', headless: true });
    try {
        const page = await browser.newPage();
        await page.setContent(`<form><div data-wb-daterange>
            <label>起</label><input type="date" name="from" tabindex="2" aria-hidden="false">
            <span data-wb-sep-toggle>~</span><input type="date" name="to">
            <div class="wbd-presets" data-wb-presets hidden><button type="button" data-preset="today">今天</button></div>
        </div></form>`);
        for (const file of ['_util.js', 'daterange.js']) await page.addScriptTag({ path: path.join(ui, file) });
        const result = await page.evaluate(async () => {
            const form = document.forms[0], root = form.firstElementChild;
            const original = root.querySelector('[data-preset]');
            const create = WBUI.daterange.create;
            let commits = 0;
            root.addEventListener('wb:daterange:commit', () => commits++);
            const first = create(root);
            const clone = root.cloneNode(true);
            document.body.append(clone);
            const other = create(clone);
            first.destroy();
            const restored = () => !root.querySelector('.wbd-pop, .wbd-trigger, .wbd-native')
                && !root.querySelector('[data-wb-sep-toggle]').hidden && !root.querySelector('label').id
                && form.elements.from.tabIndex === 2 && form.elements.from.getAttribute('aria-hidden') === 'false'
                && root.querySelector('[data-wb-presets]')?.hidden && root.querySelector('[data-preset]') === original;
            const manual = restored();
            first.trigger.click();
            first.open();
            const detached = first.pop.hidden && !root.classList.contains('is-open');
            const second = create(root);
            first.destroy();
            const once = create(root) === second && root.querySelectorAll('.wbd-trigger').length === 1;
            second.open();
            second.pop.querySelector('[data-preset]')?.click();
            const values = new FormData(form);
            const range = !!values.get('from') && values.get('from') === values.get('to');
            form.reset();
            await new Promise(resolve => setTimeout(resolve, 10));
            const reset = form.elements.from.value === '' && !second.trigger.classList.contains('has-value');
            WBUI.dispose(form);
            const automatic = restored();
            const third = create(root);
            third.open();
            third.pop.querySelector('[data-preset]')?.click();
            const independent = other.pop.querySelectorAll('[data-preset]').length === 1
                && clone.querySelector('input').value === '' && other.trigger.getAttribute('aria-labelledby') !== third.trigger.getAttribute('aria-labelledby');
            return { manual, detached, once, range, reset, automatic, commits, independent };
        });
        assert.deepEqual(result, { manual: true, detached: true, once: true, range: true, reset: true, automatic: true, commits: 2, independent: true });
    } finally {
        await browser.close();
    }
});
