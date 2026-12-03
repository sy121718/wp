// 多形态叙事时间线交互增强：支持环状旋转、左轴右画、横向点击切换与可选自动轮播。
function initTimelines() {
    var nodes = document.querySelectorAll<HTMLElement>('[data-timeline]');
    if (!nodes.length) return;

    var reduced = false;
    try {
        reduced = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    } catch (_) {
        reduced = false;
    }

    nodes.forEach(function (root) {
        if (root.dataset.tlBound === '1') return;
        root.dataset.tlBound = '1';

        var count = parseInt(root.dataset.tlCount || '0', 10) || 0;
        if (count <= 0) return;
        var active = parseInt(root.dataset.tlActive || '0', 10) || 0;
        var triggers = root.querySelectorAll<HTMLElement>('[data-tl-idx]');
        var panels = root.querySelectorAll<HTMLElement>('[data-tl-panel]');

        function setActive(next: number) {
            active = ((next % count) + count) % count;
            root.dataset.tlActive = String(active);
            root.style.setProperty('--sky-tl-active', String(active));
            triggers.forEach(function (el) {
                var idx = parseInt(el.dataset.tlIdx || '-1', 10);
                var on = idx === active;
                el.classList.toggle('is-active', on);
                if (el.hasAttribute('aria-pressed')) {
                    el.setAttribute('aria-pressed', on ? 'true' : 'false');
                }
            });
            panels.forEach(function (el) {
                var idx = parseInt(el.dataset.tlPanel || '-1', 10);
                el.classList.toggle('is-active', idx === active);
            });
        }

        triggers.forEach(function (el) {
            el.addEventListener('click', function () {
                var idx = parseInt(el.dataset.tlIdx || '0', 10);
                if (Number.isFinite(idx)) setActive(idx);
            });
        });

        var prev = root.querySelector<HTMLElement>('[data-tl-prev]');
        var next = root.querySelector<HTMLElement>('[data-tl-next]');
        if (prev) prev.addEventListener('click', function () { setActive(active - 1); });
        if (next) next.addEventListener('click', function () { setActive(active + 1); });

        var interval = parseInt(root.dataset.tlAutoplay || '0', 10) || 0;
        if (interval >= 1500 && !reduced && count > 1) {
            var timer: number | null = null;
            var paused = false;
            var start = function () {
                if (timer !== null || paused) return;
                timer = window.setInterval(function () { setActive(active + 1); }, interval);
            };
            var stop = function () {
                if (timer !== null) {
                    window.clearInterval(timer);
                    timer = null;
                }
            };
            root.addEventListener('mouseenter', function () { paused = true; stop(); });
            root.addEventListener('mouseleave', function () { paused = false; start(); });
            root.addEventListener('focusin', function () { paused = true; stop(); });
            root.addEventListener('focusout', function () { paused = false; start(); });
            start();
        }
    });
}
