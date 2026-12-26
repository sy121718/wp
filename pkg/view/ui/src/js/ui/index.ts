/* ui/index.js — 原始控件基座入口（后台页面直接引用；前台由构建期内联）。
 *
 * 职责：加载控件实现、DOM 就绪后扫描、**DOM 变化后重扫**。
 * 新增控件：写 ui/<control>.js，在里面 WBUI.register(init)，并加进加载列表。
 *
 * 交换后立即扫描换入的区域，MutationObserver 覆盖其他 DOM 操作。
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
        const detached = removed, added = queue;
        removed = [];
        queue = [];
        // 按最终父链去重，不依赖父子节点入队的先后顺序。
        for (const el of roots(detached)) {
            if (!el.isConnected) WBUI.dispose(el);
        }
        for (const el of roots(added)) {
            if (el.isConnected) scan(el);
        }
    }

    function* roots(batch: Element[]) {
        const pending = new Set(batch);
        for (const el of pending) {
            let parent = el.parentElement;
            while (parent && !pending.has(parent)) parent = parent.parentElement;
            if (!parent) yield el;
        }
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

    document.addEventListener('wb:rescan', function (e) {
        const el = (e as CustomEvent<WBRescanDetail>).detail?.el;
        if (el?.isConnected) scan(el);
    });
})(window as WBUIGlobalHost);
