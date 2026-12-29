// 只在当前组件内配对，重复区块无需全页唯一 ID。焦点、遮罩和 Esc 走原生弹窗基座。
function initSearchModals() {
    document.querySelectorAll<HTMLElement>('[data-search-modal]').forEach(host => {
        const trigger = host.querySelector<HTMLButtonElement>('[data-search-open]');
        const dialog = host.querySelector<HTMLDialogElement>('dialog[data-search-dialog]');
        if (!trigger || !dialog || dialog.dataset.searchBound) return;
        dialog.dataset.searchBound = '1';
        skyBindDialog(dialog, { closeSelector: '[data-search-close]' });
        trigger.addEventListener('click', () => skyOpenDialog(dialog, trigger));
    });
}
