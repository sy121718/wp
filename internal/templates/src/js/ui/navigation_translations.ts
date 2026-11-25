/* 导航译文表单 → 结构化行数组；发送、CSRF 与失败区交给 write-base 基座。
   行是真正的结构化输入（context/hash/target 三元组），明确按 JSON 提交。 */
(function (global: WBUITemplatesHost) {
    'use strict';
    var ui = global.WBUI as WBUIRuntime | undefined;
    if (!ui || !ui.writeBase || typeof ui.writeBase.registerPayloadBuilder !== 'function') { return; }

    /** 一条译文行的固定字段（只允许这三列）。 */
    type NavTranslationRow = import('./application-json.generated.js').TranslationWriteRow;
    type NavigationTranslationsReq = import('./application-json.generated.js').NavigationTranslationsReq;

    ui.writeBase.registerPayloadBuilder('navigation-translations', function (form: HTMLFormElement) {
        var fields = new FormData(form);
        var rows: NavTranslationRow[] = [];
        form.querySelectorAll<HTMLElement>('.nav-tr-row').forEach(function (row) {
            var item: NavTranslationRow = {context: '', hash: '', target: ''};
            row.querySelectorAll<HTMLInputElement>('input[name]').forEach(function (node) {
                var name = node.getAttribute('name');
                // 只认三元组的列，其余具名输入（如按钮标记）不进入请求对象。
                if (name === 'context' || name === 'hash' || name === 'target') { item[name] = node.value; }
            });
            rows.push(item);
        });
        return {
            action: 'translations',
            lang: String(fields.get('lang') || ''),
            project: String(fields.get('project') || ''),
            rows: rows
        } satisfies NavigationTranslationsReq;
    });
})(window as WBUITemplatesHost);
