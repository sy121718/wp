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
(function (global: WBUIGlobalHost) {
    'use strict';
    const uiWords = globalThis.document?.getElementById?.('words-ui')?.dataset;

    var WBUI = (global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime);
    global.WBUI = WBUI;
    WBUI.controls = WBUI.controls || [];

    function retryIcons(): void {
        if (!WBUI.ensureIcons) { return; }
        WBUI.ensureIcons().then(function () {
            renderListIcons(document);
            initIconFields(document);
        }, function () { /* 保持错误态，等待下一次重试 */ });
    }

    function markRetry(el: HTMLElement): void {
        if (!el || el.dataset.iconRetry === '1') { return; }
        el.dataset.iconRetry = '1';
        el.addEventListener('click', function () {
            if (!WBUI.iconsReady || !WBUI.iconsReady()) { retryIcons(); }
        });
    }

    // 列表图标列：扫描 [data-icon-name]，图标库就绪后填充 SVG。
    // data-icon-static 表示服务端已内联 SVG（或确认查无此项），不得因它触发整包下载。
    function finishStaticCell(el: HTMLElement): void {
        var name = el.getAttribute('data-icon-name') || '';
        el.removeAttribute('aria-busy');
        el.classList.remove('is-icon-error', 'is-loading');
        if (el.querySelector('svg')) {
            el.classList.add('has-icon');
        } else if (name) {
            el.classList.add('is-unknown');
            el.title = (uiWords?.uiMissingIcon || '{name}（图标库无此项）').replace('{name}', () => String(name));
        } else {
            el.classList.add('is-empty');
        }
        el.dataset.iconDone = '1';
    }

    function renderListIcons(scope?: ParentNode | null): void {
        var pending: HTMLElement[] = [];
        WBUI.eachInScope<HTMLElement>(scope || document, '[data-icon-name]', function (el) {
            if (el.dataset.iconDone === '1' || el.getAttribute('aria-busy') === 'true') { return; }
            if (el.dataset.iconStatic === '1') {
                finishStaticCell(el);
                return;
            }
            el.setAttribute('aria-busy', 'true');
            pending.push(el);
        });
        if (!pending.length) { return; }
        if (!WBUI.ensureIcons) { return; }
        WBUI.ensureIcons().then(function () {
            // 图标库由 icons.js 注册，label / picker 只有完整实现才有；本脚本按需使用。
            var icons = global.WPIcons as WBControlIconsApi | undefined;
            WBUI.each(pending, function (el: HTMLElement) {
                el.removeAttribute('aria-busy');
                if (!el.isConnected || el.dataset.iconDone === '1') { return; }
                var name = el.getAttribute('data-icon-name');
                el.classList.remove('is-icon-error', 'is-loading');
                if (name && icons && icons.svg(name)) {
                    el.innerHTML = icons.svg(name);
                    el.title = icons.label(name);
                    el.classList.add('has-icon');
                } else if (name) {
                    el.classList.add('is-unknown');
                    el.title = (uiWords?.uiMissingIcon || '{name}（图标库无此项）').replace('{name}', () => String(name));
                } else {
                    el.classList.add('is-empty');
                }
                el.dataset.iconDone = '1';
            });
        }, function () {
            WBUI.each(pending, function (el: HTMLElement) {
                el.removeAttribute('aria-busy');
                if (!el.isConnected || el.dataset.iconDone === '1') { return; }
                el.classList.add('is-icon-error');
                el.title = (uiWords?.uiIconRetry || '图标库加载失败，点击重试');
                markRetry(el);
            });
        });
    }

    function bindIconField(host: HTMLElement): void {
        var icons = global.WPIcons as WBControlIconsApi | undefined;
        if (!icons || !icons.picker) { return; }
        // 收窄后的引用固定下来，回调里不再被重新 widen。
        var api: WBControlIconsApi = icons;
        var loading = host.querySelector('.wb-icon-loading');
        if (loading) { loading.remove(); }
        host.removeAttribute('aria-busy');
        host.dataset.iconError = '';
        var wrap = host.closest('.form-group') || host.parentElement;
        var hidden = wrap ? wrap.querySelector<HTMLInputElement>('input[name="icon"]') : null;
        var picker = api.picker({
            value: hidden ? hidden.value : '',
            placeholder: (uiWords?.uiPickIcon || '选择图标（可不选）'),
            onPick: function (name: string) { if (hidden) { hidden.value = name || ''; } }
        });
        host.innerHTML = '';
        host.appendChild(picker.el);
        host.dataset.iconReady = '1';
    }

    // 表单图标字段：先只放一个轻量触发按钮，用户点击选图时才加载整包并挂 WPIcons.picker。
    function initIconFields(scope?: ParentNode | null): void {
        if (!WBUI.ensureIcons) { return; }
        WBUI.eachInScope<HTMLElement>(scope || document, '[data-icon-field]', function (host) {
            if (host.dataset.iconReady === '1' || host.dataset.iconBound === '1') { return; }
            if (WBUI.iconsReady && WBUI.iconsReady()) {
                bindIconField(host);
                return;
            }
            host.dataset.iconBound = '1';
            var wrap = host.closest('.form-group') || host.parentElement;
            var hidden = wrap ? wrap.querySelector<HTMLInputElement>('input[name="icon"]') : null;
            var trigger = document.createElement('button');
            trigger.type = 'button';
            trigger.className = 'sky-ip-btn wb-icon-field-trigger';
            trigger.textContent = (hidden && hidden.value) || (uiWords?.uiPickIcon || '选择图标（可不选）');
            host.innerHTML = '';
            host.appendChild(trigger);
            trigger.addEventListener('click', function () {
                if (host.dataset.iconReady === '1' || trigger.disabled) { return; }
                var idle = trigger.textContent || (uiWords?.uiPickIcon || '选择图标（可不选）');
                trigger.disabled = true;
                trigger.textContent = (uiWords?.wbCtl111 || '图标加载中…');
                host.dataset.iconError = '';
                WBUI.ensureIcons!().then(function () {
                    if (!host.isConnected) { return; }
                    bindIconField(host);
                    var btn = host.querySelector<HTMLButtonElement>('.sky-ip-btn');
                    if (btn) { btn.click(); }
                }, function () {
                    trigger.disabled = false;
                    trigger.textContent = idle;
                    host.dataset.iconError = '1';
                    host.title = (uiWords?.uiIconRetry || '图标库加载失败，点击重试');
                });
            });
        });
    }

    WBUI.register(function (scope) {
        renderListIcons(scope);
        initIconFields(scope);
    });
})(window as WBUIGlobalHost);
