(function (global: WBUITemplatesHost) {
    'use strict';
    const runtime = global.WBUI as WBUIRuntime | undefined;
    if (!runtime || global.accountExtras) return;
    global.accountExtras = {
        clear: clearBusiness,
        enable(root: SiteUserRoot): void {
            root.querySelectorAll<HTMLButtonElement>('[data-user-business-load]').forEach(button => {
                button.disabled = !root._userAuthenticated || !!root._userPreviewState;
            });
        }
    };
    function clearBusiness(root: SiteUserRoot): void {
        root.querySelectorAll<HTMLElement>('[data-user-business-result]').forEach(host => {
            const next = host.cloneNode(false) as HTMLElement;
            next.removeAttribute('aria-busy');
            host.replaceWith(next);
        });
    }
    // 业务卡片的 DOM 身份只属于本账号组件宿主；重复加载与多实例均不会互写。
    runtime.registerControl<HTMLElement>('[data-user-business-result] > section', 'UserBusinessCard', card => {
        const host = card.parentElement;
        if (!host?.id) return;
        const ids = new Map<string, string>();
        const rootID = host.id + '-card';
        if (card.id) ids.set(card.id, rootID);
        card.querySelectorAll<HTMLElement>('[id]').forEach(node => ids.set(node.id, host.id + '-' + node.id));
        card.id = rootID;
        card.querySelectorAll<HTMLElement>('[id]').forEach(node => { node.id = ids.get(node.id) || node.id; });
        [card, ...card.querySelectorAll<HTMLElement>('*')].forEach(node => {
            for (const key of ['data-read-target', 'data-write-target']) {
                const target = node.getAttribute(key);
                if (target?.startsWith('#') && ids.has(target.slice(1))) node.setAttribute(key, '#' + ids.get(target.slice(1))!);
            }
            for (const key of ['for', 'form', 'aria-controls', 'aria-describedby', 'aria-labelledby']) {
                const value = node.getAttribute(key);
                if (value) node.setAttribute(key, value.split(/\s+/).map(id => ids.get(id) || id).join(' '));
            }
        });
    });
})(window as WBUITemplatesHost);
