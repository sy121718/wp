// 数量、加购和立即购买复用原生表单，规格变化只驱动当前表单的购买选项。
function initPurchaseOptions() {
    document.querySelectorAll<HTMLButtonElement>('[data-purchase-refresh]').forEach(button => {
        const form = button.form;
        if (!form || button.dataset.purchaseBound) return;
        button.dataset.purchaseBound = '1';
        button.addEventListener('click', () => {
            form.querySelector('[data-purchase-options]')?.replaceChildren();
            form.querySelectorAll<HTMLButtonElement>('[data-cart-submit]').forEach(submit => { submit.disabled = true; });
        }, true);
        form.querySelector<HTMLSelectElement>('select[name="variantId"]')?.addEventListener('change', () => button.click());
    });
}
