// 页眉结构壳滚动与菜单展开增强：
// 1) overlap 态动态测量自身高度写入 --sky-hdr-height，在不遮挡顶部公告栏的前提下叠压 Hero；
// 2) sticky 态按滚动距离与方向切换 .is-scrolled / .is-hidden（编辑态不自动隐藏）；
// 3) 展开 Mega Menu 或下拉子菜单时同步切换 .is-menu-open，让透明页眉转实底。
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
        var overlap = el.dataset.headerOverlap === '1';
        var hasSticky = stickyMode === 'stick' || stickyMode === 'smart';
        if (!overlap && !hasSticky) return;

        if (overlap) {
            var syncHeight = function () {
                var h = el.offsetHeight;
                if (h > 0) el.style.setProperty('--sky-hdr-height', h + 'px');
            };
            syncHeight();
            if (typeof ResizeObserver !== 'undefined') {
                var ro = new ResizeObserver(syncHeight);
                ro.observe(el);
            }
        }

        function syncMenuOpen() {
            var open = false;
            var items = el.querySelectorAll<HTMLElement>('.sky-nav-item.has-panel, .sky-nav-item.has-children');
            for (var i = 0; i < items.length; i++) {
                var item = items[i];
                if (item.matches(':hover') || item.contains(document.activeElement)) {
                    open = true;
                    break;
                }
                var toggle = item.querySelector<HTMLInputElement>('.sky-nav-panel-toggle, .sky-nav-sub-toggle');
                if (toggle && toggle.checked) {
                    open = true;
                    break;
                }
            }
            el.classList.toggle('is-menu-open', open);
        }

        el.querySelectorAll<HTMLElement>('.sky-nav-item.has-panel, .sky-nav-item.has-children').forEach(function (item) {
            item.addEventListener('mouseenter', syncMenuOpen);
            item.addEventListener('mouseleave', function () { window.setTimeout(syncMenuOpen, 30); });
        });
        el.addEventListener('focusin', syncMenuOpen);
        el.addEventListener('focusout', function () { window.setTimeout(syncMenuOpen, 0); });
        el.addEventListener('change', syncMenuOpen);

        if (!hasSticky) return;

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
