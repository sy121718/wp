// workbench_lang.ts — 工作台顶栏语种切换：选择后带 lang 查询参数整页重新进入。
(function () {
    'use strict';
    var select = document.getElementById('wb-lang') as HTMLSelectElement | null;
    if (!select) return;
    var selectEl = select;
    selectEl.addEventListener('change', function () {
        var url = new URL(window.location.href);
        url.searchParams.set('lang', selectEl.value);
        window.location.assign(url.toString());
    });
})();
