/* ui/confirm.js — 原始控件：确认框（替代原生 confirm 与内联 onclick/onsubmit）。
 *
 * 用法（声明式，不写内联 JS）：
 *   <form method="post" action="…" data-confirm="确定删除？">…</form>
 *   <button type="submit" form="f1" data-confirm="确认删除？" data-confirm-danger>删除</button>
 *   <a href="/x" data-confirm="确定离开？">…</a>
 *
 * 可选属性：
 *   data-confirm-title   标题（默认「请确认」）
 *   data-confirm-ok      确认按钮文案（默认「确定」）
 *   data-confirm-cancel  取消按钮文案（默认「取消」）
 *   data-confirm-danger  危险操作：确认按钮走危险色
 *
 * 为什么用 <dialog>：showModal() 自带原生模态语义（焦点陷阱、inert 背景、Esc 关闭），
 * 这些自己拿 div 拼要写一堆还容易出错（读屏读不到上下文、Tab 能跑出弹窗）。
 * 内联 onclick/onsubmit 在这里被彻底去掉：模板里只留一个属性。
 */
(function (global: WBUIGlobalHost) {
    'use strict';
    const uiWords = globalThis.document?.getElementById?.('words-ui')?.dataset;

    var WBUI = (global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime);
    global.WBUI = WBUI;
    WBUI.controls = WBUI.controls || [];

    // 打开确认框所需的全部事实；onOk 为确认后的动作。
    interface ConfirmRequest {
        title: string;
        message: string;
        ok: string;
        cancel: string;
        danger: boolean;
        alertOnly: boolean;
        onOk: (() => void) | null;
        onCancel?: () => void;
    }

    var dlg: HTMLDialogElement | null = null;
    var msgEl: HTMLElement | null = null;
    var titleEl: HTMLElement | null = null;
    var okBtn: HTMLButtonElement | null = null;
    var cancelBtn: HTMLButtonElement | null = null;
    var pending: ConfirmRequest | null = null;   // 等待确认的动作
    var openerEl: HTMLElement | null = null;
    var CONFIRM_LAYER_ID = 'wb-confirm';

    // elementOf 事件目标收窄：只有 Element 才有 closest / getAttribute。
    function elementOf(target: EventTarget | null): Element | null {
        return target instanceof Element ? target : null;
    }

    function build() {
        if (dlg) { return; }
        var dialog = document.createElement('dialog');
        dialog.className = 'wb-confirm';
        dialog.setAttribute('role', 'alertdialog');
        dialog.innerHTML =
            '<form method="dialog" class="wb-confirm-inner">' +
            '  <h3 class="wb-confirm-title"></h3>' +
            '  <p class="wb-confirm-msg"></p>' +
            '  <div class="wb-confirm-actions">' +
            '    <button type="button" class="btn wb-confirm-cancel"></button>' +
            '    <button type="submit" class="btn btn-primary wb-confirm-ok" value="ok"></button>' +
            '  </div>' +
            '</form>';
        document.body.appendChild(dialog);
        titleEl = dialog.querySelector<HTMLElement>('.wb-confirm-title');
        msgEl = dialog.querySelector<HTMLElement>('.wb-confirm-msg');
        okBtn = dialog.querySelector<HTMLButtonElement>('.wb-confirm-ok');
        cancelBtn = dialog.querySelector<HTMLButtonElement>('.wb-confirm-cancel');
        dlg = dialog;

        cancelBtn?.addEventListener('click', function () { cancel(); });
        // 确定按钮**不依赖** <dialog> 的 close 事件结算回调：部分环境关闭后不派发
        // close（实测 Edge 154 连空白页的 dialog.close() 都不派发），只靠 close 会让
        // 发布确认这类流程静默丢动作。点击即结算，close 事件退为兜底（pending 先清空，不会双发）。
        okBtn?.addEventListener('click', function () { resolvePending(true); });
        // Esc 自己处理，不依赖 <dialog> 的原生 Esc：原生 Esc 属于浏览器的 default action，
        // 合成键盘事件（自动化 / 部分嵌入环境）不产生它 —— 实测原生 <dialog> 在 CDP 下按
        // Esc 不关。依赖它就等于「能手动用、测不到、真出问题时没有兜底」。
        dialog.addEventListener('keydown', function (e) {
            if (e.key !== 'Escape') { return; }
            e.preventDefault();
            e.stopPropagation();
            cancel();
        });
        dialog.addEventListener('cancel', function (e) {
            e.preventDefault();
            cancel();
        });
        dialog.addEventListener('close', function () {
            if (dialog.open) { return; } // 前一次关闭事件迟到时，不能结算新对话框。
            if (WBUI.layer) { WBUI.layer.pop(CONFIRM_LAYER_ID); }
            if (WBUI.motion) { WBUI.motion.cancel(dialog); }
            var restore = openerEl;
            openerEl = null;
            var confirmed = dialog.returnValue === 'ok';
            // Esc 关闭时 returnValue 为空串，等同于取消。
            resolvePending(confirmed);
            if (!confirmed && restore && restore.isConnected && restore.focus) { restore.focus(); }
        });
    }

    // resolvePending 结算一次待确认动作；按钮点击与 close 事件共用，pending 先清空保证只执行一次。
    function resolvePending(confirmed: boolean) {
        var act = confirmed ? pending?.onOk : pending?.onCancel;
        pending = null;
        if (act) { act(); }
    }

    // openDialog 统一入口：声明式（data-confirm）与代码调用（WBUI.confirm / WBUI.alert）
    // 两条路都走这里，视觉与键盘行为不会分叉。
    function openDialog(o: ConfirmRequest) {
        build();
        if (!dlg || !titleEl || !msgEl || !okBtn || !cancelBtn) { return; }
        if (WBUI.motion) { WBUI.motion.cancel(dlg); }
        pending = o;
        // is-alert：只留「确定」，取消按钮靠 CSS 隐去（不依赖 [hidden]，ui.css 不引别的样式表）。
        dlg.classList.toggle('is-alert', !!o.alertOnly);
        titleEl.textContent = o.title || (uiWords?.uiAskConfirm || '请确认');
        msgEl.textContent = (o.message || '').trim() || (o.danger ? (uiWords?.uiRiskConfirm || '此操作具有风险，确定继续吗？') : (uiWords?.uiProceed || '确定执行该操作？'));
        okBtn.textContent = o.ok || (uiWords?.uiConfirm || '确定');
        cancelBtn.textContent = o.cancel || (uiWords?.uiActCancel || '取消');
        okBtn.classList.toggle('btn-danger', !!o.danger);
        var active = document.activeElement as HTMLElement | null;
        openerEl = active && active !== document.body && typeof active.focus === 'function' ? active : null;
        dlg.returnValue = '';
        dlg.showModal();
        if (WBUI.layer) {
            WBUI.layer.push(CONFIRM_LAYER_ID, {
                element: dlg,
                trigger: openerEl,
                closeOnOutside: false,
                closeOnEscape: true,
                restoreFocus: false,
                onDismiss: function () { cancel(); }
            });
        }
        okBtn.focus();
    }

    function open(el: Element, run: () => void, dangerOverride?: boolean) {
        const danger = !!dangerOverride || el.hasAttribute('data-confirm-danger');
        openDialog({
            title: el.getAttribute('data-confirm-title') || (uiWords?.uiAskConfirm || '请确认'),
            message: (el.getAttribute('data-confirm') || '').trim() || (danger ? (uiWords?.uiRiskConfirm || '此操作具有风险，确定继续吗？') : (uiWords?.uiProceed || '确定执行该操作？')),
            ok: el.getAttribute('data-confirm-ok') || (uiWords?.uiConfirm || '确定'),
            cancel: el.getAttribute('data-confirm-cancel') || (uiWords?.uiActCancel || '取消'),
            danger,
            alertOnly: false,
            onOk: run
        });
    }

    function cancel() {
        if (!dlg || !pending) { return; }
        var target = dlg;
        if (WBUI.layer) { WBUI.layer.pop(CONFIRM_LAYER_ID); }
        target.returnValue = 'cancel';
        var doClose = function () { target.close(); };
        if (WBUI.motion) {
            WBUI.motion.close(target, doClose, { topLayer: true });
        } else { doClose(); }
        var restore = openerEl;
        openerEl = null;
        resolvePending(false);
        if (restore && restore.isConnected && restore.focus) { restore.focus(); }
    }

    // 原生 submit 同时覆盖键盘、外部按钮和 requestSubmit。按钮文案优先，一次提交只确认一次。
    // 仅有 data-confirm-danger 或 data-confirm 为空白时同样强制确认，绝不静默放行危险提交。
    const confirmed = new WeakSet<HTMLFormElement>();
    document.addEventListener('submit', function (e) {
        const form = e.target;
        if (e.defaultPrevented || !(form instanceof HTMLFormElement) || confirmed.has(form)) return;
        const button = e.submitter;
        const source = button?.matches('[data-confirm],[data-confirm-danger],[formaction]') ? button : form;
        const formHasDanger = source === button && !button?.hasAttribute('formaction') && form.hasAttribute('data-confirm-danger');
        if (!source.hasAttribute('data-confirm') && !source.hasAttribute('data-confirm-danger') && !formHasDanger) return;
        e.preventDefault();
        e.stopPropagation();
        if (form.getAttribute('aria-busy') === 'true') return;
        open(source, () => {
            if (!form.isConnected || form.getAttribute('aria-busy') === 'true') return;
            if (button && (!(button instanceof HTMLButtonElement || button instanceof HTMLInputElement)
                || button.form !== form || button.matches(':disabled') || !['submit','image'].includes(button.type))) return;
            confirmed.add(form);
            try { HTMLFormElement.prototype.requestSubmit.call(form, button || undefined); }
            finally { confirmed.delete(form); }
        }, formHasDanger);
    }, true);

    // 独立按钮与链接保留自己的点击语义，不能误提交父表单。
    document.addEventListener('click', function (e) {
        const el = elementOf(e.target)?.closest<HTMLElement>('[data-confirm],[data-confirm-danger]');
        if (e.defaultPrevented || !el || el instanceof HTMLFormElement) return;
        if ((el instanceof HTMLButtonElement || el instanceof HTMLInputElement) && el.form
            && (el.type === 'submit' || el.type === 'image')) return;
        e.preventDefault();
        e.stopPropagation();
        open(el, () => {
            if (!el.isConnected || el.matches(':disabled')) return;
            const saved = el.getAttribute('data-confirm');
            const hadDanger = el.hasAttribute('data-confirm-danger');
            const savedDanger = el.getAttribute('data-confirm-danger');
            el.removeAttribute('data-confirm');
            el.removeAttribute('data-confirm-danger');
            try { el.click(); }
            finally {
                if (saved !== null) el.setAttribute('data-confirm', saved);
                if (hadDanger) el.setAttribute('data-confirm-danger', savedDanger || '');
            }
        });
    }, true);

    // 代码触发的确认（给工作台这类在 JS 里 confirm() 的场景用）：
    //   WBUI.confirm('确认发布？', function () { … }, { title, ok, cancel, danger, onCancel })
    // 走同一个 <dialog>，视觉与键盘行为与声明式用法完全一致。
    WBUI.confirm = function (message, onOk, opts) {
        var o = opts || {};
        openDialog({
            title: o.title || (uiWords?.uiAskConfirm || '请确认'),
            message: message,
            ok: o.ok || (uiWords?.uiConfirm || '确定'),
            cancel: o.cancel || (uiWords?.uiActCancel || '取消'),
            danger: !!o.danger,
            alertOnly: false,
            onOk: onOk,
            onCancel: o.onCancel
        });
    };

    // WBUI.alert(message, opts) —— 只有一个按钮的提示框，替代原生 alert。
    // 原生 alert 会冻结整页、样式不可控、在 iframe/自动化下直接吞掉；后台脚本里
    // （「已复制 URL」「已保存」「请输入分类名称」…）都用它。
    //   opts: { title, ok, danger, onOk }
    WBUI.alert = function (message, opts) {
        var o = opts || {};
        openDialog({
            title: o.title || (uiWords?.uiNotice || '提示'),
            message: message,
            ok: o.ok || (uiWords?.uiGotIt || '知道了'),
            cancel: (uiWords?.uiActCancel || '取消'),
            danger: !!o.danger,
            alertOnly: true,
            onOk: o.onOk || null
        });
    };

    WBUI.register(function () { /* 声明式控件：无需按元素增强，事件委托已覆盖 */ });
})(window as WBUIGlobalHost);
