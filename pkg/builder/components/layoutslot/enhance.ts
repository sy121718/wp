// 页眉结构壳滚动增强：根据滚动距离与方向切换吸顶态（.is-scrolled）及智能显隐（.is-hidden）。
// 工作台编辑态不自动隐藏页眉，以免作者编辑时页眉突然消失。
function initHeaderShells() {
    var shells = document.querySelectorAll<HTMLElement>('[data-sky-header]');
    if (!shells.length) return;
    var inEditor = false;
    try {
        inEditor = new URLSearchParams(window.location.search).get('editor') === '1' || !!document.querySelector('[data-sky-id]');
    } catch (_) {
        inEditor = false;
    }

    shells.forEach(function (el) {
        if (el.dataset.skyHeaderBound === '1') return;
        el.dataset.skyHeaderBound = '1';

        var stickyMode = el.dataset.headerSticky || 'off';
        if (stickyMode !== 'stick' && stickyMode !== 'smart') return;

        var threshold = parseInt(el.dataset.headerThreshold || '80', 10);
        if (!Number.isFinite(threshold) || threshold < 0) threshold = 80;

        var lastY = window.scrollY || 0;
        var ticking = false;

        function update() {
            ticking = false;
            var y = window.scrollY || 0;
            var scrolled = y > threshold;
            el.classList.toggle('is-scrolled', scrolled);
            if (stickyMode === 'smart' && !inEditor) {
                var goingDown = y > lastY && y > threshold + 40;
                if (goingDown) el.classList.add('is-hidden');
                else if (y < lastY || !scrolled) el.classList.remove('is-hidden');
            } else {
                el.classList.remove('is-hidden');
            }
            lastY = y;
        }

        window.addEventListener('scroll', function () {
            if (ticking) return;
            ticking = true;
            window.requestAnimationFrame(update);
        }, { passive: true });
        update();
    });
}
