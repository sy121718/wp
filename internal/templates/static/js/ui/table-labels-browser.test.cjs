const { test } = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || path.join(require('node:os').homedir(), '.dsh/profiles/desktop/node_modules/puppeteer-core'));

test('表格标签沿实际列生成，重扫保留显式值并隔离嵌套表格', async () => {
    const browser = await puppeteer.launch({ executablePath: process.env.GOWP_CHROME || '/usr/bin/google-chrome', headless: true });
    try {
        const page = await browser.newPage();
        const errors = [];
        page.on('pageerror', e => errors.push(e.message));
        await page.setViewport({ width: 390, height: 840 });
        await page.setContent(`<section class="list-card">
          <table class="data-table">
            <thead><tr><th class="col-check">全选</th><th>名称</th><th> 价 &amp; 税 </th><th>备注</th></tr></thead>
            <tbody><tr id="row"><td class="col-check"></td><td data-label="货品">苹果</td><td>30</td><td data-label="">半价</td></tr></tbody>
          </table>
          <table data-list-view-table class="custom">
            <thead><tr><th>仓库</th><th>库存</th></tr></thead>
            <tbody>
              <tr id="outer"><td>广州</td><td>
                <table data-list-view-table><thead><tr><th>编号</th></tr></thead>
                <tbody><tr id="inner"><td>1</td></tr><tr id="empty"><td colspan="1">空</td></tr></tbody></table>
              </td></tr>
            </tbody>
          </table>
        </section>
        <table data-list-view-table><thead><tr><th colspan="2">组合</th><th>状态</th></tr></thead>
          <tbody><tr id="group"><td>A</td><td>B</td><td>正常</td></tr></tbody>
          <tbody><tr id="span"><td rowspan="2">C</td><td>D</td><td>E</td></tr><tr id="tail"><td>F</td><td>G</td></tr></tbody>
        </table>`);
        for (const name of ['_util', 'table-labels', 'index']) {
            await page.addScriptTag({ path: path.join(__dirname, '../../../../../pkg/view/ui/assets/js/ui', name + '.js') });
        }
        const results = await page.evaluate(() => {
            const labels = id => Array.from(document.getElementById(id).cells, c => c.getAttribute('data-label'));
            const scan = el => document.dispatchEvent(new CustomEvent('wb:rescan', { detail: { el } }));
            const initial = ['row', 'outer', 'inner', 'empty', 'group', 'span', 'tail'].map(labels);
            const table = document.querySelector('table');
            const header = table.tHead.rows[0];
            const row = document.getElementById('row');
            header.cells[2].textContent = '库存';
            scan(header);
            const renamed = labels('row');
            row.cells[2].dataset.label = '单价';
            header.cells[2].textContent = '数量';
            scan(table);
            const manual = labels('row');
            const body = table.tBodies[0];
            body.insertAdjacentHTML('beforeend', '<tr id="added"><td class="col-check"></td><td>香蕉</td><td>2</td><td>折扣</td></tr>');
            const added = body.rows[1];
            scan(added);
            const appended = labels('added');
            header.deleteCell(1);
            for (const r of body.rows) r.deleteCell(1);
            scan(table);
            scan(table);
            return { initial, renamed, manual, appended, fewer: labels('added') };
        });
        assert.deepEqual(errors, []);
        assert.deepEqual(results.initial, [
            [null, '货品', '价 & 税', ''], ['仓库', '库存'], ['编号'], [null],
            [null, null, '状态'], [null, null, null], [null, null]
        ]);
        assert.deepEqual(results.renamed, [null, '货品', '库存', '']);
        assert.deepEqual(results.manual, [null, '货品', '单价', '']);
        assert.deepEqual(results.appended, [null, '名称', '数量', '备注']);
        assert.deepEqual(results.fewer, [null, '数量', '备注']);
    } finally {
        await browser.close();
    }
});
