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

    /** dialogById 先按 id 找，再按 data-modal-id 兜底（外部按钮写的是弹窗 ID，不一定等于元素 id）。 */
    function dialogById(id: string): HTMLDialogElement | null {
        var byId = document.getElementById(id);
        if (byId instanceof HTMLDialogElement) return byId;
        var all = document.querySelectorAll<HTMLDialogElement>('[data-modal-id]');
        for (var i = 0; i < all.length; i++) {
            if (all[i].getAttribute('data-modal-id') === id) return all[i];
        }
        return null;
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

    /** openDialog 统一走 showModal，并记录触发器以便 close 时归还焦点。 */
    function openDialog(el: HTMLDialogElement, opener?: Element | null): void {
        if (typeof skyOpenDialog === 'function') {
            skyOpenDialog(el, opener);
            return;
        }
        if (el.open) return;
        var prev = opener instanceof HTMLElement ? opener
            : (document.activeElement instanceof HTMLElement && document.activeElement !== document.body ? document.activeElement : null);
        (el as HTMLDialogElement & { __skyOpener?: HTMLElement | null }).__skyOpener = prev;
        el.setAttribute('data-state', 'open');
        if (typeof el.showModal === 'function') {
            el.showModal();
            return;
        }
        el.setAttribute('open', '');
    }

    dialogs.forEach(function (el) {
        if (el.dataset.dialogBound === '1') return;
        el.dataset.dialogBound = '1';
        if (typeof skyBindDialog === 'function') {
            skyBindDialog(el, { closeSelector: '[data-dialog-close]', fallbackTriggerSelector: '.sky-dlg-trigger' });
        } else {
            el.setAttribute('data-state', el.open ? 'open' : 'closed');
            el.addEventListener('click', function (e: MouseEvent) {
                var target = e.target;
                if (!(target instanceof Element)) return;
                // 点在 dialog 自身（padding 外的遮罩区或 ::backdrop）才算点遮罩。
                if (target === el || target.closest('[data-dialog-close]')) {
                    el.close();
                }
            });
            // 在 close（而不仅是 cancel）中统一同步 data-state 并归还焦点给触发者。
            el.addEventListener('close', function () {
                el.setAttribute('data-state', 'closed');
                var holder = el as HTMLDialogElement & { __skyOpener?: HTMLElement | null };
                var opener = holder.__skyOpener;
                holder.__skyOpener = null;
                if (opener && opener.isConnected && opener.focus) {
                    opener.focus();
                    return;
                }
                var trigger = el.parentElement && el.parentElement.querySelector<HTMLElement>('.sky-dlg-trigger');
                if (trigger) trigger.focus();
            });
        }

        if (el.dataset.dialogAutoshow === '1') openDialog(el);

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
            openDialog(el);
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

    if (document.documentElement.dataset.skyDlgOpenBound !== '1') {
        document.documentElement.dataset.skyDlgOpenBound = '1';
        document.addEventListener('click', function (e: MouseEvent) {
            var target = e.target;
            if (!(target instanceof Element)) return;
            // 两种唤起写法：组件自带的 [data-dialog-open="#id"]，与页面按钮的 [data-modal-open="id"]。
            var opener = target.closest('[data-dialog-open]');
            if (opener) {
                var sel = opener.getAttribute('data-dialog-open') || '';
                var own = sel ? document.getElementById(sel.replace(/^#/, '')) : null;
                if (own instanceof HTMLDialogElement) {
                    e.preventDefault();
                    openDialog(own, opener);
                }
                return;
            }
            var modalOpener = target.closest('[data-modal-open]');
            if (!modalOpener) return;
            var id = modalOpener.getAttribute('data-modal-open');
            if (!id) return;
            var found = dialogById(id);
            if (found && found.hasAttribute('data-dialog')) {
                e.preventDefault();
                openDialog(found, modalOpener);
            }
        });
    }
}
