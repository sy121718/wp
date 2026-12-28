(function (global: WBUITemplatesHost) {
    'use strict';
    if (global.initRecentViews) return;
    const initialized = new WeakSet<HTMLFormElement>();
    const bound = new WeakSet<HTMLFormElement>();
    const active = new WeakSet<HTMLFormElement>();
    const visited = new Set<string>();
    const timers = new Map<string, number>();
    const selector = 'form[data-recent-form]';
    const forms = () => document.querySelectorAll<HTMLFormElement>(selector);
    const key = (form: HTMLFormElement) => 'shop.recent:' + form.querySelector<HTMLInputElement>('[name="projectId"]')!.value;
    function update(form: HTMLFormElement, history: string): void {
        const on = !!history;
        form.querySelector<HTMLInputElement>('[name="history"]')!.value = history;
        form.querySelector<HTMLInputElement>('[name="consent"]')!.value = String(!on);
        const enable = form.querySelector<HTMLButtonElement>('[data-recent-enable]')!;
        enable.disabled = false;
        enable.hidden = on;
        form.querySelector<HTMLElement>('[data-recent-clear]')!.hidden = !on;
        form.querySelector<HTMLElement>('[data-recent-notice]')!.hidden = on;
    }
    function clear(form: HTMLFormElement): void {
        const name = key(form);
        try { sessionStorage.removeItem(name); } catch { /* 浏览器禁用本地存储。 */ }
        visited.delete(name);
        clearTimeout(timers.get(name));
        timers.delete(name);
        forms().forEach(other => {
            if (key(other) !== name) return;
            // 切换主体时断开旧请求的交换目标，禁止清空后迟到回填。
            active.delete(other);
            const target = other.querySelector<HTMLElement>('[data-write-result]')!;
            const clean = target.cloneNode(false) as HTMLElement;
            clean.removeAttribute('aria-busy');
            target.replaceWith(clean);
            update(other, '');
        });
    }
    global.initRecentViews = root => {
        root.querySelectorAll<HTMLFormElement>(selector).forEach(form => {
            if (initialized.has(form) || global.WPSitePreview?.active) return;
            initialized.add(form);
            if (!bound.has(form)) {
                bound.add(form);
                form.addEventListener('submit', () => active.add(form));
                form.querySelector('[data-recent-clear]')!.addEventListener('click', () => clear(form));
                const status = form.querySelector('[data-write-status]')!;
                // 站点已停用或身份校验失败时，保留原生错误提示，撤回失效记录。
                new MutationObserver(() => {
                    if (status.getAttribute('role') === 'alert' && active.has(form)) clear(form);
                }).observe(status, {attributes: true, attributeFilter: ['role']});
            }
            const name = key(form);
            let history = '';
            try { history = sessionStorage.getItem(name) || ''; } catch { /* 未开启时不发请求。 */ }
            update(form, history);
            if (!history || visited.has(name)) return;
            // 同页加购和购物车共用一次校验；优先使用带当前商品的实例。
            if (!form.querySelector('[name="variantId"]') &&
                Array.from(forms()).some(other => key(other) === name && other.querySelector('[name="variantId"]'))) return;
            visited.add(name);
            form.requestSubmit();
        });
    };
    document.addEventListener('write:success', event => {
        const form = event.target;
        if (!(form instanceof HTMLFormElement) || global.WPSitePreview?.active) return;
        if (form.matches('[data-user-flow="login"],[data-user-flow="logout"],[data-user-flow="password"],[data-user-flow="reset"]')) {
            forms().forEach(clear);
            return;
        }
        if (!form.matches(selector) || !form.isConnected || !active.delete(form)) return;
        const target = form.querySelector<HTMLElement>('[data-write-result]')!;
        const record = target.querySelector<HTMLElement>('[data-recent-record]');
        const history = record?.dataset.recentRecord;
        if (!history) {
            if (target.querySelector('[data-recent-ended]')) {
                const message = target.firstElementChild?.cloneNode(true);
                clear(form);
                if (message) form.querySelector('[data-write-result]')!.append(message);
            }
            return;
        }
        const name = key(form);
        const expires = Number(record.dataset.recentExpires);
        const remaining = expires * 1000 - Date.now();
        if (!Number.isSafeInteger(expires) || remaining <= 0) {
            clear(form);
            return;
        }
        clearTimeout(timers.get(name));
        timers.set(name, window.setTimeout(() => clear(form), remaining));
        try { sessionStorage.setItem(name, history); } catch { /* 仅本页显示。 */ }
        visited.add(name);
        forms().forEach(other => {
            if (key(other) !== name) return;
            if (other !== form) other.querySelector('[data-write-result]')!.replaceChildren(record.cloneNode(true));
            update(other, history);
        });
    });
    global.addEventListener('pageshow', event => {
        if (!(event instanceof PageTransitionEvent) || !event.persisted) return;
        visited.clear();
        forms().forEach(form => {
            form.querySelector('[data-write-result]')?.replaceChildren();
            initialized.delete(form);
            const root = form.closest('[data-site-cart]');
            if (root && global.WPSiteSession?.csrfToken) global.initRecentViews?.(root);
        });
    });
})(window as WBUITemplatesHost);
