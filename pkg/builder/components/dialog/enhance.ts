// 对话框：details 原生开合之外补齐退出路径（点遮罩、按 Esc、点关闭按钮），
// 并响应页面任意按钮的 [data-modal-open="<modalId>"] 唤起动作。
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
    if (document.documentElement.dataset.skyDlgOpenBound !== '1') {
        document.documentElement.dataset.skyDlgOpenBound = '1';
        document.addEventListener('click', function (e: MouseEvent) {
            var target = e.target;
            if (!(target instanceof Element)) return;
            var opener = target.closest('[data-modal-open]');
            if (!opener) return;
            var id = opener.getAttribute('data-modal-open');
            if (!id) return;
            var found = document.getElementById(id);
            if (found && found.hasAttribute('data-dialog')) {
                e.preventDefault();
                found.setAttribute('open', '');
            }
        });
    }
}
