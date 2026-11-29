// 等面积画幅：点比例按钮改画框宽高（面积不变，构建期已按面积算好宽高）。
function initAspectSwitches() {
    var roots = document.querySelectorAll<HTMLElement>('[data-aspect-switch]');
    if (!roots.length) return;
    roots.forEach(function (el) {
        if (el.dataset.apBound === '1') return;
        el.dataset.apBound = '1';
        var frame = el.querySelector<HTMLElement>('.sky-ap-frame');
        var btns = el.querySelectorAll<HTMLElement>('.sky-ap-btn');
        el.addEventListener('click', function (e) {
            var target = e.target as HTMLElement;
            var btn = target.closest<HTMLElement>('.sky-ap-btn');
            if (!btn || !frame) return;
            var w = Number(btn.dataset.w || 0);
            var h = Number(btn.dataset.h || 0);
            if (w > 0 && h > 0) {
                frame.style.width = w + 'px';
                frame.style.height = h + 'px';
            }
            btns.forEach(function (b) {
                var on = b === btn;
                b.classList.toggle('is-active', on);
                b.setAttribute('aria-pressed', on ? 'true' : 'false');
            });
            el.dispatchEvent(new CustomEvent('sky:aspect', { bubbles: true, detail: { ratio: btn.dataset.ratio || '' } }));
        });
    });
}
