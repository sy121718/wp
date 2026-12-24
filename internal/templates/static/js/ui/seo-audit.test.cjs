const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');

// 体检结果改由 Jet 片段渲染：页面只声明表单与结果区，不再有 JSON→DOM 解释器。
test('SEO 体检页使用 原生表单与 Jet 片段，不保留 JSON 解释器', () => {
    const page = fs.readFileSync(__dirname + '/../../../admin/analytics/seo.html', 'utf8');
    assert.match(page, /<form\b[^>]*method="post" action="\/api\/publication\/seo-audit"[^>]*>/);
    assert.match(page, /data-write-target="result" data-write-swap="innerHTML"/);
    assert.match(page, /data-seo-audit-result data-write-result/);
    for (const gone of ['data-write-url', 'data-write-handler', 'data-write-latest', 'seo-audit-dictionary']) {
        assert.ok(!page.includes(gone), '页面仍残留 ' + gone);
    }
    assert.ok(!fs.existsSync(__dirname + '/seo-audit.js'), '不应保留 JSON→DOM 体检脚本');

    const fragment = fs.readFileSync(__dirname + '/../../../admin/analytics/components/seo_audit_result.html', 'utf8');
    for (const state of ['data-seo-audit-state="empty"', 'data-seo-audit-state="clean"', 'data-seo-audit-state="issues"']) {
        assert.ok(fragment.includes(state), '结果片段缺少档位 ' + state);
    }
    // 问题结论是完整参数句：词条 key + 具名参数由 Jet 取词，前端不再拼接碎句。
    assert.match(fragment, /t\("seoIssues",[^)]*map\("scanned",\s*result\.Scanned,\s*"count",\s*result\.Count\)\)/, '问题档应使用完整参数句');
});
