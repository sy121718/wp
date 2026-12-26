/* ui/icons-loader.js — 图标库按需加载的唯一入口。
 *
 * /static/js/icons.js 是约 749KB 的图标数据表，只有图标消费者才需要。
 * 所有控件与编辑器模块统一调用 WBUI.ensureIcons()：
 *   · 首次真实需求才注入脚本；并发调用共享同一个 Promise；
 *   · 失败后清空 Promise，下一次需求会重试；
 *   · 成功后广播 wb:icons-ready，供无法 await 的旧调用点补渲染。
 *
 * 脚本 URL 必须带当前资产版本（页面 meta 显式注入或已有静态资源标签的 ?v=），
 * 否则静态缓存中间件只会按 no-cache 处理，同一版本号下也无法复用 immutable 缓存。
 */
(function (global: WBUIGlobalHost) {
    'use strict';
    const uiWords = globalThis.document?.getElementById?.('words-ui')?.dataset;

    var WBUI = (global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime);
    global.WBUI = WBUI;

    // 0=未开始 1=加载中 2=就绪 3=失败
    var state = 0;
    var pending: Promise<WBControlIconsApi | undefined> | null = null;

    function iconsReady(): boolean {
        var icons = global.WPIcons;
        return !!(icons && typeof (icons as WBControlIconsApi).picker === 'function');
    }

    function ensureIcons(): Promise<WBControlIconsApi | undefined> {
        if (iconsReady()) {
            state = 2;
            return Promise.resolve(global.WPIcons as WBControlIconsApi);
        }
        if (pending) { return pending; }
        state = 1;
        pending = new Promise(function (resolve, reject) {
            var script = document.createElement('script');
            script.src = WBUI.assetURL('/static/js/icons.js');
            script.async = true;
            script.onload = function () {
                if (!iconsReady()) {
                    state = 3;
                    pending = null;
                    reject(new Error('图标库加载完成但缺少 WPIcons.picker'));
                    return;
                }
                state = 2;
                resolve(global.WPIcons as WBControlIconsApi);
                try {
                    document.dispatchEvent(new CustomEvent('wb:icons-ready'));
                } catch (e) { /* 事件失败不影响已就绪的图标库 */ }
            };
            script.onerror = function () {
                state = 3;
                pending = null;
                reject(new Error((uiWords?.uiIconFail || '图标库加载失败')));
            };
            document.head.appendChild(script);
        });
        return pending;
    }

    WBUI.ensureIcons = ensureIcons;
    WBUI.iconsReady = iconsReady;
    Object.defineProperty(WBUI, 'iconsState', {
        get: function () { return state; }
    });
})(window as WBUIGlobalHost);
