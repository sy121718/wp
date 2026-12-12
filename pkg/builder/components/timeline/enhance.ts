// 多形态叙事时间线交互增强：支持环状旋转与慢速公转、左轴右画、横向点击切换、可选自动轮播及 3D 光环隧道滚动叙事。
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

        var mode = root.dataset.tlMode || 'tree';
        var count = parseInt(root.dataset.tlCount || '0', 10) || 0;
        if (count <= 0) return;

        if (mode === 'tunnel') {
            initTimelineTunnel(root, count, reduced);
            return;
        }

        var active = parseInt(root.dataset.tlActive || '0', 10) || 0;
        var triggers = root.querySelectorAll<HTMLElement>('[data-tl-idx]');
        var panels = root.querySelectorAll<HTMLElement>('[data-tl-panel]');

        function setActive(next: number) {
            active = ((next % count) + count) % count;
            root.dataset.tlActive = String(active);
            root.style.setProperty('--sky-tl-active', String(active));
            var activeColor = '';
            triggers.forEach(function (el) {
                var idx = parseInt(el.dataset.tlIdx || '-1', 10);
                var on = idx === active;
                el.classList.toggle('is-active', on);
                if (el.hasAttribute('aria-pressed')) {
                    el.setAttribute('aria-pressed', on ? 'true' : 'false');
                }
                if (on) {
                    activeColor = el.dataset.tlColor || '';
                }
            });
            if (activeColor) {
                root.style.setProperty('--sky-tl-active-color', activeColor);
            }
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

        // 环状慢速公转：鼠标悬浮或聚焦外圈时平滑暂停，移开后恢复；离开视口或标签隐藏时不空转。
        if (mode === 'ring' && root.dataset.tlSpin === '1' && !reduced && count > 1) {
            var spinAngle = 0;
            var spinHover = false;
            var spinFocus = false;
            var inView = true;
            var lastTs = 0;
            var orbit = root.querySelector<HTMLElement>('[data-tl-orbit]');
            if (orbit) {
                orbit.addEventListener('mouseenter', function () { spinHover = true; });
                orbit.addEventListener('mouseleave', function () { spinHover = false; lastTs = 0; });
                orbit.addEventListener('focusin', function () { spinFocus = true; });
                orbit.addEventListener('focusout', function (e: FocusEvent) {
                    var target = e.relatedTarget as Node | null;
                    if (target && orbit && orbit.contains(target)) return;
                    spinFocus = false;
                    lastTs = 0;
                });
            }
            if (typeof IntersectionObserver !== 'undefined') {
                var io = new IntersectionObserver(function (entries) {
                    inView = entries.some(function (entry) { return entry.isIntersecting; });
                    if (inView) lastTs = 0;
                }, { threshold: 0.05 });
                io.observe(root);
            }
            var stepSpin = function (ts: number) {
                if (!document.body.contains(root)) return;
                if (!spinHover && !spinFocus && inView && !document.hidden) {
                    if (lastTs > 0) {
                        var dt = Math.min(ts - lastTs, 100);
                        spinAngle = (spinAngle + (dt / 1000) * 6) % 360;
                        root.style.setProperty('--sky-tl-spin', spinAngle.toFixed(2) + 'deg');
                    }
                    lastTs = ts;
                } else {
                    lastTs = 0;
                }
                requestAnimationFrame(stepSpin);
            };
            requestAnimationFrame(stepSpin);
        }

        var interval = parseInt(root.dataset.tlAutoplay || '0', 10) || 0;
        if (interval >= 1500 && !reduced && count > 1) {
            var timer: number | null = null;
            var paused = false;
            var start = function () {
                if (timer !== null || paused) return;
                timer = window.setInterval(function () {
                    if (!root.isConnected) { stop(); return; }
                    if (document.hidden) { return; }
                    setActive(active + 1);
                }, interval);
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
            root.addEventListener('focusout', function (e: FocusEvent) {
                var nextTarget = e.relatedTarget as Node | null;
                if (nextTarget && root.contains(nextTarget)) return;
                paused = false;
                start();
            });
            // 标签页在后台时不推进自动轮播，回到前台再继续。
            var onVisibility = function () {
                if (!root.isConnected) {
                    document.removeEventListener('visibilitychange', onVisibility);
                    stop();
                    return;
                }
                if (document.hidden) { stop(); } else { start(); }
            };
            document.addEventListener('visibilitychange', onVisibility);
            start();
        }
    });
}

function initTimelineTunnel(root: HTMLElement, count: number, reduced: boolean) {
    if (reduced) {
        root.dataset.tlReduced = '1';
        return;
    }

    var track = root.querySelector<HTMLElement>('[data-tl-tunnel-track]');
    var stage = root.querySelector<HTMLElement>('[data-tl-tunnel-stage]');
    if (!track || !stage) return;

    var bg = root.querySelector<HTMLElement>('[data-tl-tunnel-bg]');
    var counter = root.querySelector<HTMLElement>('[data-tl-counter]');
    var stepEl = root.querySelector<HTMLElement>('[data-tl-step]');
    var layers = [].slice.call(root.querySelectorAll<HTMLElement>('[data-tl-layer]')) as HTMLElement[];
    var dots = [].slice.call(root.querySelectorAll<HTMLElement>('[data-tl-jump]')) as HTMLElement[];
    var skipBtn = root.querySelector<HTMLElement>('[data-tl-skip]');

    var SPACING = 460;
    var rafPending = false;

    function pad2(v: number): string {
        return v < 10 ? '0' + v : String(v);
    }

    function update() {
        rafPending = false;
        if (!track || !stage) return;
        var rect = track.getBoundingClientRect();
        var travel = Math.max(track.offsetHeight - stage.offsetHeight, 1);
        var p = Math.max(0, Math.min(1, -rect.top / travel));
        var advance = p * Math.max(count - 1, 1) * SPACING;

        if (bg) {
            bg.style.transform = 'translateY(' + (4 - 8 * p).toFixed(2) + '%)';
        }

        var bestIdx = 0;
        var bestDist = Infinity;
        layers.forEach(function (layer, i) {
            var z = -i * SPACING + advance;
            if (i === count - 1 && z > 40) {
                z = 40;
            }
            var dist = Math.abs(z);
            if (dist < bestDist) {
                bestDist = dist;
                bestIdx = i;
            }
            var copy = layer.querySelector<HTMLElement>('.sky-tl-ring-copy');
            var ringAlpha = z > 180 ? Math.max(0, 1 - (z - 180) / 100) : Math.max(0.28, 1 - Math.abs(z) / (SPACING * 3.2));
            var copyAlpha = dist < 240 ? Math.max(0, 1 - dist / 240) : 0;

            layer.style.setProperty('--sky-tl-z', z.toFixed(1) + 'px');
            layer.style.opacity = ringAlpha.toFixed(3);
            layer.style.visibility = z > 240 ? 'hidden' : 'visible';
            if (copy) {
                copy.style.opacity = copyAlpha.toFixed(3);
            }
        });

        root.dataset.tlActive = String(bestIdx);
        layers.forEach(function (layer, i) {
            layer.classList.toggle('is-active', i === bestIdx);
        });
        dots.forEach(function (dot, i) {
            dot.classList.toggle('is-active', i === bestIdx);
        });
        var activeLayer = layers[bestIdx];
        if (activeLayer) {
            var color = getComputedStyle(activeLayer).getPropertyValue('--sky-tl-item-color').trim();
            if (color) {
                root.style.setProperty('--sky-tl-active-color', color);
            }
            if (counter) {
                counter.textContent = activeLayer.dataset.tlLayerTag || pad2(bestIdx + 1);
            }
        }
        if (stepEl) {
            stepEl.textContent = pad2(bestIdx + 1) + ' / ' + pad2(count);
        }
    }

    function schedule() {
        if (rafPending) return;
        rafPending = true;
        requestAnimationFrame(update);
    }

    window.addEventListener('scroll', schedule, { passive: true });
    window.addEventListener('resize', schedule, { passive: true });

    if (skipBtn) {
        skipBtn.addEventListener('click', function () {
            var targetTop = window.scrollY + track!.getBoundingClientRect().bottom;
            window.scrollTo({ top: targetTop, behavior: 'smooth' });
        });
    }

    dots.forEach(function (dot) {
        dot.addEventListener('click', function () {
            var idx = parseInt(dot.dataset.tlJump || '0', 10);
            if (!Number.isFinite(idx) || !track || !stage) return;
            var travel = Math.max(track.offsetHeight - stage.offsetHeight, 1);
            var ratio = count > 1 ? idx / (count - 1) : 0;
            var targetTop = window.scrollY + track.getBoundingClientRect().top + ratio * travel;
            window.scrollTo({ top: targetTop, behavior: 'smooth' });
        });
    });

    update();
}
