// 后台局部读取。请求按目标取消，轮询按宿主生命周期调度，错误在当前区域重试。
(function (host: WBUIGlobalHost) {
    const uiWords = globalThis.document?.getElementById?.('words-ui')?.dataset;
    const ui = host.WBUI as WBUIRuntime;
    const pending = new Map<HTMLElement, {source: HTMLElement; action: string; controller: AbortController}>();
    const timers = new Map<HTMLElement, number>();
    let suspended = false;
    const afterSave = new WeakSet<HTMLElement>();
    const paused = new WeakSet<HTMLElement>();
    const started = new WeakSet<HTMLElement>();
    const retry = new WeakMap<Element, () => void>();
    const automatic = '[data-read-trigger][data-read-target]';

    function byID(key: string | undefined) {
        return key?.startsWith('#') ? document.getElementById(key.slice(1)) : null;
    }

    function targetOf(source: HTMLElement) {
        const key = source.dataset.readTarget;
        return key === 'this' ? source : byID(key);
    }

    function visible(el: HTMLElement) {
        if (suspended || !el.isConnected || el.closest('[hidden],[role="tabpanel"][data-state="inactive"]') || el.getClientRects().length === 0) return false;
        // closed details 的首个 summary 仍可见；其内容区域继续按需读取。
        for (let parent = el.parentElement; parent; parent = parent.parentElement) {
            if (parent.matches('details:not([open])') && !parent.querySelector(':scope > summary')?.contains(el)) return false;
        }
        return true;
    }

    function endpoint(source: HTMLElement) {
        return source instanceof HTMLFormElement ? source.getAttribute('action') : source.dataset.readSrc ?? source.getAttribute('href');
    }

    function urlOf(source: HTMLElement, submitter?: HTMLElement | null) {
        const form = source instanceof HTMLFormElement ? source : null;
        if (form && (form.getAttribute('method') || 'get').toLowerCase() !== 'get') return null;
        const raw = endpoint(source);
        if (!raw || !/^\/(?![/\\])/.test(raw)) return null;
        const url = new URL(raw, document.baseURI);
        if (url.origin !== location.origin || url.username || url.password) return null;
        const fields = form || byID(source.dataset.readInclude);
        if (fields instanceof HTMLFormElement) {
            const data = new FormData(fields, submitter);
            for (const name of data.keys()) url.searchParams.delete(name);
            for (const [key, value] of data) {
                if (typeof value === 'string' && key !== 'csrf_token') url.searchParams.append(key, value);
            }
        } else if (source.hasAttribute('data-read-include')) return null;
        return url.pathname + url.search;
    }

    function widget(el: HTMLElement, mode: 'loading' | 'ready' | 'error') {
        if (!el.hasAttribute('data-widget')) return;
        el.dataset.widgetState = mode;
        if (mode === 'loading') delete el.dataset.widgetLoaded;
        else el.dataset.widgetLoaded = '1';
        const skeleton = el.querySelector<HTMLElement>(':scope > [data-slot="skeleton"]');
        const wrap = el.querySelector<HTMLElement>(':scope > [data-widget-error]');
        if (skeleton) skeleton.hidden = mode !== 'loading';
        if (wrap) {
            wrap.hidden = mode !== 'error';
            const status = wrap.querySelector<HTMLElement>('[data-write-status]');
            if (status && mode !== 'error') {
                status.replaceChildren();
                status.removeAttribute('data-tone');
                status.hidden = true;
                status.setAttribute('role', 'status');
            }
        }
    }

    function showError(target: HTMLElement, box: Element | null, message: string, again: () => void) {
        if (afterSave.has(target)) message = uiWords?.uiSavedReadFail || '已保存，但未能刷新显示。请重新读取，无需再次提交。';
        if (target.dataset.readInterval) paused.add(target);
        widget(target, 'error');
        const wrap = target.querySelector<HTMLElement>(':scope > [data-widget-error]');
        const status = wrap?.querySelector<HTMLElement>('[data-write-status]') || box;
        if (status instanceof HTMLElement) {
            status.textContent = message;
            status.hidden = false;
            status.setAttribute('role', 'alert');
            status.setAttribute('data-tone', 'error');
        }
        const button = wrap?.querySelector('[data-widget-retry]');
        if (button) {
            retry.set(button, again);
            return;
        }
        const panel = document.createElement('div');
        panel.className = 'ui-error-panel';
        panel.setAttribute('data-read-error', '');
        panel.setAttribute('role', 'alert');
        panel.textContent = message;
        const btn = document.createElement('button');
        btn.type = 'button';
        btn.className = 'btn btn-sm';
        btn.setAttribute('data-read-retry', '');
        if (target.hasAttribute('data-widget')) btn.setAttribute('data-widget-retry', '');
        btn.textContent = document.querySelector('[data-request-progress]')?.getAttribute('data-retry') || (uiWords?.ufRetry || '重试');
        retry.set(btn, again);
        if (status) status.append(btn);
        else {
            panel.append(btn);
            if (target.matches('a,button')) target.after(panel);
            else target.prepend(panel);
        }
    }

    function prepare(source: HTMLElement, target: HTMLElement, fragment: DocumentFragment) {
        const select = source.dataset.readSelect;
        if (select) {
            const container = select.startsWith('#') && fragment.getElementById(select.slice(1));
            if (!container) return false;
            fragment.replaceChildren(...Array.from(container.childNodes));
        }
        if (fragment.querySelector('script,iframe,object,embed,base,meta,link,style,hx-partial,[data-write-oob],[hx-swap-oob],[data-hx-swap-oob]')) return false;
        for (const el of fragment.querySelectorAll('*')) {
            for (const attr of el.attributes) {
                if (/^on/i.test(attr.name) || attr.name === 'srcdoc') return false;
                if (attr.name === 'formaction' && new URL(attr.value, document.baseURI).origin !== location.origin) return false;
            }
        }
        if (source.dataset.readSwap === 'outerHTML') {
            const next = fragment.firstElementChild;
            // 仅延续组件自己的读取声明。新片段声明的轮询或终态拥有独立生命周期。
            if (next instanceof HTMLElement && next.hasAttribute('data-widget') && target.hasAttribute('data-widget')) {
                for (const key of ['data-read-src','data-read-target','data-read-swap','data-read-include','data-read-trigger']) {
                    const value = target.getAttribute(key);
                    if (value && !next.hasAttribute(key)) next.setAttribute(key, value);
                }
                widget(next, 'ready');
            }
        } else widget(target, 'ready');
        return true;
    }

    function stop(el: HTMLElement) {
        const timer = timers.get(el);
        if (timer !== undefined) clearTimeout(timer);
        timers.delete(el);
    }

    function cancel(target: HTMLElement) {
        pending.get(target)?.controller.abort();
        pending.delete(target);
    }

    function schedule(el: HTMLElement) {
        stop(el);
        const interval = Number(el.dataset.readInterval);
        if (paused.has(el) || !Number.isSafeInteger(interval) || interval <= 0 || interval > 2147483647 || !visible(el) || document.hidden) return;
        timers.set(el, window.setTimeout(() => {
            timers.delete(el);
            if (!document.hidden && visible(el)) void read(el);
        }, interval));
    }

    async function read(source: HTMLElement, submitter?: HTMLElement | null, committed?: () => void) {
        const target = targetOf(source);
        if (suspended || !source.isConnected || !target || !ui.writeBase) return;
        let action: string | null = null;
        try { action = urlOf(source, submitter); }
        catch { /* 地址或提交按钮已失效，按无效配置处理。 */ }
        const swap = source.dataset.readSwap ?? 'innerHTML';
        const old = pending.get(target);
        if (old?.source === source && old.action === action) return;
        cancel(target);
        paused.delete(target);
        stop(target);
        stop(source);
        target.querySelector(':scope > [data-read-error]')?.remove();
        if (target.matches('a,button') && target.nextElementSibling?.hasAttribute('data-read-error')) target.nextElementSibling.remove();
        const again = () => {
            if (!(source instanceof HTMLFormElement)) return void read(source, null, committed);
            if (submitter && (!(submitter instanceof HTMLButtonElement || submitter instanceof HTMLInputElement)
                || submitter.form !== source || submitter.matches(':disabled') || !['submit','image'].includes(submitter.type))) return;
            HTMLFormElement.prototype.requestSubmit.call(source, submitter || undefined);
        };
        if (!action || (swap !== 'innerHTML' && swap !== 'outerHTML')) {
            showError(target, null, (uiWords?.uiReadConfig || '读取配置无效，请刷新页面'), again);
            return;
        }
        const controller = new AbortController();
        // 复用同一个 DOM 节点更新配置时，旧响应也不得按新声明交换或展示错误。
        const address = endpoint(source);
        const select = source.dataset.readSelect;
        pending.set(target, {source, action, controller});
        widget(target, 'loading');
        try {
            const ok = await ui.writeBase.request({
                method:'GET', action, source, target, swap, signal:controller.signal,
                isCurrent: () => source.isConnected && targetOf(source) === target && endpoint(source) === address
                    && (source.dataset.readSwap ?? 'innerHTML') === swap && source.dataset.readSelect === select,
                prepare: fragment => prepare(source, target, fragment),
                onError: (message, box) => showError(target, box, message, again)
            });
            if (ok && pending.get(target)?.controller === controller) {
                afterSave.delete(target);
                if (source.isConnected) committed?.();
            }
        } finally {
            if (pending.get(target)?.controller === controller) {
                pending.delete(target);
                if (target.isConnected && target.dataset.readInterval) schedule(target);
            }
        }
    }

    ui.readFilter = (source, committed) => { void read(source, null, committed); };

    function load(el: HTMLElement) {
        if (paused.has(el) || !visible(el) || started.has(el)) return;
        started.add(el);
        intersection?.unobserve(el);
        if (el.dataset.readTrigger === 'poll' || el.dataset.widgetLoaded) schedule(el);
        else void read(el);
    }

    const intersection = typeof IntersectionObserver === 'function' ? new IntersectionObserver(entries => {
        for (const item of entries) if (item.isIntersecting) load(item.target as HTMLElement);
    }) : null;

    function update(el: HTMLElement) {
        if (!visible(el)) {
            intersection?.unobserve(el);
            stop(el);
            if (pending.has(el)) {
                cancel(el);
                started.delete(el);
            }
            return;
        }
        if (started.has(el)) {
            if (el.dataset.readInterval && !pending.has(el) && !timers.has(el)) schedule(el);
        } else if (el.dataset.readTrigger === 'intersect' && intersection) intersection.observe(el);
        else load(el);
    }

    function scan(scope: ParentNode) {
        if (scope instanceof HTMLElement && scope.matches(automatic)) update(scope);
        scope.querySelectorAll<HTMLElement>(automatic).forEach(update);
    }

    // 保存后让已看过的侧栏记录失效。未展开、已折叠的组件仍按原有显隐和相交规则加载。
    document.addEventListener('write:success', event => {
        const owner = event.target;
        if (!(owner instanceof HTMLFormElement) || (owner.hasAttribute('data-write-reload') && !ui.dirty?.any())) return;
        const area = owner.closest('[data-work-area]');
        if (!area) return;
        for (const widget of area.querySelectorAll<HTMLElement>('.work-side [data-work-refresh] [data-widget][data-read-trigger]')) {
            if (!widget.dataset.widgetLoaded && !pending.has(widget)) continue;
            cancel(widget);
            started.delete(widget);
            delete widget.dataset.widgetLoaded;
            afterSave.add(widget);
            update(widget);
        }
    });

    ui.register(scan, scope => {
        if (scope instanceof HTMLElement && !scope.isConnected) scan(scope);
        for (const [target, task] of pending) {
            if (!target.isConnected || !task.source.isConnected) cancel(target);
        }
        for (const el of timers.keys()) if (!el.isConnected) stop(el);
    });
    window.addEventListener('pagehide', () => {
        suspended = true;
        for (const el of timers.keys()) stop(el);
        for (const target of pending.keys()) {
            started.delete(target);
            cancel(target);
        }
    });
    window.addEventListener('pageshow', () => {
        if (!suspended) return;
        suspended = false;
        scan(document);
    });
    // 页签、折叠内容、动态组件共用原生显隐语义，无需控件转发特定加载事件。
    new MutationObserver(records => {
        for (const record of records) if (record.target instanceof Element) scan(record.target);
    }).observe(document.documentElement, {attributes:true, subtree:true, attributeFilter:['hidden','open']});
    document.addEventListener('visibilitychange', () => {
        document.querySelectorAll<HTMLElement>('[data-read-interval]').forEach(el => {
            if (document.hidden) stop(el);
            else update(el);
        });
    });

    document.addEventListener('click', event => {
        const el = event.target;
        if (!(el instanceof Element) || event.defaultPrevented || event.button !== 0 || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
        const button = el.closest('[data-read-retry],[data-widget-retry]');
        if (button) {
            event.preventDefault();
            retry.get(button)?.();
            return;
        }
        const source = el.closest<HTMLElement>('button[data-read-target],a[data-read-target]');
        if (!source || source.hasAttribute('download') || source instanceof HTMLAnchorElement && source.target && source.target !== '_self') return;
        event.preventDefault();
        if (!source.matches(':disabled,[aria-disabled="true"]')) void read(source);
    });

    document.addEventListener('submit', event => {
        const form = event.target;
        if (!(form instanceof HTMLFormElement) || event.defaultPrevented) return;
        if (form.hasAttribute('data-widget-filter') && form.id) {
            event.preventDefault();
            for (const el of document.querySelectorAll<HTMLElement>('[data-widget][data-read-include]')) {
                if (byID(el.dataset.readInclude) !== form || !el.dataset.widgetLoaded && !pending.has(el)) continue;
                if (visible(el)) void read(el);
                else {
                    cancel(el);
                    started.delete(el);
                    delete el.dataset.widgetLoaded;
                }
            }
        } else if (form.hasAttribute('data-read-target')) {
            event.preventDefault();
            stop(form);
            void read(form, event.submitter);
        }
    });

    document.addEventListener('input', event => {
        const field = event.target;
        if (!(field instanceof HTMLInputElement)) return;
        const form = field.form;
        if (!form || byID(form.dataset.readSearch) !== field) return;
        stop(form);
        const target = targetOf(form);
        if (target) cancel(target);
        if (event instanceof InputEvent && event.isComposing) return;
        timers.set(form, window.setTimeout(() => {
            timers.delete(form);
            if (visible(form)) HTMLFormElement.prototype.requestSubmit.call(form);
        }, Number(form.dataset.readDelay) || 300));
    });
})(window as WBUIGlobalHost);
