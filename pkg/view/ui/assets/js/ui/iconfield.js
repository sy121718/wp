/* ui/iconfield.js — 原始控件：图标选择器 + 列表图标渲染。
 *
 * 两部分职责（都依赖按需加载的图标库 /static/js/icons.js，约 749KB）：
 *   1. 表单里的 <div data-icon-field></div> + <input type="hidden" name="icon">
 *      → 挂一个 WPIcons.picker（可不选，清除即空）；
 *   2. 列表里的 <span data-icon-name="xxx"> → 就位后填入 SVG。
 *
 * 加载入口统一走 WBUI.ensureIcons()（ui/icons-loader.js）：首次真实需求才请求，
 * 并发消费者共享同一个 Promise；失败后下一次扫描会重试。
 */
(function (global) {
    'use strict';

    var WBUI = global.WBUI || (global.WBUI = {});
    global.WBUI = WBUI;
    WBUI.controls = WBUI.controls || [];

    function retryIcons() {
        if (!WBUI.ensureIcons) { return; }
        WBUI.ensureIcons().then(function () {
            renderListIcons(document);
            initIconFields(document);
        }, function () { /* 保持错误态，等待下一次重试 */ });
    }

    function markRetry(el) {
        if (!el || el.dataset.iconRetry === '1') { return; }
        el.dataset.iconRetry = '1';
        el.addEventListener('click', function () {
            if (!WBUI.iconsReady || !WBUI.iconsReady()) { retryIcons(); }
        });
    }

    // 列表图标列：扫描 [data-icon-name]，图标库就绪后填充 SVG。
    function renderListIcons(scope) {
        var cells = (scope || document).querySelectorAll('[data-icon-name]');
        if (!cells.length) { return; }
        if (!WBUI.ensureIcons) { return; }
        WBUI.each(cells, function (el) {
            if (el.dataset.iconDone !== '1') { el.setAttribute('aria-busy', 'true'); }
        });
        WBUI.ensureIcons().then(function () {
            WBUI.each(cells, function (el) {
                if (!el.isConnected || el.dataset.iconDone === '1') { return; }
                var name = el.getAttribute('data-icon-name');
                el.removeAttribute('aria-busy');
                el.classList.remove('is-icon-error', 'is-loading');
                if (name && global.WPIcons && global.WPIcons.svg(name)) {
                    el.innerHTML = global.WPIcons.svg(name);
                    el.title = global.WPIcons.label(name);
                    el.classList.add('has-icon');
                } else if (name) {
                    el.classList.add('is-unknown');
                    el.title = name + '（图标库无此项）';
                } else {
                    el.classList.add('is-empty');
                }
                el.dataset.iconDone = '1';
            });
        }, function () {
            WBUI.each(cells, function (el) {
                if (!el.isConnected || el.dataset.iconDone === '1') { return; }
                el.removeAttribute('aria-busy');
                el.classList.add('is-icon-error');
                el.title = '图标库加载失败，点击重试';
                markRetry(el);
            });
        });
    }

    // 表单图标字段：挂 WPIcons.picker。
    function initIconFields(scope) {
        var hosts = (scope || document).querySelectorAll('[data-icon-field]');
        if (!hosts.length) { return; }
        if (!WBUI.ensureIcons) { return; }
        WBUI.each(hosts, function (host) {
            if (host.dataset.iconReady === '1' || host.dataset.iconError === '1') { return; }
            if (!host.querySelector('.wb-icon-loading')) {
                var loading = document.createElement('span');
                loading.className = 'wb-icon-loading';
                loading.textContent = '图标加载中…';
                host.appendChild(loading);
            }
        });
        WBUI.ensureIcons().then(function () {
            if (!global.WPIcons || !global.WPIcons.picker) { return; }
            WBUI.each(hosts, function (host) {
                if (!host.isConnected || host.dataset.iconReady === '1') { return; }
                var loading = host.querySelector('.wb-icon-loading');
                if (loading) { loading.remove(); }
                host.removeAttribute('aria-busy');
                host.dataset.iconError = '';
                var wrap = host.closest('.form-group') || host.parentElement;
                var hidden = wrap ? wrap.querySelector('input[name="icon"]') : null;
                var picker = global.WPIcons.picker({
                    value: hidden ? hidden.value : '',
                    placeholder: '选择图标（可不选）',
                    onPick: function (name) { if (hidden) { hidden.value = name || ''; } }
                });
                host.appendChild(picker.el);
                host.dataset.iconReady = '1';
            });
        }, function () {
            WBUI.each(hosts, function (host) {
                if (!host.isConnected || host.dataset.iconReady === '1') { return; }
                host.dataset.iconError = '1';
                host.setAttribute('aria-busy', 'false');
                host.title = '图标库加载失败，点击重试';
                markRetry(host);
            });
        });
    }

    WBUI.register(function (scope) {
        renderListIcons(scope);
        initIconFields(scope);
    });
})(window);
