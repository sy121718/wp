// 浮动菜单：二维码弹层与回到顶部。开合本身是 details/summary 的原生行为，
// 这里只补链接做不到的两类动作。
function initFabMenus() {
    var roots = document.querySelectorAll<HTMLElement>('[data-fab-menu]');
    if (!roots.length) return;
    roots.forEach(function (el) {
        if (el.dataset.fabBound === '1') return;
        el.dataset.fabBound = '1';
        function closeQR() {
            el.querySelectorAll<HTMLElement>('[data-fab-qr-panel]').forEach(function (p) {
                p.setAttribute('hidden', '');
            });
        }
        el.addEventListener('toggle', function () {
            if (!el.hasAttribute('open')) closeQR();
        });
        el.addEventListener('click', function (e: MouseEvent) {
            var target = e.target;
            if (!(target instanceof Element)) return;
            var top = target.closest<HTMLElement>('[data-fab-top]');
            if (top) {
                e.preventDefault();
                el.removeAttribute('open');
                window.scrollTo({ top: 0, behavior: 'smooth' });
                return;
            }
            var qr = target.closest<HTMLElement>('[data-fab-qr]');
            if (qr) {
                e.preventDefault();
                var idx = qr.getAttribute('data-fab-qr') || '';
                var panel = el.querySelector<HTMLElement>('[data-fab-qr-panel="' + idx + '"]');
                if (panel) {
                    panel.toggleAttribute('hidden');
                    if (!panel.hasAttribute('hidden')) {
                        var closeBtn = panel.querySelector<HTMLElement>('.sky-fab-qr-close');
                        if (closeBtn) closeBtn.focus();
                    }
                }
                return;
            }
            if (target.closest('.sky-fab-qr-close')) {
                e.preventDefault();
                closeQR();
                return;
            }
            // 点遮罩（弹层本体而非卡片）关闭。
            var backdrop = target.closest<HTMLElement>('[data-fab-qr-panel]');
            if (backdrop && target === backdrop) {
                e.preventDefault();
                closeQR();
            }
        });
        el.addEventListener('keydown', function (e: KeyboardEvent) {
            if (e.key === 'Escape') closeQR();
        });
    });
}
