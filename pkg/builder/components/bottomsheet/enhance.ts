// 底部弹出：原生 <dialog> + showModal() 已经给出遮罩、Esc、焦点陷阱与 top-layer，
// 这里只补打开入口（自带按钮 / 页面按钮）与关闭入口（关闭按钮 / 点遮罩）。
function initBottomSheets() {
    var sheets = document.querySelectorAll<HTMLDialogElement>('[data-bottom-sheet]');
    if (!sheets.length) return;

    /** sheetById 先按 id 找，再按 data-modal-id 兜底（外部按钮写的是弹窗 ID，不一定等于元素 id）。 */
    function sheetById(id: string): HTMLDialogElement | null {
        var byId = document.getElementById(id);
        if (byId instanceof HTMLDialogElement) return byId;
        var all = document.querySelectorAll<HTMLDialogElement>('[data-modal-id]');
        for (var i = 0; i < all.length; i++) {
            if (all[i].getAttribute('data-modal-id') === id) return all[i];
        }
        return null;
    }

    function openSheet(el: HTMLDialogElement, opener?: Element | null): void {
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

    function bindSheetDrag(dialogEl: HTMLDialogElement): void {
        const rawSheet = dialogEl.querySelector<HTMLElement>('.sky-bs-sheet');
        const rawHandle = dialogEl.querySelector<HTMLElement>('[data-bs-handle]');
        if (!rawSheet || !rawHandle) return;
        const sheetEl: HTMLElement = rawSheet;
        const handleEl: HTMLElement = rawHandle;

        var dragging = false;
        var pointerId = -1;
        var startY = 0;
        var lastY = 0;
        var lastTs = 0;
        var dy = 0;
        var vy = 0;

        handleEl.addEventListener('pointerdown', function (e: PointerEvent) {
            if (e.button !== 0 && e.pointerType === 'mouse') return;
            dragging = true;
            pointerId = e.pointerId;
            startY = e.clientY;
            lastY = e.clientY;
            lastTs = e.timeStamp || Date.now();
            dy = 0;
            vy = 0;
            sheetEl.classList.add('is-dragging');
            try { handleEl.setPointerCapture(pointerId); } catch {}
        });

        var mq = skyReducedMotion();
        var reducedMotion = !!(mq && mq.matches);

        handleEl.addEventListener('pointermove', function (e: PointerEvent) {
            if (!dragging || e.pointerId !== pointerId) return;
            var now = e.timeStamp || Date.now();
            var dt = Math.max(1, now - lastTs);
            vy = (e.clientY - lastY) / dt;
            lastY = e.clientY;
            lastTs = now;
            var raw = e.clientY - startY;
            if (raw < 0) {
                var full = sheetEl.classList.contains('is-full');
                dy = full ? raw * 0.25 : Math.max(-140, raw * 0.65);
            } else {
                dy = raw;
            }
            if (!reducedMotion) {
                sheetEl.style.transform = 'translateY(' + dy.toFixed(1) + 'px)';
            }
        });

        function finishDrag(e: PointerEvent): void {
            if (!dragging || e.pointerId !== pointerId) return;
            dragging = false;
            sheetEl.classList.remove('is-dragging');
            try {
                if (handleEl.hasPointerCapture(pointerId)) {
                    handleEl.releasePointerCapture(pointerId);
                }
            } catch {}

            var isFull = sheetEl.classList.contains('is-full');
            sheetEl.style.transform = '';

            if ((dy > 90 || vy > 0.6) && !isFull) {
                dialogEl.close();
                return;
            }
            if (isFull && dy > 60) {
                if (dy > 160 || vy > 0.85) {
                    dialogEl.close();
                } else {
                    sheetEl.classList.remove('is-full');
                }
                return;
            }
            if (!isFull && dy < -55) {
                sheetEl.classList.add('is-full');
            }
        }

        handleEl.addEventListener('pointerup', finishDrag);
        handleEl.addEventListener('pointercancel', finishDrag);
        dialogEl.addEventListener('close', function () {
            dragging = false;
            sheetEl.classList.remove('is-dragging', 'is-full');
            sheetEl.style.transform = '';
        });
    }

    sheets.forEach(function (el) {
        if (el.dataset.bottomSheetBound === '1') return;
        el.dataset.bottomSheetBound = '1';
        bindSheetDrag(el);
        if (typeof skyBindDialog === 'function') {
            skyBindDialog(el, { closeSelector: '[data-sheet-close]', fallbackTriggerSelector: '.sky-bs-trigger' });
            return;
        }
        el.setAttribute('data-state', el.open ? 'open' : 'closed');
        el.addEventListener('click', function (e: MouseEvent) {
            var target = e.target;
            if (!(target instanceof Element)) return;
            // 点在 dialog 自身（sheet 之外的遮罩区）或关闭按钮都关闭。
            if (target === el || target.closest('[data-sheet-close]')) {
                el.close();
            }
        });
        el.addEventListener('close', function () {
            el.setAttribute('data-state', 'closed');
            var holder = el as HTMLDialogElement & { __skyOpener?: HTMLElement | null };
            var opener = holder.__skyOpener;
            holder.__skyOpener = null;
            if (opener && opener.isConnected && opener.focus) {
                opener.focus();
                return;
            }
            var trigger = el.parentElement && el.parentElement.querySelector<HTMLElement>('.sky-bs-trigger');
            if (trigger) trigger.focus();
        });
    });
    if (document.documentElement.dataset.skyBsOpenBound !== '1') {
        document.documentElement.dataset.skyBsOpenBound = '1';
        document.addEventListener('click', function (e: MouseEvent) {
            var target = e.target;
            if (!(target instanceof Element)) return;
            var opener = target.closest('[data-sheet-open]');
            if (opener) {
                var sel = opener.getAttribute('data-sheet-open') || '';
                var own = sel ? document.getElementById(sel.replace(/^#/, '')) : null;
                if (own instanceof HTMLDialogElement) {
                    e.preventDefault();
                    openSheet(own, opener);
                }
                return;
            }
            var modalOpener = target.closest('[data-modal-open]');
            if (!modalOpener) return;
            var id = modalOpener.getAttribute('data-modal-open');
            if (!id) return;
            var found = sheetById(id);
            if (found && found.hasAttribute('data-bottom-sheet')) {
                e.preventDefault();
                openSheet(found, modalOpener);
            }
        });
    }
}
