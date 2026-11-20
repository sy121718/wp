/* ui/index.js — 原始控件基座入口（后台页面直接引用；前台由构建期内联）。
 *
 * 职责：加载控件实现、DOM 就绪后扫描、**DOM 变化后重扫**。
 * 新增控件：写 ui/<control>.js，在里面 WBUI.register(init)，并加进加载列表。
 *
 * 重扫机制：MutationObserver 而不是 htmx 事件。
 *
 * 为什么换掉：`document.addEventListener('htmx:after:swap', …)` 让「控件增强」这件事
 * 依赖 htmx 存在 —— 而 htmx 只是**换入内容的一种方式**（还有 drawer 克隆模板、
 * modal 注入 HTML、控件自己 replaceChildren）。那些路径不派发 htmx 事件，于是新内容
 * 里的控件全部失效，且不报错。
 *
 * MutationObserver 覆盖所有路径：只要节点进了文档，就重扫那棵子树。
 * htmx 事件仍保留为一条**可选**的立即触发路径 —— 它比 MutationObserver 早一个微任务，
 * 能让 htmx 换入的控件在首帧就是增强态（避免「先看到原生 select，再跳成自绘」）。
 * 没有 htmx 时那条监听不会注册，其余逻辑不受影响。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = (global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime);
    global.WBUI = WBUI;
    WBUI.controls = WBUI.controls || [];

    function scan(el: ParentNode) {
        if (WBUI.scan) { WBUI.scan(el || document); }
    }

    global.WBUI.ready(function () { scan(document); });

    // ── 主路径：MutationObserver ────────────────────────────────────────────
    //
    // 合并同一轮的新增扫描与移除销毁，避免一段片段的多条 mutation 重复处理控件。
    var queue: Element[] = [], removed: Element[] = [];
    var scheduled = false;

    function flush() {
        scheduled = false;
        var detached = removed;
        removed = [];
        // 等本轮 DOM 操作结束再判断：移到其他父节点的控件仍应保留实例。
        detached.forEach(function (el) {
            if (!el.isConnected) WBUI.dispose(el);
        });
        var batch = queue;
        queue = [];
        // 去重：被祖先覆盖的节点不再单独扫。
        var roots: Element[] = [];
        batch.forEach(function (el) {
            if (!el.isConnected) { return; }
            for (var i = 0; i < roots.length; i++) {
                if (roots[i].contains(el)) { return; }
            }
            roots.push(el);
        });
        roots.forEach(scan);
    }

    function observe() {
        var MO = global.MutationObserver || global.WebKitMutationObserver;
        if (!MO) { return; }
        var mo = new MO(function (mutations) {
            for (var i = 0; i < mutations.length; i++) {
                var added = mutations[i].addedNodes;
                for (var j = 0; j < added.length; j++) {
                    var addedNode = added[j];
                    if (addedNode.nodeType === 1) { queue.push(addedNode as Element); }
                }
                var deleted = mutations[i].removedNodes;
                for (var k = 0; k < deleted.length; k++) {
                    var removedNode = deleted[k];
                    if (removedNode.nodeType === 1) { removed.push(removedNode as Element); }
                }
            }
            if ((queue.length || removed.length) && !scheduled) {
                scheduled = true;
                Promise.resolve().then(flush);
            }
        });
        mo.observe(document.documentElement, { childList: true, subtree: true });
    }

    global.WBUI.ready(observe);

    // ── 可选加速：htmx 换入时立即扫（比上面早一个微任务）────────────────────
    //
    // 不存在也不影响：没有 htmx 时这段不注册，MutationObserver 仍然会扫到。
    // htmx 4 的事件名是冒号分段（afterSwap → after:swap）。
    document.addEventListener('htmx:after:swap', function (e) {
        var target = e.target;
        // 交换事件的 target 是换入的元素；拿不到元素时退回整页扫描。
        scan(target instanceof Element ? target : document);
    });
})(window as WBUIGlobalHost);
