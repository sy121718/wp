// 底部弹出：点遮罩、右上角关闭按钮或按 Esc 关闭。开合本身是 details/summary 的原生行为，
// 这里补齐 details 原生没有的退出路径。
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
}
