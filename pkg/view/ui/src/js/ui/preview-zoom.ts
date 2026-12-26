/* ui/preview-zoom.js — 详情页预览的就地放大（点击右栏缩略 → 覆盖层里看大的）。

 * 为什么用原生 <dialog> + showModal()：模态语义（焦点陷阱、背景 inert、Esc）由浏览器
 * 提供，不再自绘「遮罩 div + role=dialog + 手工 Esc」。后台兼容基线（Chrome/Edge 110、
 * Safari 16.4、Firefox 110）都支持 showModal()；不支持时退回带 open 属性的 <dialog>
 *（布局仍是同一套 fixed 覆盖层，只是没有 backdrop 与自动焦点陷阱），核心的「新标签
 * 打开（1:1）」与右栏预览不依赖本控件。
 *
 * 为什么不用抽屉：抽屉基座（ui/drawer.js）的片段校验**禁止 iframe**，而预览必须是 iframe
 *（详情页是完整文档，自带样式与脚本；通过仅 allow-scripts 的 iframe 隔离执行）。
 * 放宽那条白名单是为一个预览松安全边界，代价不对等。
 *
 * 为什么不用新标签页（唯一替代方案）：换标签会离开正在编辑的表单，而预览的用法是
 *「扫一眼 → 继续改」。覆盖层大（92vw×88vh）、内层仍按 1440 宽渲染（scale≈0.9，接近 1:1），
 * Esc 或点背景即回到编辑。真要 1:1，覆盖层里仍留了「新标签打开」的出口。
 *
 * 商品预览复制已经校验成功的 srcdoc，不再次请求可能返回 JSON 错误的端点；
 * 其它使用 src 的预览仍保持原行为。
 */
(function (global: WBUIGlobalHost) {
    'use strict';
    const uiWords = globalThis.document?.getElementById?.('words-ui')?.dataset;

    var WBUI = (global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime);

    var VIEWPORT = 1440;
    var dialog: HTMLDialogElement | null = null;
    var observer: ResizeObserver | null = null;
    var returnFocus: HTMLElement | null = null;
    var prevOverflow = '';

    // finish 收尾：同步执行，不等待任何过渡或 close 事件。
    // 焦点在 close() 里就归还 —— 减少动效偏好下更不该依赖动画结束。
    function finish() {
        if (!dialog) {
            return;
        }
        var current = dialog;
        dialog = null;
        if (observer) {
            observer.disconnect();
            observer = null;
        }
        if (current.parentNode) {
            current.parentNode.removeChild(current);
        }
        var rootEl = document.documentElement;
        if (rootEl && rootEl.dataset) {
            var nextLock = Math.max(0, (parseInt(rootEl.dataset.skyScrollLock || '0', 10) || 0) - 1);
            if (nextLock === 0) {
                document.body.style.overflow = rootEl.dataset.skyPrevOverflow != null ? rootEl.dataset.skyPrevOverflow : prevOverflow;
                delete rootEl.dataset.skyScrollLock;
                delete rootEl.dataset.skyPrevOverflow;
            } else {
                rootEl.dataset.skyScrollLock = String(nextLock);
            }
        } else {
            document.body.style.overflow = prevOverflow;
        }
        prevOverflow = '';
        if (returnFocus && returnFocus.isConnected && returnFocus.focus) {
            returnFocus.focus();
        }
        returnFocus = null;
    }

    function close() {
        if (!dialog) {
            return;
        }
        // 原生 close() 之后 close 事件是异步派发的；这里同步收尾，
        // 再由 close 监听兜住浏览器自己的关闭入口（如平台 Esc）。
        if (typeof dialog.close === 'function' && dialog.open) {
            dialog.close();
        }
        finish();
    }

    function fitScale(box: Element) {
        var viewport = parseFloat(box.getAttribute('data-preview-viewport') as string) || VIEWPORT;
        var avail = box.clientWidth;
        if (!avail || viewport <= 0) {
            return 1;
        }
        return Math.min(1, avail / viewport);
    }

    function open(src: string | null, title: string | null, srcdoc: string | null, failed: string | null, opener: Element | null) {
        close();

        var dlg = document.createElement('dialog');
        dlg.className = 'preview-zoom';
        dlg.setAttribute('aria-label', title || (uiWords?.uiActPrev || '预览'));

        var box = document.createElement('div');
        box.className = 'preview-zoom-box';
        box.setAttribute('data-preview-viewport', String(VIEWPORT));

        var bar = document.createElement('div');
        bar.className = 'preview-zoom-bar';
        var label = document.createElement('span');
        label.textContent = title || '';
        var full = document.createElement('a');
        full.className = 'btn btn-ghost';
        // 属性赋值接受 null（等价于清空 href）；断言只为通过类型检查。
        full.href = (srcdoc ? '#' : src) as string;
        if (srcdoc) full.addEventListener('click', function (event) {
            event.preventDefault();
            // srcdoc 在这一分支内一定非空。
            var shown = WBUI.productPreview && WBUI.productPreview.showDocument(WBUI.productPreview.openWindow(), srcdoc as string, title as string);
            if (!shown && WBUI.toast) WBUI.toast(failed as string, {type: 'error'});
        });
        full.target = '_blank';
        full.rel = 'noopener';
        full.textContent = (uiWords?.pPrevOpenFull || '新标签打开（1:1）');
        var shut = document.createElement('button');
        shut.type = 'button';
        shut.className = 'btn btn-ghost';
        shut.textContent = (uiWords?.uiCloseEsc || '关闭（Esc）');
        shut.addEventListener('click', close);
        bar.appendChild(label);
        bar.appendChild(full);
        bar.appendChild(shut);

        var frame = document.createElement('iframe');
        frame.className = 'preview-zoom-frame';
        frame.setAttribute('sandbox', srcdoc ? 'allow-scripts' : 'allow-same-origin');
        if (srcdoc) frame.srcdoc = srcdoc; else frame.src = src as string;

        box.appendChild(bar);
        box.appendChild(frame);
        dlg.appendChild(box);

        // 焦点归还目标：发起放大的那个容器（模板带 role=button + tabindex=0）。
        // 必须先取，append 之后 activeElement 会随 showModal 改变。
        // 原逻辑按「opener.focus 为真」判断；类型上 Element 没有该成员，只在读取处断言，判定条件不变。
        returnFocus = opener && (opener as HTMLElement).focus ? (opener as HTMLElement)
            : (document.activeElement && document.activeElement !== document.body ? document.activeElement as HTMLElement : null);

        dlg.addEventListener('close', function () {
            // close 事件可能晚于新一轮打开到达：只收尾自己这一份。
            if (dialog === dlg) {
                finish();
            }
        });
        // Esc 自己处理，不依赖浏览器的 default action：合成键盘事件（CDP/自动化）不产生
        // default action —— 与 modal.js / confirm.js 同一条教训。cancel 只负责拦下浏览器
        // 可能同时触发的默认关闭，避免重复收尾。
        dlg.addEventListener('cancel', function (event) {
            event.preventDefault();
            close();
        });
        dlg.addEventListener('keydown', function (event) {
            if (event.key === 'Escape') {
                event.preventDefault();
                event.stopPropagation();
                close();
            }
        });
        // 点背景关闭（点内容不关）：dialog 自身即是 backdrop 命中的目标。
        dlg.addEventListener('click', function (event) {
            if (event.target === dlg) {
                close();
            }
        });

        document.body.appendChild(dlg);
        dialog = dlg;

        // 模态期间按全局引用计数锁住页面滚动，避免多层弹层错序关闭后锁死。
        prevOverflow = document.body.style.overflow;
        var lockRoot = document.documentElement;
        if (lockRoot && lockRoot.dataset) {
            var curLock = parseInt(lockRoot.dataset.skyScrollLock || '0', 10) || 0;
            if (curLock === 0) {
                lockRoot.dataset.skyPrevOverflow = prevOverflow;
            }
            lockRoot.dataset.skyScrollLock = String(curLock + 1);
        }
        document.body.style.overflow = 'hidden';

        if (typeof dlg.showModal === 'function') {
            dlg.showModal();
        } else {
            // 没有 showModal 的基线：仍以 open 属性显示同一套覆盖层（无 backdrop）。
            dlg.setAttribute('open', '');
        }

        // 内层按 1440 宽渲染，外层等比缩放 —— 与右栏缩略同一套做法，
        // 只是容器更大，于是 scale 更接近 1。
        var apply = function () {
            if (!dialog) {
                return;
            }
            box.style.setProperty('--preview-scale', String(fitScale(box)));
        };
        apply();
        if (typeof ResizeObserver === 'function') {
            observer = new ResizeObserver(apply);
            observer.observe(box);
        }

        shut.focus();
    }

    WBUI.register(function (scope) {
        WBUI.$$('[data-preview-zoom]', scope).forEach(function (root) {
            var frame = root.querySelector('iframe');
            if (!frame) {
                return;
            }
            // 闭包内复用一个已确认非空的引用。
            var frameEl = frame;
            // 幂等标记落在**内容节点**（iframe）而不是容器上：局部更新复用容器、只换里面的内容时，
            // 容器级标记会让新的 iframe 失去点击能力（见 internal/templates/CLAUDE.md 的同类教训）。
            if (!WBUI.markOnce(frameEl, 'PreviewZoom')) {
                return;
            }
            var trigger = function () {
                if (frameEl.hidden || (!frameEl.getAttribute('src') && !frameEl.getAttribute('srcdoc'))) return;
                var host = root.closest('[data-product-preview]');
                open(frameEl.getAttribute('src'), root.getAttribute('data-preview-zoom') || '', frameEl.getAttribute('srcdoc'), host && host.getAttribute('data-preview-failed') || '', root);
            };
            root.addEventListener('click', trigger);
            // 容器声明了 role="button" + tabindex="0"：那就必须能用键盘触发。
            // 只加 tabindex 不加处理，屏幕阅读器会念「按钮」而按下去没反应 —— 比不可聚焦更糟。
            root.addEventListener('keydown', function (e) {
                if (e.key === 'Enter' || e.key === ' ' || e.key === 'Spacebar') {
                    e.preventDefault();
                    trigger();
                }
            });
            root.classList.add('is-zoomable');
        });
    });
})(window as WBUIGlobalHost);
