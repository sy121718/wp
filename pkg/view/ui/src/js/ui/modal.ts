/* ui/modal.js — 原始控件：模态弹窗（<dialog> 承载）。
 *
 * 为什么它属于基座：媒体库的分类弹窗与上传弹窗各自维护「弹窗 div + 遮罩 div + hidden 开关」，
 * 于是三件事一起缺：没有焦点陷阱、没有 Esc 关闭、关闭后焦点回不到触发按钮；遮罩与弹窗是两个
 * 独立元素，必须成对显隐，漏一处就是「遮罩还在、框没了」。这些不是业务逻辑，
 * 是「一个弹窗该有的样子」—— 与确认框同一类，所以跟 confirm.js 并列在基座里。
 *
 * 用法（业务逻辑留在页面脚本，挂 wbui:modal-open / wbui:modal-close 事件）：
 *   <button type="button" data-modal-open="ml-cat-modal">新建分类</button>
 *   <dialog class="wb-modal" id="ml-cat-modal" data-modal>
 *     <div class="wb-modal-inner">
 *       <header class="wb-modal-head"><strong>标题</strong>
 *         <button type="button" class="wb-modal-x" data-modal-close>×</button></header>
 *       <div class="wb-modal-body">…</div>
 *       <footer class="wb-modal-foot">…</footer>
 *     </div>
 *   </dialog>
 *
 * 可选属性：
 *   data-modal-static        点遮罩不关闭（危险操作 / 必填表单）
 *   data-modal-nokeyboard    Esc 不关闭
 *   data-modal-autofocus     打开后聚焦的选择器（缺省按可聚焦顺序取第一个）
 *   data-modal-auto-open     扫描到就地打开（服务端渲染的「结果弹窗」用：整页渲染完
 *                            直接弹出来，不需要页面再写一句 JS 去开它）。打开后属性被摘掉，
 *                            后续 重扫不会把用户刚关掉的窗重新弹开。
 *
 * 代码调用：
 *   WBUI.modal.open('ml-cat-modal')     WBUI.modal.close('ml-cat-modal')
 *
 * 事件（自 dialog 冒泡，可挂在 document 上）：
 *   wbui:modal-open / wbui:modal-close   detail { dialog, id }
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = (global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime);
    global.WBUI = WBUI;
    WBUI.controls = WBUI.controls || [];

    // 弹窗元素：自带 showModal / close 与打开前记住的触发者。
    interface ModalDialog extends HTMLDialogElement {
        /** 关闭后要把焦点还回去的元素。 */
        __wbuiOpener?: HTMLElement | null;
        /** 无 id 弹窗的唯一叠层标识，防止多个匿名弹窗互相覆盖。 */
        __wbuiLayerId?: string;
    }

    var nextModalLayer = 0;

    function layerIdOf(dlg: ModalDialog): string {
        if (!dlg.__wbuiLayerId) {
            dlg.__wbuiLayerId = 'wb-modal:' + (dlg.id || ('anon-' + (++nextModalLayer)));
        }
        return dlg.__wbuiLayerId;
    }

    // elementOf 事件目标收窄：只有 Element 才有 closest。
    function elementOf(target: EventTarget | null): Element | null {
        return target instanceof Element ? target : null;
    }

    // 记录每个弹窗打开时置为 inert 的背景兄弟节点，关闭时逐一恢复。
    var inertSiblings = new WeakMap<ModalDialog, HTMLElement[]>();

    function setBackgroundInert(dlg: ModalDialog, on: boolean): void {
        if (on) {
            var inerted: HTMLElement[] = [];
            var parent = dlg.parentElement;
            if (parent) {
                Array.prototype.forEach.call(parent.children, function (el: Element) {
                    var node = el as HTMLElement;
                    if (node === dlg || node.inert || node.matches('script, style, link, template')) return;
                    // 只收主内容与侧栏/顶栏等可见应用区域；无障碍 live 区保持可读。
                    if (!node.matches('#adminMainContent, .admin-main, .admin-topbar, #adminRail, .rail, .subnav, .admin-layout, .stack, .page-head, .card')) return;
                    node.inert = true;
                    inerted.push(node);
                });
            }
            inertSiblings.set(dlg, inerted);
            return;
        }
        var list = inertSiblings.get(dlg) || [];
        list.forEach(function (node) { node.inert = false; });
        inertSiblings.delete(dlg);
    }

    // get 按 id 或按元素取弹窗。
    function get(ref: string | Element | null): ModalDialog | null {
        if (!ref) { return null; }
        if (typeof ref === 'string') { return document.getElementById(ref) as ModalDialog | null; }
        return ref instanceof HTMLDialogElement ? (ref as ModalDialog) : null;
    }

    function emit(dlg: ModalDialog, kind: string) {
        dlg.dispatchEvent(new CustomEvent('wbui:modal-' + kind, {
            bubbles: true,
            detail: { dialog: dlg, id: dlg.id || '' }
        }));
    }

    // focusFirst 打开后落焦。
    // .wbs-trigger 排在原生 select 之前：原生 select 被基座换成自绘触发器后只剩 1×1 的
    // 隐藏元素，聚焦到它上面对用户等于没有焦点（与 ui/index.js 里那条「先扫描再聚焦」同源）。
    function focusFirst(dlg: ModalDialog) {
        var sel = dlg.getAttribute('data-modal-autofocus');
        var el: HTMLElement | null = sel ? dlg.querySelector<HTMLElement>(sel) : null;
        if (!el) { el = dlg.querySelector<HTMLElement>('.wbs-trigger'); }
        if (!el) {
            el = dlg.querySelector<HTMLElement>('input:not([type=hidden]):not([disabled]), textarea, [href], [tabindex]:not([tabindex="-1"])');
        }
        if (!el) { el = dlg.querySelector<HTMLElement>('button, select'); }
        if (el && el.focus) { el.focus(); } else if (dlg.focus) { dlg.focus(); }
    }

    // enhance 一次性初始化：markOnce 防 重扫时叠出第二套监听。
    function enhance(dlg: ModalDialog) {
        if (!WBUI.markOnce(dlg, 'Modal')) { return; }
        // 静态定位容器由作者指定开关 ID；接入与 data-modal-open 相同的打开路径。
        var triggerID = dlg.getAttribute('data-modal-trigger-id');
        var trigger = triggerID ? document.getElementById(triggerID) : null;
        // Builder 锚点按钮输出 href="#开关ID"，并不自带 id。只认当前页面未占用的抽屉锚点。
        if (triggerID && !trigger && dlg.hasAttribute('data-drawer-side')) {
            const page = dlg.closest('.sky-page');
            const link = page && Array.from(page.querySelectorAll<HTMLAnchorElement>('a[href]:not([id]):not([data-modal-open])'))
                .find(a => a.getAttribute('href') === '#' + triggerID);
            if (link) {
                link.id = triggerID;
                trigger = link;
            }
        }
        if (trigger) {
            trigger.setAttribute('data-modal-open', dlg.id);
            trigger.setAttribute('aria-controls', dlg.id);
            trigger.setAttribute('aria-haspopup', 'dialog');
        }
        // 点遮罩关闭：内容包在 .wb-modal-inner 里，所以 target 恰好是 dialog 自身即为遮罩区
        //（弹窗本体不设 padding，见 ui.css）。
        dlg.addEventListener('click', function (e) {
            if (e.target === dlg && !dlg.hasAttribute('data-modal-static')) { close(dlg); }
        });
        // Esc 关闭：**自己处理，不依赖浏览器原生行为**。
        // <dialog> 的原生 Esc 是浏览器的 default action —— 合成键盘事件（CDP/自动化）
        // 不产生 default action，实测原生 <dialog> 在自动化环境里按 Esc 也不关。
        // 依赖它的结果是「真实用户能关、自动化测不到、真出问题时也没有兜底」。
        // 这里显式接管，并按「最上层优先」stopPropagation，避免同时开着的抽屉被一起关掉。
        dlg.addEventListener('keydown', function (e) {
            if (e.key !== 'Escape' || dlg.hasAttribute('data-modal-nokeyboard')) { return; }
            e.preventDefault();
            e.stopPropagation();
            close(dlg);
        });
        // 原生 cancel 只剩一个作用：静态/禁键盘弹窗拦截；其余情况统一走优雅退场。
        dlg.addEventListener('cancel', function (e) {
            e.preventDefault();
            if (!dlg.hasAttribute('data-modal-nokeyboard')) { close(dlg); }
        });
        dlg.addEventListener('close', function () {
            setBackgroundInert(dlg, false);
            if (WBUI.motion) { WBUI.motion.cancel(dlg); }
            if (WBUI.layer) { WBUI.layer.pop(layerIdOf(dlg)); }
            dlg.classList.remove('is-open');
            dlg.setAttribute('data-state', 'closed');
            var opener = dlg.__wbuiOpener;
            dlg.__wbuiOpener = null;
            // 焦点还给触发者：否则关闭后焦点掉回 body，键盘用户要从头 Tab 一遍。
            if (opener && opener.isConnected && opener.focus) { opener.focus(); }
            emit(dlg, 'close');
        });
    }

    function open(ref: string | Element | null, opener?: Element | null): ModalDialog | null {
        var dlg = get(ref);
        if (!dlg) { return null; }
        enhance(dlg);
        if (WBUI.motion) { WBUI.motion.cancel(dlg); }
        if (dlg.hasAttribute('open')) { return dlg; }
        var active = document.activeElement;
        dlg.__wbuiOpener = opener instanceof HTMLElement ? opener
            : (active instanceof HTMLElement && active !== document.body ? active : null);
        // 先扫描再聚焦：扫描会把弹窗里的原生 select 换成自绘触发器。
        if (WBUI.scan) { WBUI.scan(dlg); }
        if (typeof dlg.showModal === 'function') { dlg.showModal(); } else { dlg.setAttribute('open', ''); }
        dlg.classList.add('is-open');
        dlg.setAttribute('data-state', 'open');
        setBackgroundInert(dlg, true);
        if (WBUI.layer) {
            WBUI.layer.push(layerIdOf(dlg), {
                element: dlg,
                trigger: dlg.__wbuiOpener,
                closeOnOutside: false,
                closeOnEscape: !dlg.hasAttribute('data-modal-nokeyboard'),
                restoreFocus: false,
                onDismiss: function () { close(dlg); }
            });
        }
        focusFirst(dlg);
        emit(dlg, 'open');
        return dlg;
    }

    function close(ref: string | Element | null) {
        var dlg = get(ref);
        if (!dlg || !dlg.hasAttribute('open')) { return; }
        if (WBUI.layer) { WBUI.layer.pop(layerIdOf(dlg)); }
        var doClose = function () {
            if (!dlg || !dlg.hasAttribute('open')) { return; }
            if (typeof dlg.close === 'function') {
                dlg.close();
                return;
            }
            dlg.removeAttribute('open');
            dlg.classList.remove('is-open');
            dlg.setAttribute('data-state', 'closed');
            emit(dlg, 'close');
        };
        if (WBUI.motion) {
            WBUI.motion.close(dlg, doClose, { topLayer: true });
            return;
        }
        doClose();
    }

    // 声明式触发走 document 委托：触发按钮可能是 动态换入的，逐个绑定必漏。
    document.addEventListener('click', function (e) {
        var target = elementOf(e.target);
        if (!target) { return; }
        var openerEl = target.closest('[data-modal-open]');
        if (openerEl) {
            e.preventDefault();
            open(openerEl.getAttribute('data-modal-open'), openerEl);
            return;
        }
        var closer = target.closest('[data-modal-close]');
        if (closer) {
            e.preventDefault();
            close(closer.closest('dialog') || closer.getAttribute('data-modal-close'));
        }
    });

    // autoOpen 打开声明了 data-modal-auto-open 的弹窗（用一次即摘属性）。
    // 摘属性是必须的：WBUI.scan 在每次 局部交换 后都会重跑这个注册回调，
    // 留着属性等于「用户关一次、下一次局部刷新又给他弹回来」。
    function autoOpen(dlg: ModalDialog) {
        if (!dlg.hasAttribute('data-modal-auto-open')) { return; }
        dlg.removeAttribute('data-modal-auto-open');
        open(dlg);
    }

    WBUI.register(function (scope) {
        WBUI.each(WBUI.$$<HTMLDialogElement>('[data-modal]', scope || document), function (el) {
            var dlg = el as ModalDialog;
            enhance(dlg);
            autoOpen(dlg);
        });
    });

    WBUI.modal = { open: open, close: close };
})(window as WBUIGlobalHost);
