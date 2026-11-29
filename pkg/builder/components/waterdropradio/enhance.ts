// 水滴单选：点击/方向键切换选中项。选中价签的位置由 --sky-wd-index 驱动，
// 切换瞬间加 is-moving 让 CSS 播放「拉长再落下」的水滴动画。
function initWaterdropRadios() {
    var groups = document.querySelectorAll<HTMLElement>('[data-waterdrop]');
    if (!groups.length) return;
    groups.forEach(function (el) {
        if (el.dataset.wdBound === '1') return;
        el.dataset.wdBound = '1';
        var opts = el.querySelectorAll<HTMLElement>('.sky-wd-opt');
        var inputs = el.querySelectorAll<HTMLInputElement>('.sky-wd-native');
        function select(idx: number, focus: boolean) {
            if (idx < 0 || idx >= opts.length) return;
            el.style.setProperty('--sky-wd-index', String(idx));
            el.classList.add('is-moving');
            window.setTimeout(function () { el.classList.remove('is-moving'); }, 340);
            opts.forEach(function (b, i) {
                var on = i === idx;
                b.classList.toggle('is-active', on);
                b.setAttribute('aria-checked', on ? 'true' : 'false');
                b.tabIndex = on ? 0 : -1;
            });
            if (inputs[idx]) inputs[idx].checked = true;
            if (focus) opts[idx].focus();
            el.dispatchEvent(new CustomEvent('sky:waterdrop', { bubbles: true, detail: { index: idx } }));
        }
        el.addEventListener('click', function (e) {
            var target = e.target as HTMLElement;
            var btn = target.closest<HTMLElement>('.sky-wd-opt');
            if (!btn) return;
            select(Array.prototype.indexOf.call(opts, btn), false);
        });
        el.addEventListener('keydown', function (e: KeyboardEvent) {
            if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight' && e.key !== 'ArrowUp' && e.key !== 'ArrowDown') return;
            var target = e.target as HTMLElement;
            var btn = target.closest<HTMLElement>('.sky-wd-opt');
            if (!btn) return;
            e.preventDefault();
            var cur = Array.prototype.indexOf.call(opts, btn);
            var next = (e.key === 'ArrowLeft' || e.key === 'ArrowUp') ? cur - 1 : cur + 1;
            if (next < 0) next = opts.length - 1;
            if (next >= opts.length) next = 0;
            select(next, true);
        });
        // 初始 roving tabindex：只有选中项进 Tab 序列。
        opts.forEach(function (b, i) { b.tabIndex = b.classList.contains('is-active') ? 0 : -1; });
    });
}
