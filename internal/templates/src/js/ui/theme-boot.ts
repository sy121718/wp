// theme-boot.ts — 首屏同步引导：主题与后台列表视图在样式表加载前落定，避免首绘闪烁。
//
// 登录页、后台与工作台在 CSS 前同步执行；只在后台列表宿主恢复列表偏好。
(function (global: WBUIGlobalHost) {
    'use strict';
    const docEl = document.documentElement;
    if (docEl.dataset.uiSurface !== 'console') return;
    const key = 'gowp.console.mode';
    const controls = '[data-theme-toggle]';
    const ui = (global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime);

    function current() {
        return docEl.dataset.theme === 'dark' ? 'dark' : 'light';
    }

    function sync() {
        document.querySelectorAll<HTMLElement>(controls).forEach(function (button) {
            button.setAttribute('aria-pressed', String(current() === 'dark'));
            button.dataset.themeState = current();
        });
    }

    function render(value: string | null) {
        const mode = value === 'dark' ? 'dark' : 'light';
        const changed = docEl.dataset.theme !== mode;
        docEl.dataset.theme = mode;
        sync();
        // 仅跨文档编辑辅助层等非 CSS 消费者需要通知，不能触发文档保存。
        if (changed) window.dispatchEvent(new Event('wb:theme-change'));
    }

    function restore() {
        // 不读取访客的 theme 键；禁止存储时保留当前文档内的用户选择。
        try { render(localStorage.getItem(key)); } catch { render(current()); }
    }

    function apply(value: string) {
        render(value);
        try { localStorage.setItem(key, current()); } catch { /* 仅本页生效 */ }
    }

    ui.theme = { current, apply };
    restore();
    document.addEventListener('DOMContentLoaded', sync, { once: true });
    document.addEventListener('click', function (event) {
        const button = event.target instanceof Element && event.target.closest(controls);
        if (button) apply(current() === 'dark' ? 'light' : 'dark');
    });
    window.addEventListener('storage', function (event) {
        // 重新读取最新值，避免快速切换的过期事件覆盖后一次选择。
        if (event.key === key || event.key === null) restore();
    });
    window.addEventListener('pageshow', function (event) {
        if (event.persisted) restore();
    });

    var script = document.currentScript as HTMLScriptElement | null;
    if (!script || !script.hasAttribute('data-list-view-boot')) return;
    var mode = 'list';
    try {
        var saved = localStorage.getItem('admin_list_view');
        if (saved === 'cards' || saved === 'list') {
            mode = saved;
        } else if (window.matchMedia('(max-width: 720px)').matches) {
            mode = 'cards';
        }
    } catch (e) {
        if (window.matchMedia('(max-width: 720px)').matches) mode = 'cards';
    }
    docEl.classList.add(mode === 'cards' ? 'admin-list-view-cards' : 'admin-list-view-list');
})(window as WBUIGlobalHost);
