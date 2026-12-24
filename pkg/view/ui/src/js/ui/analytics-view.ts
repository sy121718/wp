/* analytics-view.js — 把「当前看哪一维」同步进页面里要带 view 的 GET 表单。
 *
 * 时间筛选与工程选择通过隐藏域提交当前维度。tabs.ts 在选中态更新后
 * 广播 wbui:tabs-change，这里只订阅事件，点击、键盘与跳转共用同一套行为。
 *
 * 视图状态的唯一来源仍是标签自己（aria-controls / id），Go 侧不派生。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var ui = (global.WBUI = (global.WBUI as WBUIRuntime | undefined) || ({} as WBUIRuntime));
    if (ui.analyticsView) { return; }

    var INPUT_SEL = '[data-view-input]';

    /* 从标签取视图名：优先 aria-controls="an-panel-paths"，退化用 id="an-tab-paths"。
       两者都没有返回空串 —— 宁可不写，也不把无关标签的文本当 view 塞进表单。 */
    function viewOf(tab: Element | null): string {
        if (!tab || !tab.getAttribute) { return ''; }
        var m = /-panel-(.+)$/.exec(tab.getAttribute('aria-controls') || '');
        if (m) { return m[1]; }
        m = /-tab-(.+)$/.exec(tab.getAttribute('id') || '');
        return m ? m[1] : '';
    }

    /* 写进所有声明过 data-view-input 的隐藏域，返回写入个数。 */
    function sync(doc: Document | null, view: string): number {
        if (!doc || !view) { return 0; }
        var inputs = doc.querySelectorAll<HTMLInputElement>(INPUT_SEL);
        for (var i = 0; i < inputs.length; i++) { inputs[i].value = view; }
        return inputs.length;
    }

    /* 事件 detail 里直接给 tab / panel，避免再查一次 aria-selected。
       万一没有 detail（老页面或手动派发），退回读当前选中态。 */
    function syncFromEvent(doc: Document | null, tab: Element | null): number {
        if (!doc || !tab) { return 0; }
        return sync(doc, viewOf(tab));
    }

    function selectedTab(doc: Document): Element | null {
        var tabs = doc.querySelectorAll<HTMLElement>('[data-tabs] [role="tab"]');
        for (var i = 0; i < tabs.length; i++) {
            if (tabs[i].getAttribute('aria-selected') === 'true') { return tabs[i]; }
        }
        return null;
    }

    function bind(doc: Document | null): boolean {
        if (!doc || !doc.addEventListener) { return false; }
        doc.addEventListener('wbui:tabs-change', function (e) {
            var tab = (e as CustomEvent<{ tab?: Element }>).detail?.tab;
            if (tab) { sync(doc, viewOf(tab)); }
        });
        return true;
    }

    ui.analyticsView = { viewOf: viewOf, sync: sync, syncFromEvent: syncFromEvent, selectedTab: selectedTab, bind: bind };

    // 老环境可能没有 querySelectorAll；静态类型里它总在，用 Partial 探测保留这道判断。
    var probe: Partial<Document> = global.document;
    if (probe.querySelectorAll) {
        bind(global.document);
        // 首屏：标签由服务端按 ?view= 选中，这里按 DOM 现状对齐一次。
        var first = selectedTab(global.document);
        if (first) { sync(global.document, viewOf(first)); }
    }
})((typeof window !== 'undefined' ? window : globalThis) as WBUIGlobalHost);
