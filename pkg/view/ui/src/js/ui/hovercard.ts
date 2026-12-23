/* ui/hovercard.js — 行内悬浮明细卡（列表单元格里的「点开/悬停看明细」）。
 *
 * 为什么不复用 .help-pop：那是 position: absolute（theme.css 的 .help{position:relative}），
 * 而列表都包在 .table-scroll（overflow: auto，theme.css 的表头吸顶那段）里 ——
 * 绝对定位的浮层会被这个容器裁掉，鼠标一移到表格中段就只剩半个卡片。
 * 这里把面板克隆到 <body> 下的 fixed 图层，坐标由触发元素的 getBoundingClientRect 现算，
 * 容器裁剪、横向滚动、窗口缩放都不会让它错位（滚动与缩放直接关掉，重开即重新定位）。
 *
 * 面板放 <template> 里而不是 hidden 的 div：模板内容不参与布局、不进可访问性树、
 * 也不会被读屏念一遍 —— 一个 hidden div 仍会出现在可访问性树里，而这张卡的内容
 * 在没打开时不该被念到。
 *
 * 契约（一个触发器 + 一份面板，缺任一个则整个 host 不生效）：
 *   <span data-wb-hover>
 *     <button type="button" class="wb-hover-trigger">…</button>
 *     <template class="wb-hover-panel">…任意 HTML（不能带 <script>）…</template>
 *   </span>
 *
 * 触发与关闭：鼠标进入触发器或面板（面板里可能有链接，所以要能移进去）、键盘聚焦、
 * 触屏点按（点一下开、再点一下关）、Escape、页面滚动或窗口缩放。
 * data-wb-hover="hint" 用于操作按钮：点击与拖拽关闭提示，继续执行按钮原有操作。
 * data-wb-hover="pin" 用于表格明细预览：悬停预览、点击固定（data-pinned，鼠标移开不关，
 * 点空白处 / 再点触发器 / 点面板内 [data-wb-hover-close] / 按 Escape / 滚表关闭）。
 *
 * 不做 init 扫描：全部走 document 级委托，htmx 换入的新行天然生效，不必登记 WBUI.scan。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var HOST = '[data-wb-hover]';
    var TRIGGER = '.wb-hover-trigger';
    var PANEL = 'template.wb-hover-panel';
    var CLOSE_BTN = '[data-wb-hover-close]';
    var GAP = 6;   // 触发器与卡片之间的间距
    var EDGE = 8;  // 距视口边缘的安全距离
    var CLOSE_DELAY = 120; // 鼠标从触发器移到面板途中的宽限时间
    var INTENT_DELAY = 90; // 冷态鼠标悬停意图等待，快速掠过不闪烁
    var WARM_WINDOW = 400; // 刚关掉不久的连续查看窗口：免等待直接切换

    // 当前打开的卡片：宿主触发器 + 克隆出的面板。
    interface HoverState {
        host: Element;
        panel: HTMLElement;
        trigger: Element;
        pinned: boolean;
    }

    var layer: HTMLElement | null = null;
    var current: HoverState | null = null;
    var hideTimer = 0;
    var openTimer = 0;
    var lastTouchAt = 0;
    var lastClosedAt = 0;
    var lastMouse: WBPoint2D | null = null;
    var leaveOrigin: WBPoint2D | null = null;

    var WBUI = (global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime);
    var HOVER_LAYER_ID = 'wb-hovercard';

    function ensureLayer(): HTMLElement {
        if (layer && layer.parentNode) { return layer; }
        layer = document.createElement('div');
        layer.className = 'wb-hover-layer';
        layer.setAttribute('hidden', '');
        document.body.appendChild(layer);
        return layer;
    }

    function supportsPopover(el: HTMLElement): boolean {
        return typeof (el as HTMLElement & { showPopover?: () => void }).showPopover === 'function';
    }

    function place(trigger: Element, panel: HTMLElement, placement?: string) {
        var t = trigger.getBoundingClientRect();
        var p = panel.getBoundingClientRect();
        var vw = global.innerWidth;
        var vh = global.innerHeight;
        if (placement === 'auto-x') {
            var rightSpace = vw - EDGE - (t.right + GAP);
            var leftSpace = (t.left - GAP) - EDGE;
            if (rightSpace >= p.width || (leftSpace >= p.width && rightSpace >= leftSpace)) {
                var horizLeft = rightSpace >= p.width ? (t.right + GAP) : (t.left - GAP - p.width);
                var horizSide = rightSpace >= p.width ? 'right' : 'left';
                var horizTop = t.top + t.height / 2 - p.height / 2;
                var maxTop = Math.max(EDGE, vh - EDGE - p.height);
                if (horizTop > maxTop) { horizTop = maxTop; }
                if (horizTop < EDGE) { horizTop = EDGE; }
                panel.style.left = Math.round(horizLeft) + 'px';
                panel.style.top = Math.round(horizTop) + 'px';
                panel.setAttribute('data-side', horizSide);
                return;
            }
            if (leftSpace >= p.width) {
                var altTop = t.top + t.height / 2 - p.height / 2;
                var altMaxTop = Math.max(EDGE, vh - EDGE - p.height);
                if (altTop > altMaxTop) { altTop = altMaxTop; }
                if (altTop < EDGE) { altTop = EDGE; }
                panel.style.left = Math.round(t.left - GAP - p.width) + 'px';
                panel.style.top = Math.round(altTop) + 'px';
                panel.setAttribute('data-side', 'left');
                return;
            }
        }
        var left = placement === 'auto-x' ? (t.left + t.width / 2 - p.width / 2) : t.left;
        if (left + p.width > vw - EDGE) {
            left = vw - EDGE - p.width;
        }
        if (left < EDGE) { left = EDGE; }
        var top = t.bottom + GAP;
        var side = 'bottom';
        // 下方放不下就翻到上方；上方也放不下（触发器贴着视口边缘）时贴住视口下沿 ——
        // 宁可压住触发元素，也不能让卡片跑出视口（跑出去等于点了没反应）。
        if (top + p.height > vh - EDGE) {
            top = t.top - GAP - p.height;
            side = 'top';
            if (top < EDGE) { top = Math.max(EDGE, vh - EDGE - p.height); }
        }
        panel.style.left = Math.round(left) + 'px';
        panel.style.top = Math.round(top) + 'px';
        panel.setAttribute('data-side', side);
    }

    function isPinMode(host: Element): boolean {
        return host.getAttribute('data-wb-hover') === 'pin';
    }

    function applyPinState(state: HoverState, pinned: boolean) {
        state.pinned = pinned;
        if (pinned) {
            state.host.setAttribute('data-pinned', '');
            state.panel.setAttribute('data-pinned', '');
            state.panel.setAttribute('role', 'dialog');
            state.trigger.setAttribute('aria-expanded', 'true');
        } else {
            state.host.removeAttribute('data-pinned');
            state.panel.removeAttribute('data-pinned');
            state.panel.setAttribute('role', 'tooltip');
            state.trigger.setAttribute('aria-expanded', 'false');
        }
    }

    function close() {
        clearTimeout(hideTimer);
        clearTimeout(openTimer);
        openTimer = 0;
        leaveOrigin = null;
        if (!current) { return; }
        lastClosedAt = Date.now();
        if (WBUI.layer) { WBUI.layer.pop(HOVER_LAYER_ID); }
        current.host.removeAttribute('data-open');
        current.host.removeAttribute('data-pinned');
        current.host.setAttribute('data-state', 'closed');
        if (isPinMode(current.host)) {
            current.trigger.setAttribute('aria-expanded', 'false');
        }
        if (supportsPopover(current.panel)) {
            try { (current.panel as HTMLElement & { hidePopover: () => void }).hidePopover(); } catch (_) {}
        }
        if (current.panel.parentNode) { current.panel.parentNode.removeChild(current.panel); }
        current = null;
        if (layer) { layer.setAttribute('hidden', ''); }
    }

    function open(host: Element, pin?: boolean) {
        var trigger = host.querySelector(TRIGGER);
        var tpl = host.querySelector<HTMLTemplateElement>(PANEL);
        if (!trigger || !tpl) { return; }
        var placement = host.getAttribute('data-wb-hover-placement') || '';
        close();
        var panel = document.createElement('div');
        panel.className = 'wb-hover-card';
        panel.setAttribute('role', pin ? 'dialog' : 'tooltip');
        panel.setAttribute('data-state', 'open');
        panel.appendChild(tpl.content.cloneNode(true));
        ensureLayer().appendChild(panel);
        // ensureLayer 一定返回了 layer。
        (layer as HTMLElement).removeAttribute('hidden');
        if (supportsPopover(panel)) {
            panel.setAttribute('popover', 'manual');
            try { (panel as HTMLElement & { showPopover: () => void }).showPopover(); } catch (_) {}
        }
        current = { host: host, panel: panel, trigger: trigger, pinned: !!pin };
        if (isPinMode(host)) { applyPinState(current, !!pin); }
        document.dispatchEvent(new CustomEvent('wb:hover-open', {
            detail: { host: host, panel: panel, pinned: !!pin }
        }));
        // 先插入（并完成内容格式化与进 Top-Layer）再量尺寸，保证定位与翻转准确。
        place(trigger, panel, placement);
        var imgs = panel.querySelectorAll<HTMLImageElement>('img');
        for (var i = 0; i < imgs.length; i++) {
            if (!imgs[i].complete) {
                imgs[i].addEventListener('load', function () {
                    if (current && current.panel === panel) {
                        place(trigger!, panel, placement);
                    }
                }, { once: true });
            }
        }
        host.setAttribute('data-open', '');
        host.setAttribute('data-state', 'open');
        if (WBUI.layer) {
            WBUI.layer.push(HOVER_LAYER_ID, {
                element: panel,
                trigger: trigger,
                closeOnOutside: false,
                closeOnEscape: true,
                restoreFocus: false,
                onDismiss: function () { close(); }
            });
        }
    }

    function movingTowardPanel(pt: WBPoint2D | null): boolean {
        if (!current || !pt || !leaveOrigin || !WBUI.motion || typeof WBUI.motion.inTriangle !== 'function') {
            return false;
        }
        var pr = current.panel.getBoundingClientRect();
        if (!pr.width || !pr.height) { return false; }
        var side = current.panel.getAttribute('data-side') || 'bottom';
        var a: WBPoint2D;
        var b: WBPoint2D;
        if (side === 'left') {
            a = { x: pr.right, y: pr.top - 10 };
            b = { x: pr.right, y: pr.bottom + 10 };
        } else if (side === 'right') {
            a = { x: pr.left, y: pr.top - 10 };
            b = { x: pr.left, y: pr.bottom + 10 };
        } else if (side === 'top') {
            a = { x: pr.left - 10, y: pr.bottom };
            b = { x: pr.right + 10, y: pr.bottom };
        } else {
            a = { x: pr.left - 10, y: pr.top };
            b = { x: pr.right + 10, y: pr.top };
        }
        return WBUI.motion.inTriangle(pt, leaveOrigin, a, b);
    }

    function scheduleClose() {
        clearTimeout(hideTimer);
        if (!leaveOrigin && lastMouse) {
            leaveOrigin = { x: lastMouse.x, y: lastMouse.y };
        }
        var delay = movingTowardPanel(lastMouse) ? 240 : CLOSE_DELAY;
        hideTimer = setTimeout(close, delay);
    }

    function cancelClose() {
        clearTimeout(hideTimer);
        leaveOrigin = null;
    }

    function scheduleOpen(host: Element) {
        clearTimeout(openTimer);
        openTimer = 0;
        var warm = current !== null || (Date.now() - lastClosedAt < WARM_WINDOW) || host.getAttribute('data-wb-hover') === 'hint';
        if (warm) {
            open(host);
            return;
        }
        openTimer = setTimeout(function () {
            openTimer = 0;
            open(host);
        }, INTENT_DELAY);
    }

    // elementOf 事件目标收窄：只有 Element 才有 closest / contains。
    function elementOf(target: EventTarget | null): Element | null {
        return target instanceof Element ? target : null;
    }

    function hostOf(node: Element | null): Element | null {
        return node ? node.closest(HOST) : null;
    }

    // contains 接受任意 Node（文本节点也算）；这里保持原样，不做 Element 收窄。
    function insidePanel(node: EventTarget | null): boolean {
        return !!(current && node && current.panel.contains(node as Node));
    }

    document.addEventListener('pointerdown', function (e) {
        var pt = (e as PointerEvent).pointerType;
        if (pt && pt !== 'mouse') { lastTouchAt = Date.now(); }
    }, true);

    document.addEventListener('pointermove', function (e) {
        var pe = e as PointerEvent;
        if (pe.pointerType && pe.pointerType !== 'mouse') { return; }
        lastMouse = { x: pe.clientX, y: pe.clientY };
    }, true);

    function recentTouch(): boolean {
        return Date.now() - lastTouchAt < 700;
    }

    document.addEventListener('mouseover', function (e) {
        if (recentTouch()) { return; }
        var me = e as MouseEvent;
        if (typeof me.clientX === 'number' && typeof me.clientY === 'number') {
            lastMouse = { x: me.clientX, y: me.clientY };
        }
        // 已固定时，鼠标移走或掠过别的行都保持当前固定卡，避免误关。
        if (current && current.pinned) {
            cancelClose();
            return;
        }
        var target = elementOf(e.target);
        var host = hostOf(target);
        if (host) {
            cancelClose();
            if (!current || current.host !== host) { scheduleOpen(host); }
            return;
        }
        clearTimeout(openTimer);
        openTimer = 0;
        if (insidePanel(e.target)) { cancelClose(); return; }
        if (current) { scheduleClose(); }
    });

    document.addEventListener('focusin', function (e) {
        if (recentTouch()) { return; }
        var target = elementOf(e.target);
        var host = hostOf(target);
        if (host) {
            if (current && current.pinned && current.host !== host) { return; }
            if (!current || current.host !== host) { open(host, false); }
            return;
        }
        if (current && !insidePanel(e.target)) { close(); }
    });

    document.addEventListener('click', function (e) {
        var target = elementOf(e.target);
        if (target && target.closest(CLOSE_BTN) && insidePanel(target)) {
            close();
            return;
        }
        var host = hostOf(target);
        if (host) {
            if (host.getAttribute('data-wb-hover') === 'hint') { close(); return; }
            if (isPinMode(host)) {
                if (current && current.host === host) {
                    if (current.pinned) { close(); } else { cancelClose(); applyPinState(current, true); }
                } else {
                    open(host, true);
                }
                return;
            }
            // 触屏没有 hover：点一下开、再点一下关。
            if (current && current.host === host) { close(); } else { open(host); }
            return;
        }
        if (current && !insidePanel(e.target)) { close(); }
    });

    document.addEventListener('keydown', function (e) {
        if (e.key === 'Escape') { close(); }
    });
    document.addEventListener('dragstart', function () {
        if (current && current.host.getAttribute('data-wb-hover') === 'hint') { close(); }
    });

    // 坐标是打开那一刻算的：外部滚动与缩放都会让它失效，直接关掉比跟踪重算更不容易出错
    // （面板内部滚动保留，方便用户翻看多条变体或仓库明细）。
    global.addEventListener('scroll', function (e) {
        if (current && e.target instanceof Node && current.panel.contains(e.target)) { return; }
        close();
    }, true);
    global.addEventListener('resize', close);

    // 供测试与将来的程序化调用；也方便在控制台里确认这份基座真的加载了。
    // 共享声明的 current 写作 Element，实际暴露的是内部状态对象；只在赋值处收窄，运行期不变。
    global.WBHover = { open: open, close: close, get current() { return current; } } as unknown as WBHoverApi;
})(window as WBUIGlobalHost);
