// theme-boot.ts — 首屏同步引导：主题与后台列表视图在样式表加载前落定，避免首绘闪烁。
//
// 由 admin/layout.html 与 admin/login.html 在 <head> 中以同步外链引入（不带 defer/async），
// 浏览器解析阻塞式执行，保证在后续 <link rel=stylesheet> 生效前写完 data-theme。
// 脚本标签带 data-list-view-boot 时（后台外壳）额外应用列表视图类；登录页不参与。
(function () {
    'use strict';
    var docEl = document.documentElement;
    var theme = 'light';
    try { theme = localStorage.getItem('theme') || 'light'; } catch (e) { /* 隐私模式下按 light 处理 */ }
    docEl.setAttribute('data-theme', theme);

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
})();
