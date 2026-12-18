/* ui/segmented.ts — 后台与编辑器分段控件（.wb-seg）弹簧滑块增强。
 *
 * 兼容两种模板结构：
 *   1. 后台单选分段：<div class="wb-seg" role="radiogroup"><label class="wb-seg-item"><input type="radio">…</label></div>
 *   2. 编辑器按钮分段：<div class="wb-seg"><button type="button" class="wb-seg-btn is-active">…</button></div>
 *
 * 行为：在容器上设置 --seg-x / --seg-y / --seg-w / --seg-h 与 data-seg-ready="1"，
 * 让底层 ::before 滑块以弹簧曲线跟随当前选中项平滑移动（支持多行换行与程序化切换）；
 * 宽度为 0（隐藏态）时不置就绪标记，保留静态选中背景兜底。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = ((global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime)) as WBUIRuntime;
    global.WBUI = WBUI;
    WBUI.controls = WBUI.controls || [];

    var lastPos = new WeakMap<Element, { x: number; y: number }>();

    function activeItem(group: Element): HTMLElement | null {
        var inputs = WBUI.$$<HTMLInputElement>('input[type="radio"]', group);
        for (var i = 0; i < inputs.length; i++) {
            if (inputs[i].checked) {
                var item = inputs[i].closest('.wb-seg-item');
                if (item && group.contains(item)) {
                    return item as HTMLElement;
                }
                var sib = inputs[i].nextElementSibling;
                if (sib instanceof HTMLElement && sib.tagName === 'LABEL' && group.contains(sib)) {
                    return sib;
                }
            }
        }
        var btns = WBUI.$$<HTMLElement>('.wb-seg-btn.is-active', group);
        for (var j = 0; j < btns.length; j++) {
            if (btns[j].closest('.wb-seg, [data-wb-seg]') === group) {
                return btns[j];
            }
        }
        return null;
    }

    function syncIndicator(group: HTMLElement, animate: boolean): void {
        var active = activeItem(group);
        if (!active) {
            group.removeAttribute('data-seg-ready');
            group.removeAttribute('data-seg-animated');
            return;
        }
        var w = active.offsetWidth;
        var h = active.offsetHeight;
        if (!w) {
            // 未渲染或隐藏态不标 ready，保留原生 CSS 选中背景兜底。
            return;
        }
        var x = active.offsetLeft;
        var y = active.offsetTop;
        var prev = lastPos.get(group);
        lastPos.set(group, { x: x, y: y });

        if (WBUI.motion && typeof WBUI.motion.stretch === 'function') {
            WBUI.motion.stretch(group, {
                varPrefix: 'seg',
                x: x,
                width: w,
                y: y,
                height: h,
                fromX: prev ? prev.x : undefined,
                animate: animate
            });
            return;
        }

        if (prev && prev.x !== x) {
            group.setAttribute('data-seg-dir', x > prev.x ? 'right' : 'left');
        }
        if (animate) {
            group.setAttribute('data-seg-animated', '1');
        } else {
            group.removeAttribute('data-seg-animated');
        }
        group.style.setProperty('--seg-x', Math.round(x) + 'px');
        group.style.setProperty('--seg-w', Math.round(w) + 'px');
        group.style.setProperty('--seg-y', Math.round(y) + 'px');
        group.style.setProperty('--seg-h', Math.round(h) + 'px');
        group.setAttribute('data-seg-ready', '1');
    }

    function init(root: ParentNode): void {
        WBUI.each(WBUI.$$<HTMLElement>('.wb-seg, [data-wb-seg="1"]', root), function (group) {
            var setup = function (signal?: AbortSignal) {
                syncIndicator(group, false);

                var onChange = function (ev: Event) {
                    var target = ev.target as Element | null;
                    if (!target || !group.contains(target)) { return; }
                    syncIndicator(group, true);
                };

                var onClick = function (ev: Event) {
                    var btn = (ev.target as Element | null)?.closest('.wb-seg-btn');
                    if (!btn || btn.closest('.wb-seg') !== group) { return; }
                    Promise.resolve().then(function () {
                        if (group.isConnected) { syncIndicator(group, true); }
                    });
                };

                var onResize = function () {
                    syncIndicator(group, false);
                };

                group.addEventListener('change', onChange, signal ? { signal: signal } : undefined);
                group.addEventListener('click', onClick, signal ? { signal: signal } : undefined);

                var MO = global.MutationObserver || global.WebKitMutationObserver;
                if (typeof MO === 'function') {
                    var classObs = new MO(function () {
                        syncIndicator(group, true);
                    });
                    classObs.observe(group, { subtree: true, attributes: true, attributeFilter: ['class'] });
                    if (signal) {
                        signal.addEventListener('abort', function () { classObs.disconnect(); }, { once: true });
                    }
                }

                if (typeof global.ResizeObserver === 'function') {
                    var ro = new global.ResizeObserver(onResize);
                    ro.observe(group);
                    if (signal) {
                        signal.addEventListener('abort', function () { ro.disconnect(); }, { once: true });
                    }
                }
                if (typeof global.addEventListener === 'function') {
                    global.addEventListener('resize', onResize, signal ? { signal: signal } : undefined);
                }
            };

            if (typeof WBUI.mount === 'function') {
                WBUI.mount(group, 'Segmented', setup);
            } else if (WBUI.markOnce(group, 'Segmented')) {
                setup();
            }
        });
    }

    WBUI.register(init);
})(window as WBUIGlobalHost);
