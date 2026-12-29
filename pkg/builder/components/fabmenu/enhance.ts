// 浮动菜单：二维码弹层与回到顶部。开合本身是 details/summary 的原生行为，
// 这里只补链接做不到的两类动作。
function initFabMenus() {
    var roots = document.querySelectorAll<HTMLElement>('[data-fab-menu]');
    if (!roots.length) return;
    roots.forEach(function (el) {
        if (el.dataset.fabBound === '1') return;
        el.dataset.fabBound = '1';
        if (el.dataset.scrollRing === '1') {
            var ringRaf = 0;
            function syncScrollRing(): void {
                ringRaf = 0;
                var doc = document.documentElement;
                var maxScroll = Math.max(1, doc.scrollHeight - window.innerHeight);
                var y = window.scrollY || doc.scrollTop || 0;
                var ratio = Math.max(0, Math.min(1, y / maxScroll));
                el.style.setProperty('--fab-scroll', ratio.toFixed(4));
            }
            syncScrollRing();
            window.addEventListener('scroll', function () {
                if (!ringRaf) ringRaf = window.requestAnimationFrame(syncScrollRing);
            }, { passive: true });
            window.addEventListener('resize', function () {
                if (!ringRaf) ringRaf = window.requestAnimationFrame(syncScrollRing);
            }, { passive: true });
        }
        el.querySelectorAll<HTMLDialogElement>('dialog[data-fab-qr-panel]').forEach(panel => {
            const trigger = el.querySelector<HTMLButtonElement>('[data-fab-qr="' + panel.dataset.fabQrPanel + '"]');
            if (!trigger) return;
            skyBindDialog(panel, { closeSelector: '.sky-fab-qr-close' });
            trigger.addEventListener('click', () => skyOpenDialog(panel, trigger));
        });
        el.addEventListener('toggle', () => {
            if (!el.hasAttribute('open')) {
                el.querySelectorAll<HTMLDialogElement>('dialog[open]').forEach(skyCloseDialog);
            }
        });
        el.querySelectorAll('[data-fab-top]').forEach(button => {
            button.addEventListener('click', () => {
                el.removeAttribute('open');
                window.scrollTo({ top: 0, behavior: 'smooth' });
            });
        });
    });
}
