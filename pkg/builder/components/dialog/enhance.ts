// 对话框：details 原生开合之外补齐两条退出路径（点遮罩、按 Esc），
// 以及面板内的关闭按钮 —— summary 只在面板外，面板里需要自己的关闭口。
function initDialogs() {
    var dialogs = document.querySelectorAll<HTMLElement>('[data-dialog]');
    dialogs.forEach(function (el) {
        if (el.dataset.dialogBound === '1') return;
        el.dataset.dialogBound = '1';
        var close = function () { el.removeAttribute('open'); };
        el.addEventListener('click', function (e: MouseEvent) {
            var target = e.target;
            if (target instanceof Element) {
                if (target.closest('.sky-dlg-backdrop') || target.closest('[data-dialog-close]')) {
                    close();
                }
            }
        });
        el.addEventListener('keydown', function (e: KeyboardEvent) {
            if (e.key === 'Escape' && el.hasAttribute('open')) {
                close();
                var trigger = el.querySelector<HTMLElement>('.sky-dlg-trigger');
                if (trigger) trigger.focus();
            }
        });
    });
}
