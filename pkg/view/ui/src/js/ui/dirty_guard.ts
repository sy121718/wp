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

    function snapshot(form: HTMLFormElement): string {
        var parts: string[] = [];
        var data = new FormData(form);
        data.forEach(function (value, key) {
            // 文件字段不参与比较（选同一个文件也可能产生不同对象），按名字记一条即可。
            parts.push(key + '=' + (typeof value === 'string' ? value : '[file]'));
        });
        parts.sort();
        return parts.join('\n');
    }

    function isDirty(form: HTMLFormElement): boolean {
        return form.getAttribute('data-dirty') === '1';
    }

    var pendingBaselines = new WeakMap<HTMLFormElement, string>();
    var settledByRequest = new WeakSet<HTMLFormElement>();

    function syncDirty(form: HTMLFormElement): void {
        if (snapshot(form) === form.dataset['wbuiBaseline']) {
            form.removeAttribute('data-dirty');
            return;
        }
        form.setAttribute('data-dirty', '1');
    }

    function applySaved(form: HTMLFormElement, nextBaseline: string): void {
        form.dataset['wbuiBaseline'] = nextBaseline;
        if (snapshot(form) !== nextBaseline) {
            // 提交期间仍有未保存改动：保持 data-dirty，绝不误标已保存。
            form.setAttribute('data-dirty', '1');
            form.removeAttribute('data-save-state');
            return;
        }
        form.removeAttribute('data-dirty');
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
        if (form.hasAttribute('data-dirty-guard') && form.dataset['wbuiBaseline'] !== undefined) {
            syncDirty(form);
        }
    }

    function clear(form: HTMLFormElement | null): void {
        if (!form) { return; }
        pendingBaselines.delete(form);
        settledByRequest.delete(form);
        form.removeAttribute('data-dirty');
        form.dataset['wbuiBaseline'] = snapshot(form);
    }

    function anyDirty(): boolean {
        var forms = document.querySelectorAll<HTMLFormElement>('form[data-dirty-guard]');
        for (var i = 0; i < forms.length; i++) {
            if (isDirty(forms[i])) { return true; }
        }
        return false;
    }

    function confirmLeave(message: string, onLeave: () => void): void {
        // 显式标注：WBUI 在 IIFE 内是 WBUIRuntime，但 global.confirm 只有宿主持有，
        // 两者不能混着访问。
        var ui: WBUIRuntime = WBUI;
        if (ui.confirm) {
            ui.confirm(message, onLeave, { danger: true });
            return;
        }
        if (global.confirm && global.confirm(message)) { onLeave(); }
    }

    function init(root: ParentNode): void {
        const forms = Array.from(WBUI.$$<HTMLFormElement>('form[data-dirty-guard]', root));
        if (root instanceof HTMLFormElement && root.hasAttribute('data-dirty-guard')) forms.unshift(root);
        forms.forEach(function (form) {
            if (!WBUI.markOnce(form, 'Dirty')) { return; }
            form.dataset['wbuiBaseline'] = snapshot(form);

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

    // 关标签页/刷新：浏览器原生确认（这一步没有可定制的 UI）。
    if (global.addEventListener) {
        global.addEventListener('beforeunload', function (e) {
            if (!anyDirty()) { return; }
            // 现代浏览器按规范只看 preventDefault；returnValue 已被废弃且类型为 boolean。
            e.preventDefault();
        });
    }

    WBUI.dirty = { any: anyDirty, of: isDirty, clear: clear, beginSubmit: beginSubmit, commitSubmit: commitSubmit, endSubmit: endSubmit };
    WBUI.register(init);
})(window as WBUIGlobalHost);
