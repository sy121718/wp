// 默认预览使用只读 URL。内联文档保持独立沙箱，不能转成同源新窗口。
(function (global: WBUIGlobalHost) {
    'use strict';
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

    function open(opener: HTMLElement) {
        const source = opener.querySelector('iframe');
        const srcdoc = source?.getAttribute('srcdoc');
        const src = source?.getAttribute('src');
        if (!source || source.hidden || (!srcdoc && !src)) return;
        const template = document.querySelector<HTMLTemplateElement>('template[data-preview-dialog]');
        const dlg = template?.content.querySelector('dialog')?.cloneNode(true) as HTMLDialogElement | undefined;
        if (!dlg) return;
        close();
        const title = opener.dataset.previewZoom || dlg.getAttribute('aria-label') || '';
        const box = dlg.querySelector<HTMLElement>('.preview-zoom-box')!;
        const shut = dlg.querySelector('button')!;
        const full = dlg.querySelector('a')!;
        const frame = dlg.querySelector('iframe')!;
        dlg.setAttribute('aria-label', title);
        dlg.querySelector('span')!.textContent = title;
        frame.title = title;
        if (srcdoc) {
            full.hidden = true;
            frame.setAttribute('sandbox', source.sandbox.contains('allow-scripts') ? 'allow-scripts' : '');
            frame.srcdoc = srcdoc;
        } else {
            full.href = frame.src = source.src;
        }
        shut.addEventListener('click', close);
        returnFocus = opener;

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

    WBUI.registerControl('[data-preview-zoom]', 'PreviewZoom', (root, signal) => {
        root.addEventListener('click', () => open(root), {signal});
        root.addEventListener('keydown', e => {
            if (e.key === 'Enter' || e.key === ' ') {
                e.preventDefault();
                open(root);
            }
        }, {signal});
        root.classList.add('is-zoomable');
        signal.addEventListener('abort', () => {
            if (root === returnFocus) close();
            root.classList.remove('is-zoomable');
        }, {once:true});
    });
})(window as WBUIGlobalHost);
