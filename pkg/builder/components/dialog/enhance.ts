// 对话框：原生 <dialog> + showModal() 已提供遮罩、Esc、焦点陷阱与 top-layer，
// 这里只补三件事 —— 打开入口（自带按钮 / 页面按钮 / 自动触发）、关闭入口
// （关闭按钮 / 点遮罩）与自动触发的本地频控。
function initDialogs() {
    if ((window as Window & { __WB_CANVAS__?: boolean }).__WB_CANVAS__) return;
    var dialogs = document.querySelectorAll<HTMLDialogElement>('[data-dialog]');

    function popupCapped(key: string, freq: string, days: number): boolean {
        try {
            if (freq === 'session') return window.sessionStorage.getItem(key) === '1';
            if (freq === 'once') return window.localStorage.getItem(key) === '1';
            if (freq === 'days') {
                var ts = parseInt(window.localStorage.getItem(key) || '0', 10) || 0;
                return days > 0 && ts > 0 && Date.now() < ts + days * 86400000;
            }
        } catch (_) {
            return false;
        }
        return false;
    }

    function markPopupShown(key: string, freq: string): void {
        try {
            if (freq === 'session') window.sessionStorage.setItem(key, '1');
            else if (freq === 'once') window.localStorage.setItem(key, '1');
            else if (freq === 'days') window.localStorage.setItem(key, String(Date.now()));
        } catch (_) {
            // 隐私模式下写入失败不影响展示与关闭。
        }
    }

    // 只检查实际展开的菜单。触屏上的 :hover 可能在收起后仍保持命中。
    function menuBusy(): boolean {
        var watched = '.sky-nav-toggle:checked ~ .sky-nav-list, .sky-nav-panel-toggle:checked ~ .sky-nav-panel, .sky-nav-sub-toggle:checked ~ .sky-nav-sub, .sky-nav-item:focus-within > :is(.sky-nav-panel,.sky-nav-sub)';
        if (window.matchMedia('(hover: hover)').matches) watched += ', .sky-nav-item:hover';
        return Array.from(document.querySelectorAll(watched)).some(item =>
            item.getClientRects().length > 0 && getComputedStyle(item).visibility === 'visible');
    }

    // 菜单交互期间最多保留一个自动入口，不轮询，不影响手动开关。
    function autoOpen(el: HTMLDialogElement, shown?: () => void): void {
        if (!skyCanShowDialog(el) || el.open || document.querySelector('[data-popup-waiting]')) return;
        var pending: AbortController | undefined;
        var timer = 0;
        function retry() {
            window.clearTimeout(timer);
            timer = window.setTimeout(attempt, 120);
        }
        function attempt() {
            if (skyCanShowDialog(el) && !el.open && (menuBusy() || document.querySelector('dialog[open]'))) {
                if (pending) return;
                pending = new AbortController();
                el.setAttribute('data-popup-waiting', '');
                var options = { capture: true, signal: pending.signal };
                for (var name of ['change', 'pointerout', 'focusout', 'keydown', 'click', 'close']) {
                    document.addEventListener(name, retry, options);
                }
                window.addEventListener('resize', retry, options);
                return;
            }
            pending?.abort();
            el.removeAttribute('data-popup-waiting');
            if (el.open || !skyCanShowDialog(el)) return;
            skyOpenDialog(el);
            if (el.open) shown?.();
        }
        attempt();
    }

    dialogs.forEach(function (el) {
        if (el.dataset.dialogBound === '1') return;
        el.dataset.dialogBound = '1';
        skyBindDialog(el, { closeSelector: '[data-dialog-close]', fallbackTriggerSelector: '.sky-dlg-trigger' });
        if (el.dataset.dialogAutoshow === '1') autoOpen(el);

        var triggerMode = el.dataset.popupTrigger || '';
        if (!triggerMode || triggerMode === 'manual') return;

        var rawKey = el.dataset.popupKey || el.dataset.modalId || el.id || 'default';
        var storageKey = 'sky_popup_' + rawKey;
        var freq = el.dataset.popupFreq || 'always';
        var days = parseInt(el.dataset.popupDays || '0', 10) || 0;
        if (popupCapped(storageKey, freq, days)) return;

        var triggered = false;
        var openOnce = function () {
            if (triggered) return;
            triggered = true;
            autoOpen(el, function () { markPopupShown(storageKey, freq); });
        };

        if (triggerMode === 'delay') {
            var sec = parseInt(el.dataset.popupDelay || '0', 10) || 0;
            window.setTimeout(openOnce, Math.max(0, sec) * 1000);
        } else if (triggerMode === 'scroll') {
            var pct = parseInt(el.dataset.popupScroll || '0', 10) || 0;
            var onScroll = function () {
                var total = Math.max(document.documentElement.scrollHeight - window.innerHeight, 1);
                var currentPct = (window.scrollY / total) * 100;
                if (currentPct >= pct) {
                    window.removeEventListener('scroll', onScroll);
                    openOnce();
                }
            };
            window.addEventListener('scroll', onScroll, { passive: true });
        } else if (triggerMode === 'exit') {
            var onExit = function (ev: MouseEvent) {
                if (ev.clientY <= 0) {
                    document.removeEventListener('mouseleave', onExit);
                    openOnce();
                }
            };
            document.addEventListener('mouseleave', onExit);
        }
    });
}
