/* ui/rich-editor-boot.js — 富文本字段的自给自足装配（抽屉里也能用）。
 *
 * 为什么需要它：rich_editor.html 只出结构（隐藏 input + trix-editor），资源原先靠片段里的
 * 内联 <script> 带出。抽屉片段不允许任何 <script>（wp-htmx 的 drawerFragmentOf 会直接判
 * 片段无效），所以脚本必须由控件在 DOM 出现后按需装配：
 *   1. 样式 trix.css / rich-editor.css（缺了编辑器排版散架）；
 *   2. vendor trix.umd.min.js（页面没引过时才补，已引则等它加载完）；
 *   3. 扩展入口 rich-editor/index.js（幂等：已启动时只补 boot + rescan）。
 *
 * 幂等边界：vendor 只认 window.Trix，扩展只认 SkyRichEditor.__booting，
 * 两者都不需要本模块自己维护「加载过」标记 —— 重复进入由它们自己吸收。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var CSS = ['/static/vendor/trix/trix.css', '/static/css/rich-editor.css'];
    var VENDOR = '/static/vendor/trix/trix.umd.min.js';
    var EXT = '/static/js/rich-editor/index.js';

    // 资产版本优先复用 _util 的统一来源（meta[name="asset-version"] 优先，其次页面已有
    // 带 ?v= 的 /static/ 资源）；独立加载（无 _util）时按同一规则就地读取。
    // 读不到时退回无查询串 URL，保持独立运行可用。
    function assetVersion(): string {
        var shared = global.WBUI as WBUIRuntime | undefined;
        if (shared && typeof shared.assetVersion === 'function') { return shared.assetVersion(); }
        if (typeof document.querySelector === 'function') {
            var meta = document.querySelector('meta[name="asset-version"]');
            var content = meta ? (meta.getAttribute('content') || '') : '';
            if (content) { return content; }
        }
        var selectors = ['script[src]', 'link[href]'];
        for (var s = 0; s < selectors.length; s++) {
            var nodes = document.querySelectorAll(selectors[s]);
            for (var i = 0; i < nodes.length; i++) {
                var raw = nodes[i].getAttribute('src') || nodes[i].getAttribute('href') || '';
                if (raw.indexOf('/static/') < 0) { continue; }
                try {
                    var v = new URL(raw, location.href).searchParams.get('v');
                    if (v) { return v; }
                } catch (e) { /* 非法 URL 忽略 */ }
            }
        }
        return '';
    }

    function versioned(path: string): string {
        var v = assetVersion();
        return v ? path + '?v=' + encodeURIComponent(v) : path;
    }

    // 模板给静态资源加了 ?v=，精确 href/src 比较会把已加载资源误判为未加载；
    // 按同源 pathname 比较，忽略查询串与哈希。
    function sameAsset(raw: string, path: string): boolean {
        if (!raw) { return false; }
        try {
            var u = new URL(raw, location.href);
            return u.origin === location.origin && u.pathname === path;
        } catch (e) { return false; }
    }

    function findAsset(tag: 'link' | 'script', attr: 'href' | 'src', path: string): Element | null {
        var nodes = document.querySelectorAll(tag + '[' + attr + ']');
        for (var i = 0; i < nodes.length; i++) {
            if (sameAsset(nodes[i].getAttribute(attr) || '', path)) { return nodes[i]; }
        }
        return null;
    }

    type RichBootGlobal = typeof global & {
        Trix?: unknown;
        SkyRichEditor?: { __booting?: boolean; boot?: () => void; rescan?: () => void };
    };
    var g = global as RichBootGlobal;

    function ensureCss(href: string): void {
        if (findAsset('link', 'href', href)) { return; }
        var link = document.createElement('link');
        link.rel = 'stylesheet';
        link.href = versioned(href);
        document.head.appendChild(link);
    }

    function whenVendorReady(done: () => void): void {
        if (g.Trix) { done(); return; }
        var existing = findAsset('script', 'src', VENDOR) as HTMLScriptElement | null;
        if (existing) {
            // 页面自己引了 vendor（多数是文末）：等它加载完再装配扩展。
            existing.addEventListener('load', done, { once: true });
            existing.addEventListener('error', done, { once: true });
            return;
        }
        var tag = document.createElement('script');
        tag.src = versioned(VENDOR);
        tag.addEventListener('load', done, { once: true });
        tag.addEventListener('error', done, { once: true });
        document.head.appendChild(tag);
    }

    function whenExtensionReady(): void {
        var sre = g.SkyRichEditor;
        if (sre && sre.__booting) {
            // 已启动过：新编辑器是抽屉换入的，补一次 boot + 重扫即可。
            if (sre.boot) { sre.boot(); }
            if (sre.rescan) { sre.rescan(); }
            return;
        }
        if (findAsset('script', 'src', EXT)) { return; }
        var tag = document.createElement('script');
        tag.src = versioned(EXT);
        document.head.appendChild(tag);
    }

    CSS.forEach(ensureCss);
    whenVendorReady(whenExtensionReady);
})(window as WBUIGlobalHost);
