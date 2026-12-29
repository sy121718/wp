// 后台与访客表单按原生提交语义收集字段。不同端点共用表单时，提交按钮自己声明交换和成功动作。
(function (host: WBUIGlobalHost) {
    const uiWords = globalThis.document?.getElementById?.('words-form')?.dataset;
    const ui = host.WBUI as WBUIRuntime;
    const busy = new WeakSet<HTMLFormElement>();
    const started = new WeakSet<HTMLFormElement>();
    const replacing = new WeakMap<Element, AbortController>();

    function insideOwnerScope(el: Element, owner: Element): boolean {
        for (let cur: Element | null = el; cur && cur !== owner; cur = cur.parentElement) {
            if (cur.tagName === 'FORM' ||
                (typeof cur.hasAttribute === 'function' && (cur.hasAttribute('data-write-host') || cur.hasAttribute('data-widget')))) {
                return false;
            }
        }
        return true;
    }

    function targetOf(form: HTMLFormElement, source: HTMLElement): Element | null {
        const key = source.getAttribute('data-write-target') || '';
        if (key === 'this') return form;
        if (key === 'result') {
            return Array.from(form.querySelectorAll('[data-write-result]')).find(el => insideOwnerScope(el, form)) || null;
        }
        return key.startsWith('#') ? document.getElementById(key.slice(1)) : null;
    }

    function bodyOf(form: HTMLFormElement, button: HTMLElement | null, source: HTMLElement) {
        const data = new FormData(form, button);
        const included = source.getAttribute('data-write-include')?.trim();
        if (included) {
            const forms = new Map<HTMLFormElement, FormData>();
            for (const token of included.split(/\s+/)) {
                const [id, field, extra] = token.split(':');
                const other = document.getElementById(id);
                if (!(other instanceof HTMLFormElement) || other === form || field === '' || extra !== undefined)
                    throw new Error((uiWords?.uiFormExtra || '附加表单配置无效'));
                if (!forms.has(other)) forms.set(other, new FormData(other));
                for (const [key, value] of forms.get(other)!) {
                    if (key !== 'csrf_token' && (!field || field === key)) data.append(key, value);
                }
            }
        }
        if (form.getAttribute('enctype')?.toLowerCase() === 'multipart/form-data') return data;
        const params = new URLSearchParams();
        for (const [key, value] of data) {
            if (typeof value !== 'string') throw new Error((uiWords?.uiMultipart || '文件上传需要 multipart/form-data'));
            params.append(key, value.replace(/\r\n|\r|\n/g, '\r\n'));
        }
        return params;
    }

    function isHiddenAncestor(el: Element | null | undefined): boolean {
        for (let cur = el; cur; cur = cur.parentElement) {
            if (cur.classList?.contains('hidden-form') || (typeof cur.hasAttribute === 'function' && cur.hasAttribute('hidden'))) {
                return true;
            }
        }
        return false;
    }

    function statusBoxOf(form: HTMLFormElement): HTMLElement | null {
        const hidden = form.classList.contains('hidden-form') || form.hasAttribute('hidden') || isHiddenAncestor(form.parentElement);
        if (!hidden) {
            const own = Array.from(form.querySelectorAll<HTMLElement>('[data-write-status]')).find(b =>
                insideOwnerScope(b, form) && !isHiddenAncestor(b.parentElement));
            if (own) return own;
        }
        const host = form.closest('[data-write-host]');
        if (!host || isHiddenAncestor(host)) return null;
        const boxes = Array.from(host.querySelectorAll<HTMLElement>('[data-write-status]')).filter(b =>
            !b.closest('form') && !b.closest('[data-widget]') &&
            b.closest('[data-write-host]') === host && !isHiddenAncestor(b.parentElement));
        return boxes.length === 1 ? boxes[0] : null;
    }

    function report(form: HTMLFormElement, message: string) {
        const box = statusBoxOf(form);
        if (!box) {
            ui?.toast?.(message, {type:'error'});
            return;
        }
        box.textContent = message;
        box.hidden = false;
        box.setAttribute('role', 'alert');
        box.setAttribute('data-tone', 'error');
    }

    async function send(form: HTMLFormElement, button: HTMLElement | null): Promise<boolean> {
        if (!form.isConnected || busy.has(form) || button?.matches(':disabled')) return false;
        const source = button?.hasAttribute('formaction') ? button : form;
        const target = targetOf(form, source);
        const swap = source.getAttribute('data-write-swap');
        const replace = source.getAttribute('data-write-sync') === 'replace';
        const actionAttr = source === form ? 'action' : 'formaction';
        const action = source.getAttribute(actionAttr);
        const base = ui?.writeBase;
        if (!base || !target || !action || form.getAttribute('method')?.toLowerCase() !== 'post' || !/^\/(?![/\\])/.test(action) ||
            (swap !== 'innerHTML' && swap !== 'outerHTML' && swap !== 'delete' && !(swap === 'morph' && ui.morphHTML)) ||
            button?.hasAttribute('formenctype') ||
            (button?.hasAttribute('formmethod') && button.getAttribute('formmethod')?.toLowerCase() !== 'post')) {
            report(form, (uiWords?.uiBadForm || '表单配置无效，请刷新页面'));
            return false;
        }

        // 刷新型表单按目标取代在途请求。普通写表单保持提交锁，不取消已经发出的业务写入。
        const controller = replace ? new AbortController() : null;
        if (controller) {
            replacing.get(target)?.abort();
            replacing.set(target, controller);
        } else busy.add(form);
        const disabled: (HTMLButtonElement | HTMLInputElement)[] = [];
        try {
            // 先收集数据，再锁定本表单的按钮。form.elements 包含外部提交按钮，并排除归属其他表单的控件。
            const body = bodyOf(form, button, source);
            const pending = base.request({
                method:'POST', action, form, submitter:button, target, body, swap, signal:controller?.signal,
                isCurrent: () => form.isConnected && !form.closest('[data-drawer][aria-hidden="true"]')
                    && form.hasAttribute('data-write') && form.getAttribute('method')?.toLowerCase() === 'post'
                    && (!button || button.isConnected && (button instanceof HTMLButtonElement || button instanceof HTMLInputElement) && button.form === form && !button.closest('[data-drawer][aria-hidden="true"]'))
                    && source.getAttribute(actionAttr) === action && source.getAttribute('data-write-swap') === swap
                    && targetOf(form, source) === target
            });
            if (controller) return await pending;
            for (const el of Array.from(form.elements)) {
                if ((el instanceof HTMLButtonElement || el instanceof HTMLInputElement && el.type === 'submit')
                    && !el.matches(':disabled')) {
                    disabled.push(el);
                    el.disabled = true;
                }
            }
            return await pending;
        } catch {
            report(form, (uiWords?.uiSubmitFail || '表单提交失败，请检查输入'));
            return false;
        } finally {
            for (const el of disabled) el.disabled = false;
            if (controller) {
                if (replacing.get(target) === controller) replacing.delete(target);
            } else busy.delete(form);
        }
    }

    // 点击会同步执行原生约束校验、编辑器序列化及 submit。被取消时不留监听，
    // 避免把之后的一次正常保存误当成原操作的成功回执。
    const waiting = new WeakMap<HTMLElement, (pending: Promise<boolean>) => void>();
    ui.submitAndWait = button => {
        let accepted: Promise<boolean> | undefined;
        waiting.set(button, pending => { accepted = pending; });
        try {
            button.click();
            return accepted;
        } finally {
            waiting.delete(button);
        }
    };

    document.addEventListener('submit', event => {
        const form = event.target;
        if (event.defaultPrevented || !(form instanceof HTMLFormElement) || !form.matches('form[data-write]')) return;
        if (!form.hasAttribute('data-write-target') && !event.submitter?.hasAttribute('data-write-target')
            && !form.querySelector('[formaction][data-write-target]')) return;
        event.preventDefault();
        if (host.WPSitePreview?.active) return;
        const pending = send(form, event.submitter);
        if (event.submitter) waiting.get(event.submitter)?.(pending);
    });

    // 动态插入和主动重扫都经过控件基座。同一表单只自动触发一次，不让后台返回的表单递归自提交。
    const automatic = 'form[data-write][data-write-auto][data-write-target]';
    function start(form: HTMLFormElement) {
        if (!form.isConnected || started.has(form)) return;
        started.add(form);
        HTMLFormElement.prototype.requestSubmit.call(form);
    }
    ui.register?.(scope => {
        if (scope instanceof HTMLFormElement && scope.matches(automatic)) start(scope);
        scope.querySelectorAll<HTMLFormElement>(automatic).forEach(start);
    });
})(window as WBUIGlobalHost);
