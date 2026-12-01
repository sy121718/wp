// 底部弹出：点遮罩、关闭按钮或按 Esc 关闭，并支持外部按钮 [data-modal-open="<modalId>"] 唤起。
function initBottomSheets() {
    var sheets = document.querySelectorAll<HTMLElement>('[data-bottom-sheet]');
    if (!sheets.length) return;
    sheets.forEach(function (el) {
        if (el.dataset.bottomSheetBound === '1') return;
        el.dataset.bottomSheetBound = '1';
        el.addEventListener('click', function (e: MouseEvent) {
            var target = e.target;
            if (target instanceof Element && target.closest('.sky-bs-backdrop, .sky-bs-close')) {
                el.removeAttribute('open');
            }
        });
        el.addEventListener('keydown', function (e: KeyboardEvent) {
            if (e.key === 'Escape' && el.hasAttribute('open')) {
                el.removeAttribute('open');
            }
        });
    });
    if (document.documentElement.dataset.skyBsOpenBound !== '1') {
        document.documentElement.dataset.skyBsOpenBound = '1';
        document.addEventListener('click', function (e: MouseEvent) {
            var target = e.target;
            if (!(target instanceof Element)) return;
            var opener = target.closest('[data-modal-open]');
            if (!opener) return;
            var id = opener.getAttribute('data-modal-open');
            if (!id) return;
            var found = document.getElementById(id);
            if (found && found.hasAttribute('data-bottom-sheet')) {
                e.preventDefault();
                found.setAttribute('open', '');
            }
        });
    }
}
