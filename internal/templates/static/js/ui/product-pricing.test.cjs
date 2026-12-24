const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');

// 定价页的试算结果现在由 Jet 片段返回，不再有前端 JSON→DOM 处理器。
test('定价页通过原生表单试算，独立操作确认后应用', () => {
    const template = fs.readFileSync(__dirname + '/../../../admin/product/product_pricing.html', 'utf8');
    assert.match(template, /<form\b[^>]*method="post"[^>]*action='{{safeURL\(canPreview \? "\/api\/product\/pricing\/preview" : "\/api\/product\/pricing\/apply"\)}}'[^>]*data-write-target="result"/);
    assert.match(template, /<button\b[^>]*formaction="\/api\/product\/pricing\/apply"[^>]*>/);
    assert.doesNotMatch(template, /data-write-handler/);
    assert.doesNotMatch(template, /data-write-url=/);
    assert.ok(!fs.existsSync(__dirname + '/product-pricing.js'), '不应保留 JSON→DOM 定价脚本');
});
