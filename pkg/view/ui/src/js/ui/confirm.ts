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
 * 放行机制（与 ui/json_write.js 的约定）：确认之后**临时摘掉 data-confirm 再重派发**，
 * 不给元素留任何「已确认」标记 —— 标记会残留成 DOM 状态，表现为第二次点同一个删除表单
 * 不再确认（详见 submitConfirmed 的注释）。所以其它控件只需判「属性还在不在」。
 *
 * 为什么用 <dialog>：showModal() 自带原生模态语义（焦点陷阱、inert 背景、Esc 关闭），
 * 这些自己拿 div 拼要写一堆还容易出错（读屏读不到上下文、Tab 能跑出弹窗）。
 * 内联 onclick/onsubmit 在这里被彻底去掉：模板里只留一个属性。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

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
    }

    var dlg: HTMLDialogElement | null = null;
    var msgEl: HTMLElement | null = null;
    var titleEl: HTMLElement | null = null;
    var okBtn: HTMLButtonElement | null = null;
    var cancelBtn: HTMLButtonElement | null = null;
    var pending: (() => void) | null = null;   // 等待确认的动作

    // elementOf 事件目标收窄：只有 Element 才有 closest / getAttribute。
    function elementOf(target: EventTarget | null): Element | null {
        return target instanceof Element ? target : null;
    }

    // formOf 读取元素的关联表单：只有表单控件类型带 form 属性。
    function formOf(el: Element): HTMLFormElement | null {
        if (el instanceof HTMLButtonElement || el instanceof HTMLInputElement ||
            el instanceof HTMLSelectElement || el instanceof HTMLTextAreaElement ||
            el instanceof HTMLFieldSetElement || el instanceof HTMLObjectElement ||
            el instanceof HTMLOutputElement) {
            return el.form;
        }
        return null;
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

        cancelBtn?.addEventListener('click', function () { close(false); });
        // 确定按钮**不依赖** <dialog> 的 close 事件结算回调：部分环境关闭后不派发
        // close（实测 Edge 154 连空白页的 dialog.close() 都不派发），只靠 close 会让
        // 发布确认这类流程静默丢动作。点击即结算，close 事件退为兜底（pending 先清空，不会双发）。
        okBtn?.addEventListener('click', function () { resolvePending(); });
        // Esc 自己处理，不依赖 <dialog> 的原生 Esc：原生 Esc 属于浏览器的 default action，
        // 合成键盘事件（自动化 / 部分嵌入环境）不产生它 —— 实测原生 <dialog> 在 CDP 下按
        // Esc 不关。依赖它就等于「能手动用、测不到、真出问题时没有兜底」。
        dialog.addEventListener('keydown', function (e) {
            if (e.key !== 'Escape') { return; }
            e.preventDefault();
            e.stopPropagation();
            close(false);
        });
        dialog.addEventListener('cancel', function (e) {
            e.preventDefault();
            close(false);
        });
        dialog.addEventListener('close', function () {
            if (WBUI.motion) { WBUI.motion.cancel(dialog); }
            // Esc 关闭时 returnValue 为空串，等同于取消。
            if (dialog.returnValue === 'ok') { resolvePending(); return; }
            pending = null;
        });
    }

    // resolvePending 结算一次待确认动作；按钮点击与 close 事件共用，pending 先清空保证只执行一次。
    function resolvePending() {
        var act = pending;
        pending = null;
        if (act) { act(); }
    }

    // openDialog 统一入口：声明式（data-confirm）与代码调用（WBUI.confirm / WBUI.alert）
    // 两条路都走这里，视觉与键盘行为不会分叉。
    function openDialog(o: ConfirmRequest) {
        build();
        if (!dlg || !titleEl || !msgEl || !okBtn || !cancelBtn) { return; }
        if (WBUI.motion) { WBUI.motion.cancel(dlg); }
        pending = o.onOk || null;
        // is-alert：只留「确定」，取消按钮靠 CSS 隐去（不依赖 [hidden]，ui.css 不引别的样式表）。
        dlg.classList.toggle('is-alert', !!o.alertOnly);
        titleEl.textContent = o.title || '请确认';
        msgEl.textContent = o.message || '确定执行该操作？';
        okBtn.textContent = o.ok || '确定';
        cancelBtn.textContent = o.cancel || '取消';
        okBtn.classList.toggle('btn-danger', !!o.danger);
        dlg.returnValue = '';
        dlg.showModal();
        okBtn.focus();
    }

    function open(el: Element, run: () => void) {
        openDialog({
            title: el.getAttribute('data-confirm-title') || '请确认',
            message: el.getAttribute('data-confirm') || '确定执行该操作？',
            ok: el.getAttribute('data-confirm-ok') || '确定',
            cancel: el.getAttribute('data-confirm-cancel') || '取消',
            danger: el.hasAttribute('data-confirm-danger'),
            alertOnly: false,
            onOk: run
        });
    }

    function close(confirmed: boolean) {
        if (!dlg) { return; }
        var target = dlg;
        target.returnValue = confirmed ? 'ok' : 'cancel';
        var doClose = function () { target.close(); };
        if (WBUI.motion) {
            WBUI.motion.close(target, doClose, { topLayer: true });
            return;
        }
        doClose();
    }

    // 提交表单前的确认。
    document.addEventListener('submit', function (e) {
        var form = e.target;
        if (!(form instanceof HTMLFormElement) || !form.hasAttribute('data-confirm')) { return; }
        e.preventDefault();
        // 收窄后的值要提到局部常量：回调稍后执行，不能再依赖事件对象上的窄化。
        var target = form;
        open(target, function () { submitConfirmed(target); });
    }, true);

    // submitConfirmed 在确认之后放行「这一次」提交。
    //
    // 为什么不是「打个标记再 requestSubmit」（旧写法用 form.dataset.wbConfirmBypass）：
    // 标记是**可观察且会残留**的 DOM 状态，而残留的含义就是「以后每次提交都跳过确认」——
    // 用户第二次点同一个删除表单时会直接执行，确认框再也不弹；而清标记的时机谁也说不准
    // （提交成功会整页刷新、失败会留在原地，两种情况都得各自记得清）。
    // 这里改为在**重派发的那一刻把 data-confirm 临时摘掉**：requestSubmit 同步派发，事件
    // 跑完才返回，所以「摘除—恢复」包在 try/finally 里就是严格的一次性令牌 —— 期间
    // 其它控件（如 ui/json_write.js 的提交监听）看到的是一张「本来就没有 data-confirm」
    // 的表单，事件结束后属性原样回来，下一次提交照样要确认。
    function submitConfirmed(form: HTMLFormElement) {
        var saved = form.getAttribute('data-confirm');
        form.removeAttribute('data-confirm');
        try {
            if (form.requestSubmit) { form.requestSubmit(); return; }
            form.submit();   // 老浏览器兜底：原生提交不派发 submit 事件（那种环境下本文件的监听本来也跑不到）
        } finally {
            if (saved !== null) { form.setAttribute('data-confirm', saved); }
        }
    }

    // 点击带 data-confirm 的按钮/链接：优先走它自己声明的动作。
    //   - button[form] + type=submit：确认后提交该表单；
    //   - 其他 <a>/<button>：确认后走原生导航/默认行为。
    document.addEventListener('click', function (e) {
        var found = elementOf(e.target)?.closest('[data-confirm]');
        if (!found || found.tagName === 'FORM') { return; }
        e.preventDefault();
        e.stopPropagation();
        var el = found;
        open(el, function () { activateConfirmed(el); });
    }, true);

    function hasOwnHxAction(el: Element): boolean {
        return el.hasAttribute('hx-post') ||
            el.hasAttribute('hx-put') ||
            el.hasAttribute('hx-patch') ||
            el.hasAttribute('hx-delete') ||
            el.hasAttribute('hx-get');
    }

    // activateConfirmed 放行「这一次」点击：与 submitConfirmed 同一手法（临时摘属性，
    // 而不是留标记），理由见上 —— 留在元素上的标记会让第二次点击不再确认。
    function activateConfirmed(el: Element) {
        var saved = el.getAttribute('data-confirm');
        el.removeAttribute('data-confirm');
        try {
            if (el instanceof HTMLAnchorElement && el.href && !hasOwnHxAction(el)) {
                global.location.href = el.href;
                return;
            }
            // 带独立 hx-* 动作的按钮或非 submit 按钮（type="button"）绝不走 form.requestSubmit：
            // 1) 对 type="button" 调用 requestSubmit 会直接抛出 TypeError；
            // 2) 对嵌套在父 <form hx-post> 内的独立 hx-post 按钮调用 requestSubmit 会错投父表单端点！
            if (hasOwnHxAction(el) || (el instanceof HTMLButtonElement && el.type !== 'submit')) {
                if (el instanceof HTMLElement) { el.click(); }
                return;
            }
            var form = formOf(el);
            if (form && form.requestSubmit) {
                // requestSubmit 的 submitter 只接受 submit 控件；非控件元素的 form 恒为 null。
                if (el instanceof HTMLButtonElement || (el instanceof HTMLInputElement && (el.type === 'submit' || el.type === 'image'))) {
                    form.requestSubmit(el);
                } else {
                    form.requestSubmit();
                }
                return;
            }
            if (form) { form.submit(); return; }
            if (el instanceof HTMLElement) { el.click(); }
        } finally {
            if (saved !== null) { el.setAttribute('data-confirm', saved); }
        }
    }

    // 代码触发的确认（给工作台这类在 JS 里 confirm() 的场景用）：
    //   WBUI.confirm('确认发布？', function () { … }, { title, ok, cancel, danger })
    // 走同一个 <dialog>，视觉与键盘行为与声明式用法完全一致。
    WBUI.confirm = function (message, onOk, opts) {
        var o = opts || {};
        openDialog({
            title: o.title || '请确认',
            message: message,
            ok: o.ok || '确定',
            cancel: o.cancel || '取消',
            danger: !!o.danger,
            alertOnly: false,
            onOk: onOk
        });
    };

    // WBUI.alert(message, opts) —— 只有一个按钮的提示框，替代原生 alert。
    // 原生 alert 会冻结整页、样式不可控、在 iframe/自动化下直接吞掉；后台脚本里
    // （「已复制 URL」「已保存」「请输入分类名称」…）都用它。
    //   opts: { title, ok, danger, onOk }
    WBUI.alert = function (message, opts) {
        var o = opts || {};
        openDialog({
            title: o.title || '提示',
            message: message,
            ok: o.ok || '知道了',
            cancel: '取消',
            danger: !!o.danger,
            alertOnly: true,
            onOk: o.onOk || null
        });
    };

    WBUI.register(function () { /* 声明式控件：无需按元素增强，事件委托已覆盖 */ });
})(window as WBUIGlobalHost);
