(function (global: WBUITemplatesHost) {
    'use strict';
    if (global.initSavedPicker) return;
    function simulated(): boolean { return !!global.WPSitePreview?.active; }
    // 清单只在展开时读取。切换主体时断开旧交换宿主，迟到的请求不能回填。
    function savedPicker(root: Element): void {
        root.querySelectorAll<HTMLFormElement>('form[data-saved-picker]').forEach(picker => {
            if (picker.hasAttribute('aria-busy')) return;
            const selected = root.querySelector<HTMLInputElement | HTMLSelectElement>('form[data-cart-operation="add"] [name="variantId"]');
            const field = picker.querySelector<HTMLInputElement>('[name="variantId"]');
            if (field) field.value = selected?.value || '';
            picker.querySelectorAll<HTMLButtonElement>('button').forEach(button => { button.disabled = !field?.value; });
        });
        const refresh = root.querySelector<HTMLButtonElement>('[data-saved-refresh]');
        if (refresh?.disabled && !refresh.hasAttribute('aria-busy')) {
            refresh.disabled = false;
            if (refresh.closest('details[open]')) refresh.click();
        }
    }
    function forgetSaved(): void {
        document.querySelectorAll<HTMLDetailsElement>('[data-saved-panel]').forEach(panel => {
            panel.open = false;
            const host = panel.querySelector<HTMLElement>('[data-saved-target]');
            if (host) {
                const clean = host.cloneNode(false) as HTMLElement;
                clean.removeAttribute('aria-busy');
                host.replaceWith(clean);
            }
        });
    }
    document.addEventListener('toggle', event => {
        const panel = event.target;
        if (simulated() || !(panel instanceof HTMLDetailsElement) || !panel.open || !panel.matches('[data-saved-panel]')) return;
        panel.querySelector<HTMLButtonElement>('[data-saved-refresh]')?.click();
    }, true);
    document.addEventListener('change', event => {
        const select = event.target;
        if (simulated() || !global.WPSiteSession?.csrfToken || !(select instanceof HTMLSelectElement) || select.name !== 'variantId') return;
        const root = select.closest('[data-add-to-cart]');
        if (root) savedPicker(root);
    });
    document.addEventListener('sky:variant-change', () => {
        if (simulated() || !global.WPSiteSession?.csrfToken) return;
        document.querySelectorAll('[data-add-to-cart]').forEach(savedPicker);
    });
    document.addEventListener('write:success', event => {
        const form = event.target;
        if (simulated() || !(form instanceof HTMLFormElement)) return;
        if (form.matches('[data-user-flow="login"],[data-user-flow="logout"],[data-user-flow="password"],[data-user-flow="reset"]')) {
            forgetSaved();
            return;
        }
        if (!form.matches('[data-saved-action]')) return;
        const origin = form.closest('[data-site-cart]');
        document.querySelectorAll<HTMLDetailsElement>('[data-saved-panel]').forEach(panel => {
            if (!panel.open && origin && origin.contains(panel)) panel.open = true;
            else if (panel.open) panel.querySelector<HTMLButtonElement>('[data-saved-refresh]')?.click();
        });
    });
    global.initSavedPicker = savedPicker;
})(window as WBUITemplatesHost);
