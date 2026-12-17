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

    var WBUI = (global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime);
    global.WBUI = WBUI;

    // 0=未开始 1=加载中 2=就绪 3=失败
    var state = 0;
    var pending: Promise<WBControlIconsApi | undefined> | null = null;

    function iconsReady(): boolean {
        var icons = global.WPIcons;
        return !!(icons && typeof (icons as WBControlIconsApi).picker === 'function');
    }

    // assetVersion 取当前页面注入的资产版本：优先 <meta name="asset-version">，
    // 其次从页面已加载的 /static 资源标签的 ?v= 读取（与模板 jsVer 同源）。
    function assetVersion(): string {
        if (typeof WBUI.assetVersion === 'function') { return WBUI.assetVersion(); }
        if (typeof document.querySelector === 'function') {
            var meta = document.querySelector('meta[name="asset-version"]');
            var content = meta ? (meta.getAttribute('content') || '') : '';
            if (content) { return content; }
        }
        if (typeof document.querySelectorAll !== 'function') { return ''; }
        var nodes = document.querySelectorAll('script[src],link[href]');
        for (var i = 0; i < nodes.length; i++) {
            var raw = nodes[i].getAttribute('src') || nodes[i].getAttribute('href') || '';
            if (raw.indexOf('/static/') < 0) { continue; }
            var matched = /[?&]v=([^&]+)/.exec(raw);
            if (!matched || !matched[1]) { continue; }
            try {
                return decodeURIComponent(matched[1]);
            } catch (e) {
                return matched[1];
            }
        }
        return '';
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
            var version = assetVersion();
            script.src = version ? '/static/js/icons.js?v=' + encodeURIComponent(version) : '/static/js/icons.js';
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
                reject(new Error('图标库加载失败'));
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
