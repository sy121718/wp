/* 进度只统计在途请求，按钮锁、提示与错误区由发起请求的控件持有。 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = (global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime);
    global.WBUI = WBUI;
    WBUI.controls = WBUI.controls || [];

    // 入口只加载一次；重复加载不再叠第二套监听。
    if (WBUI.requestProgress) { return; }
    WBUI.requestProgress = {};

    var document = global.document;
    var inflight = 0;
    // 进度节点按需查询：局部替换或后插入的壳也能被找到。
    function bar(): HTMLElement | null { return document.querySelector<HTMLElement>('[data-request-progress]'); }

    function setBar(on: boolean) {
        var node = bar();
        if (!node) { return; }
        if (on) { node.removeAttribute('hidden'); } else { node.setAttribute('hidden', ''); }
    }

    function startProgress() {
        if (++inflight === 1) setBar(true);
    }

    function endProgress() {
        inflight = Math.max(0, inflight - 1);
        if (!inflight) setBar(false);
    }

    document.addEventListener('wb:request-start', startProgress);
    document.addEventListener('wb:request-end', endProgress);
})(window as WBUIGlobalHost);
