// 对话框：原生 <dialog> + showModal() 已提供遮罩、Esc、焦点陷阱与 top-layer，
// 这里只补三件事 —— 打开入口（自带按钮 / 页面按钮 / 自动触发）、关闭入口
// （关闭按钮 / 点遮罩）与自动触发的本地频控。
function initDialogs() {
    var dialogs = document.querySelectorAll<HTMLDialogElement>('[data-dialog]');
    var inEditor = false;
    try {
        inEditor = new URLSearchParams(window.location.search).get('editor') === '1' || !!document.querySelector('[data-sky-id]');
    } catch (_) {
        inEditor = false;
    }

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

    dialogs.forEach(function (el) {
        if (el.dataset.dialogBound === '1') return;
        el.dataset.dialogBound = '1';
        skyBindDialog(el, { closeSelector: '[data-dialog-close]', fallbackTriggerSelector: '.sky-dlg-trigger' });
        if (el.dataset.dialogAutoshow === '1') skyOpenDialog(el);

        var triggerMode = el.dataset.popupTrigger || '';
        if (!triggerMode || triggerMode === 'manual' || inEditor) return;

        var rawKey = el.dataset.popupKey || el.dataset.modalId || el.id || 'default';
        var storageKey = 'sky_popup_' + rawKey;
        var freq = el.dataset.popupFreq || 'always';
        var days = parseInt(el.dataset.popupDays || '0', 10) || 0;
        if (popupCapped(storageKey, freq, days)) return;

        var triggered = false;
        var openOnce = function () {
            if (triggered) return;
            triggered = true;
            skyOpenDialog(el);
            markPopupShown(storageKey, freq);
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
