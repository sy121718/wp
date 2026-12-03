// 语境光标提示：仅当页面存在 [data-cursor-text] 且设备支持精细指针时按需激活。
// 触屏设备（pointer: coarse）直接跳过，零开销、不挡点击（pointer-events: none）。
function initCursorHints() {
    var targets = document.querySelectorAll<HTMLElement>('[data-cursor-text]');
    if (!targets.length) return;
    try {
        if (!window.matchMedia('(pointer: fine)').matches) return;
    } catch (e) {
        return;
    }
    if (document.body.dataset.skyCursorBound === '1') return;
    document.body.dataset.skyCursorBound = '1';

    var pill = document.createElement('div');
    pill.setAttribute('aria-hidden', 'true');
    pill.style.cssText = 'position:fixed;top:0;left:0;z-index:980;pointer-events:none;padding:6px 12px;border-radius:999px;background:var(--sky-c-text,#101010);color:var(--sky-c-bg,#fff);font-size:12px;font-weight:600;letter-spacing:0.04em;white-space:nowrap;opacity:0;transform:translate3d(-999px,-999px,0) scale(0.9);transition:opacity 160ms ease,transform 80ms ease-out;box-shadow:0 8px 20px rgba(0,0,0,0.22);';
    document.body.appendChild(pill);

    var active: HTMLElement | null = null;
    var curX = 0;
    var curY = 0;

    function show(el: HTMLElement, x: number, y: number) {
        var text = el.getAttribute('data-cursor-text') || '';
        if (!text) {
            hide();
            return;
        }
        active = el;
        pill.textContent = text;
        pill.style.opacity = '1';
        pill.style.transform = 'translate3d(' + (x + 14) + 'px,' + (y + 14) + 'px,0) scale(1)';
    }

    function hide() {
        active = null;
        pill.style.opacity = '0';
        pill.style.transform = 'translate3d(' + (curX + 14) + 'px,' + (curY + 14) + 'px,0) scale(0.9)';
    }

    document.addEventListener('pointermove', function (e) {
        curX = e.clientX;
        curY = e.clientY;
        var el = e.target instanceof Element ? e.target.closest<HTMLElement>('[data-cursor-text]') : null;
        if (el) {
            show(el, curX, curY);
        } else if (active) {
            hide();
        }
    }, { passive: true });

    document.addEventListener('pointerleave', hide, { passive: true });
    window.addEventListener('scroll', function () {
        if (!active) return;
        var under = document.elementFromPoint(curX, curY);
        var el = under ? under.closest<HTMLElement>('[data-cursor-text]') : null;
        if (!el) hide();
    }, { passive: true });
}
