/* ui/dirty_guard.ts — 表单「有未保存改动」的守卫。

 * 契约（模板侧）：
 *   <form data-dirty-guard data-write method="post" action="/admin/x" data-write-target="result" data-write-swap="innerHTML">…
 *     <a href="/admin/list" data-dirty-guard-exit>取消</a>
 *   </form>
 *
 * 三件事：
 * 1. 有改动时给 form 打 data-dirty="1"（CSS 可据此显示「未保存」）；
 * 2. 点 [data-dirty-guard-exit] 或切走页面时先确认（WBUI.confirm / beforeunload）；
 * 3. 提交成功后清标记 —— 仅在收到当前表单的 write:success 后清除。
 *
 * 为什么单独一个文件：dirty 状态是跨控件事实（抽屉关闭、tab 切换都要问它），
 * 挂在某个业务控件里会让其它控件反向依赖它。
 */
(function (global: WBUIGlobalHost) {
    'use strict';
    const uiWords = globalThis.document?.getElementById?.('words-ui')?.dataset;

    // 赋值表达式的类型取左侧声明（WBUIRuntime | WBUIGlobal），外层再收窄一次：
    // 否则在 union 上访问只在 WBUIRuntime 存在的成员（confirm / toast）会报错。
    var WBUI = ((global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime)) as WBUIRuntime;
    global.WBUI = WBUI;

    // 工作区按真实控件归属、正文顺序分组。标题也可以是锚点，不能只查字段的祖先。
    // 复用守卫的提交快照，避免请求期间的第二次修改被目录误清除。
    type Snapshot = Map<string, string>;
    const baselines = new WeakMap<HTMLFormElement, Snapshot>();
    const readers = new WeakMap<HTMLInputElement, () => string>();

    function sectionSnapshot(form: HTMLFormElement, area: Element): Snapshot {
        const targets = Array.from(area.querySelectorAll<HTMLAnchorElement>(':scope > .work-nav a[href^="#"]'))
            .map(link => document.getElementById(link.hash.slice(1)))
            .filter((el): el is HTMLElement => !!el && area.contains(el))
            .sort((a, b) => a.compareDocumentPosition(b) & Node.DOCUMENT_POSITION_FOLLOWING ? -1 : 1);
        const values: Record<string, unknown[]> = Object.create(null);
        let cursor = 0;
        for (const field of Array.from(form.elements)) {
            if (!(field instanceof HTMLInputElement || field instanceof HTMLTextAreaElement || field instanceof HTMLSelectElement)
                || (!field.name && !field.hasAttribute('data-work-watch')) || field.matches(':disabled')
                || ['button', 'reset', 'submit', 'image'].includes(field.type)) continue;
            while (cursor + 1 < targets.length && targets[cursor + 1].compareDocumentPosition(field) & Node.DOCUMENT_POSITION_FOLLOWING) cursor++;
            const group = field.closest<HTMLElement>('[data-work-section]')?.dataset.workSection || targets[cursor]?.getAttribute('id') || '';
            let value: unknown = field.value;
            if (field instanceof HTMLInputElement) {
                value = field.type === 'checkbox' || field.type === 'radio'
                    ? (field.checked ? field.value : null)
                    : readers.get(field)?.() ?? field.value;
            } else if (field instanceof HTMLSelectElement && field.multiple) {
                value = Array.from(field.selectedOptions, opt => opt.value);
            }
            (values[group] ||= []).push([field.name, value]);
        }
        return new Map(Object.entries(values).map(([key, fields]) => [key, JSON.stringify(fields)]));
    }

    function snapshot(form: HTMLFormElement): Snapshot {
        const area = form.closest?.('[data-work-area]');
        if (area) return sectionSnapshot(form, area);
        var parts: string[] = [];
        var data = new FormData(form);
        data.forEach(function (value, key) {
            // 文件字段不参与比较（选同一个文件也可能产生不同对象），按名字记一条即可。
            parts.push(key + '=' + (typeof value === 'string' ? value : '[file]'));
        });
        parts.sort();
        return new Map([['', parts.join('\n')]]);
    }

    function isDirty(form: HTMLFormElement): boolean {
        return form.getAttribute('data-dirty') === '1';
    }

    var pendingBaselines = new WeakMap<HTMLFormElement, Snapshot>();
    var settledByRequest = new WeakSet<HTMLFormElement>();

    function syncDirty(form: HTMLFormElement): void {
        const current = snapshot(form);
        const baseline = baselines.get(form);
        if (!baseline) return;
        const keys = new Set([...baseline.keys(), ...current.keys()]);
        const changed = [...keys].filter(key => current.get(key) !== baseline.get(key));
        if (!changed.length) {
            form.removeAttribute('data-dirty');
            form.removeAttribute('data-work-dirty');
            return;
        }
        if (form.closest?.('[data-work-area]')) {
            const sections = changed.join(' ');
            if (form.dataset.workDirty !== sections) form.dataset.workDirty = sections;
        }
        form.setAttribute('data-dirty', '1');
    }

    function applySaved(form: HTMLFormElement, nextBaseline: Snapshot): void {
        baselines.set(form, nextBaseline);
        syncDirty(form);
        if (isDirty(form)) {
            // 提交期间仍有未保存改动：保持 data-dirty，绝不误标已保存。
            form.removeAttribute('data-save-state');
            return;
        }
        form.setAttribute('data-save-state', 'saved');
        global.setTimeout(function () {
            if (form.isConnected && !isDirty(form)) {
                form.removeAttribute('data-save-state');
            }
        }, 1400);
    }

    function beginSubmit(form: HTMLFormElement): void {
        if (!form || !form.hasAttribute('data-dirty-guard')) { return; }
        if (!pendingBaselines.has(form)) {
            pendingBaselines.set(form, snapshot(form));
        }
    }

    function commitSubmit(form: HTMLFormElement): void {
        if (!form || !form.hasAttribute('data-dirty-guard')) { return; }
        var nextBaseline = pendingBaselines.has(form) ? pendingBaselines.get(form)! : snapshot(form);
        pendingBaselines.delete(form);
        applySaved(form, nextBaseline);
        settledByRequest.add(form);
    }

    function endSubmit(form: HTMLFormElement): void {
        if (!form || form.hasAttribute('aria-busy')) { return; }
        pendingBaselines.delete(form);
        settledByRequest.delete(form);
        if (form.hasAttribute('data-dirty-guard') && baselines.has(form)) {
            syncDirty(form);
        }
    }

    function clear(form: HTMLFormElement | null): void {
        if (!form) { return; }
        pendingBaselines.delete(form);
        settledByRequest.delete(form);
        form.removeAttribute('data-dirty');
        form.removeAttribute('data-work-dirty');
        baselines.set(form, snapshot(form));
    }

    function anyDirty(): boolean {
        var forms = document.querySelectorAll<HTMLFormElement>('form[data-dirty-guard]');
        for (var i = 0; i < forms.length; i++) {
            if (isDirty(forms[i])) { return true; }
        }
        return false;
    }

    function confirmLeave(message: string, onLeave: () => void): void {
        var ui: WBUIRuntime = WBUI;
        ui.confirm(message, onLeave, { danger: true });
    }

    function init(root: ParentNode): void {
        const forms = Array.from(WBUI.$$<HTMLFormElement>('form[data-dirty-guard]', root));
        if (root instanceof HTMLFormElement && root.hasAttribute('data-dirty-guard')) forms.unshift(root);
        forms.forEach(function (form) {
            if (!WBUI.markOnce(form, 'Dirty')) { return; }
            baselines.set(form, snapshot(form));

            var mark = function (): void {
                syncDirty(form);
            };
            var markSaved = function (): void {
                var nextBaseline = pendingBaselines.has(form) ? pendingBaselines.get(form)! : snapshot(form);
                pendingBaselines.delete(form);
                applySaved(form, nextBaseline);
            };
            form.addEventListener('input', mark);
            form.addEventListener('change', mark);
            form.addEventListener('reset', function () {
                global.setTimeout(function () {
                    if (!form.isConnected) { return; }
                    if (WBUI.select && typeof WBUI.select.sync === 'function') {
                        form.querySelectorAll<HTMLSelectElement>('select').forEach(function (sel) {
                            WBUI.select!.sync(sel);
                        });
                    }
                    syncDirty(form);
                }, 0);
            });
            // 局部写表单仅由 request.ts 实际接受的请求调用 beginSubmit/commitSubmit/endSubmit；
            // 前端 cancel/preventDefault 的 submit 不得污染待确认基线。整页提交的表单仍在 submit 时放行离开。
            if (form.hasAttribute('data-write')) {
                form.addEventListener('write:success', function (e) {
                    if (e.target !== form) { return; }
                    if (settledByRequest.delete(form)) { return; }
                    markSaved();
                });
                form.addEventListener('write:error', function (e) {
                    if (e.target !== form) { return; }
                    pendingBaselines.delete(form);
                    syncDirty(form);
                });
            } else {
                form.addEventListener('submit', markSaved);
            }

            var message = form.getAttribute('data-dirty-guard-message') || (uiWords?.uiLeaveDirty || '有未保存的改动，确定离开？');
            var exits = form.querySelectorAll<HTMLElement>('[data-dirty-guard-exit]');
            for (var i = 0; i < exits.length; i++) {
                const exit = exits[i];
                if (!WBUI.markOnce(exit, 'DirtyExit')) { continue; }
                exit.addEventListener('click', function (e) {
                    if (!isDirty(form)) { return; }
                    e.preventDefault();
                    var href = (exit as HTMLAnchorElement).getAttribute('href') || '';
                    confirmLeave(message, function () {
                        clear(form);
                        if (href) { global.location.assign(href); }
                    });
                });
            }
        });
    }

    // form="…" 控件在表单外，事件不经过所属 form。
    function markExternal(event: Event) {
        const field = event.target;
        if (!(field instanceof HTMLInputElement || field instanceof HTMLSelectElement || field instanceof HTMLTextAreaElement)) return;
        const form = field.form;
        if (form?.hasAttribute('data-dirty-guard') && !form.contains(field) && form.closest('[data-work-area]')) syncDirty(form);
    }
    document.addEventListener('input', markExternal);
    document.addEventListener('change', markExternal);

    // 关标签页/刷新：浏览器原生确认（这一步没有可定制的 UI）。
    if (global.addEventListener) {
        global.addEventListener('beforeunload', function (e) {
            if (!anyDirty()) { return; }
            // 现代浏览器按规范只看 preventDefault；returnValue 已被废弃且类型为 boolean。
            e.preventDefault();
        });
    }

    function watch(field: HTMLInputElement, read: () => string) {
        if (!field.form?.closest('[data-work-area]')) return;
        readers.set(field, read);
        syncDirty(field.form);
    }

    const blocked = '[inert], [aria-disabled="true"], [aria-readonly="true"], [data-authz-hidden], [data-permission-hidden]';
    function saveButton(form: HTMLFormElement) {
        if (form.closest(blocked) || form.getAttribute('aria-busy') === 'true' || !form.getClientRects().length) return;
        const selector = form.dataset.workSave || (form.hasAttribute('data-dirty-guard') ? '[data-shortcut~="ctrl+s"]' : '');
        if (!selector) return;
        const buttons = Array.from(form.elements).filter((el): el is HTMLButtonElement | HTMLInputElement =>
            (el instanceof HTMLButtonElement || el instanceof HTMLInputElement) && el.type === 'submit' &&
            el.matches(selector) && !el.matches('[formaction], :disabled') && !el.closest(blocked) && el.getClientRects().length > 0);
        if (buttons.length === 1) return buttons[0];
    }

    // 必须早于 document 上的二次确认与按需加载的目录脚本。只续接同一次保存的成功结果，
    // 重新走原生操作，让 submitter、校验、危险操作确认和成功动作继续由既有基座处理。
    const saving = new WeakSet<HTMLElement>();
    async function saveBefore(event: Event, action: HTMLAnchorElement | HTMLFormElement, submitter?: HTMLElement | null) {
        const area = action.closest<HTMLElement>('[data-work-area]');
        const id = action.getAttribute('data-save-before') || '';
        const main = id && document.getElementById(id);
        const stop = () => { event.preventDefault(); event.stopImmediatePropagation(); };
        const warn = (loading = false) => {
            const words = area?.querySelector<HTMLElement>('[data-work-save-first]')?.dataset;
            const message = loading ? words?.workSaveWait : words?.workSaveFirst;
            if (message) WBUI.toast?.(message, {type:'error'});
        };
        if (!area || !(main instanceof HTMLFormElement) || main === action || !area.contains(main) ||
            !main.matches('[data-work-main][data-write][data-dirty-guard]') || !baselines.has(main)) {
            stop();
            warn();
            return;
        }
        if (saving.has(area) || area.querySelector('form[data-write][aria-busy="true"]')) {
            stop();
            return;
        }
        const location = global.location.href;
        const path = action instanceof HTMLAnchorElement ? action.href : action.getAttribute('action');
        const endpoint = submitter?.getAttribute('formaction');
        const ready = () => {
            if (global.location.href !== location || !action.isConnected || !area.contains(action) || !area.contains(main) ||
                action.getAttribute('data-save-before') !== id || document.getElementById(id) !== main ||
                action.closest(blocked) || main.closest(blocked) || area.hasAttribute('data-work-reload') ||
                (action instanceof HTMLAnchorElement ? action.href : action.getAttribute('action')) !== path) return false;
            if (submitter && (!(submitter instanceof HTMLButtonElement || submitter instanceof HTMLInputElement) ||
                !submitter.isConnected || submitter.form !== action || submitter.matches(':disabled') ||
                !['submit','image'].includes(submitter.type) || submitter.closest(blocked) ||
                submitter.getAttribute('formaction') !== endpoint)) return false;
            syncDirty(main);
            for (const form of area.querySelectorAll<HTMLFormElement>('form[data-dirty-guard]')) {
                if (form === main) continue;
                syncDirty(form);
                if (isDirty(form)) return false;
            }
            return true;
        };
        if (!ready()) {
            stop();
            warn();
            return;
        }
        if (!isDirty(main)) return;
        stop();
        // 富文本扩展异步接管隐藏域。尚未接管时，既不能保存过渡形态，也不能丢下正文直接离开。
        const loading = Array.from(main.elements).some(el => el instanceof HTMLInputElement &&
            el.type === 'hidden' && el.closest('[data-rich-editor]') && !readers.has(el));
        if (loading) {
            warn(true);
            return;
        }
        const button = saveButton(main);
        const leaving = '[data-write-reload], [data-write-nav], [data-write-next]';
        if (!button || main.matches(leaving) || button.matches(leaving) || !WBUI.submitAndWait) {
            warn();
            return;
        }
        saving.add(area);
        try {
            if (!await WBUI.submitAndWait(button)) return;
        } finally {
            saving.delete(area);
        }
        if (!ready() || isDirty(main) || saveButton(main) !== button) {
            warn();
            return;
        }
        if (action instanceof HTMLAnchorElement) action.click();
        else HTMLFormElement.prototype.requestSubmit.call(action, submitter || undefined);
    }
    window.addEventListener('submit', event => {
        if (!event.defaultPrevented && event.target instanceof HTMLFormElement && event.target.matches('[data-write][data-save-before]')) {
            void saveBefore(event, event.target, event.submitter);
        }
    }, true);
    const beforeLink = (event: MouseEvent) => {
        if (event.defaultPrevented || event.button > 1 || !(event.target instanceof Element)) return;
        const link = event.target.closest<HTMLAnchorElement>('a[href][data-save-before]');
        if (link) void saveBefore(event, link);
    };
    window.addEventListener('click', beforeLink, true);
    window.addEventListener('auxclick', beforeLink, true);

    WBUI.dirty = { any: anyDirty, of: isDirty, clear, watch, saveButton, beginSubmit, commitSubmit, endSubmit };
    WBUI.register(init);
})(window as WBUIGlobalHost);
