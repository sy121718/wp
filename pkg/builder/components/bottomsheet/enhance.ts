// 底部弹出：原生 <dialog> + showModal() 已经给出遮罩、Esc、焦点陷阱与 top-layer，
// 这里只补打开入口（自带按钮 / 页面按钮）与关闭入口（关闭按钮 / 点遮罩）。
function initBottomSheets() {
    var sheets = document.querySelectorAll<HTMLDialogElement>('[data-bottom-sheet]');
    if (!sheets.length) return;

    function openSheet(el: HTMLDialogElement): void {
        if (el.open) return;
        if (typeof el.showModal === 'function') {
            el.showModal();
            return;
        }
        el.setAttribute('open', '');
    }

    sheets.forEach(function (el) {
        if (el.dataset.bottomSheetBound === '1') return;
        el.dataset.bottomSheetBound = '1';
        el.addEventListener('click', function (e: MouseEvent) {
            var target = e.target;
            if (!(target instanceof Element)) return;
            // 点在 dialog 自身（sheet 之外的遮罩区）或关闭按钮都关闭。
            if (target === el || target.closest('[data-sheet-close]')) {
                el.close();
            }
        });
        el.addEventListener('cancel', function () {
            window.setTimeout(function () {
                var trigger = el.parentElement && el.parentElement.querySelector<HTMLElement>('.sky-bs-trigger');
                if (trigger) trigger.focus();
            }, 0);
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
                    openSheet(own);
                }
                return;
            }
            var modalOpener = target.closest('[data-modal-open]');
            if (!modalOpener) return;
            var id = modalOpener.getAttribute('data-modal-open');
            if (!id) return;
            var found = document.getElementById(id);
            if (found instanceof HTMLDialogElement && found.hasAttribute('data-bottom-sheet')) {
                e.preventDefault();
                openSheet(found);
            }
        });
    }
}
