// interactivepad 交互增强：6 种指针与触控物理微互动装置（禁止使用 export）。
function initInteractivePad(): void {
    var roots = document.querySelectorAll<HTMLElement>('[data-interactivepad]');
    if (!roots.length) return;

    var reducedMotion = typeof window !== 'undefined'
        && typeof window.matchMedia === 'function'
        && window.matchMedia('(prefers-reduced-motion: reduce)').matches;

    roots.forEach(function (root) {
        if (root.dataset.ipBound === '1') return;
        root.dataset.ipBound = '1';

        var variant = root.dataset.variant || 'magnet';
        if (variant === 'magnet') {
            bindMagnet(root);
        } else if (variant === 'ripple') {
            bindRipple(root);
        } else if (variant === 'string') {
            bindChord(root, reducedMotion);
        } else if (variant === 'snapgrid') {
            bindSnapGrid(root);
        } else if (variant === 'clock') {
            bindClock(root, reducedMotion);
        } else if (variant === 'vinyl') {
            bindVinyl(root, reducedMotion);
        }
    });

    function bindMagnet(root: HTMLElement): void {
        const rawGrid = root.querySelector<HTMLElement>('[data-ip-magnet]');
        if (!rawGrid) return;
        const grid: HTMLElement = rawGrid;
        const dots = Array.from(grid.querySelectorAll<HTMLElement>('[data-ip-dot]'));

        grid.addEventListener('pointermove', function (e: PointerEvent) {
            var rect = grid.getBoundingClientRect();
            var px = e.clientX - rect.left;
            var py = e.clientY - rect.top;
            dots.forEach(function (dot) {
                var cx = dot.offsetLeft + dot.offsetWidth / 2;
                var cy = dot.offsetTop + dot.offsetHeight / 2;
                var dx = px - cx;
                var dy = py - cy;
                var dist = Math.hypot(dx, dy);
                if (dist < 88 && dist > 0.5) {
                    var pull = (1 - dist / 88) * 9;
                    var scale = 1 + (1 - dist / 88) * 0.65;
                    dot.style.transform = 'translate(' + (dx / dist * pull).toFixed(2) + 'px,' + (dy / dist * pull).toFixed(2) + 'px) scale(' + scale.toFixed(2) + ')';
                    dot.classList.add('is-near');
                } else {
                    dot.style.transform = '';
                    dot.classList.remove('is-near');
                }
            });
        });

        grid.addEventListener('pointerleave', function () {
            dots.forEach(function (dot) {
                dot.style.transform = '';
                dot.classList.remove('is-near');
            });
        });
    }

    function bindRipple(root: HTMLElement): void {
        const rawPad = root.querySelector<HTMLButtonElement>('[data-ip-ripple]');
        if (!rawPad) return;
        const pad: HTMLButtonElement = rawPad;

        pad.addEventListener('pointerdown', function (e: PointerEvent) {
            var rect = pad.getBoundingClientRect();
            var x = e.clientX ? e.clientX - rect.left : rect.width / 2;
            var y = e.clientY ? e.clientY - rect.top : rect.height / 2;
            spawnWave(pad, x, y);
        });

        pad.addEventListener('keydown', function (e: KeyboardEvent) {
            if (e.key === 'Enter' || e.key === ' ') {
                var rect = pad.getBoundingClientRect();
                spawnWave(pad, rect.width / 2, rect.height / 2);
            }
        });
    }

    function spawnWave(pad: HTMLElement, x: number, y: number): void {
        var wave = document.createElement('span');
        wave.className = 'sky-ip-wave';
        wave.style.left = x.toFixed(1) + 'px';
        wave.style.top = y.toFixed(1) + 'px';
        pad.appendChild(wave);
        wave.addEventListener('animationend', function () {
            wave.remove();
        }, { once: true });
        window.setTimeout(function () {
            if (wave.parentNode) wave.remove();
        }, 850);
    }

    function bindChord(root: HTMLElement, reduced: boolean): void {
        const rawWrap = root.querySelector<HTMLElement>('[data-ip-string]');
        const rawPath = root.querySelector<SVGPathElement>('[data-ip-chord]');
        if (!rawWrap || !rawPath) return;
        const wrap: HTMLElement = rawWrap;
        const pathEl: SVGPathElement = rawPath;

        var dragging = false;
        var ctrlX = 120;
        var ctrlY = 48;
        var velY = 0;
        var rafId = 0;

        function setChord(x: number, y: number): void {
            pathEl.setAttribute('d', 'M 16 48 Q ' + x.toFixed(1) + ' ' + y.toFixed(1) + ' 224 48');
        }

        function releaseSpring(): void {
            if (reduced) {
                ctrlX = 120;
                ctrlY = 48;
                setChord(120, 48);
                return;
            }
            if (rafId) cancelAnimationFrame(rafId);
            var last = performance.now();
            function tick(now: number): void {
                var dt = Math.min((now - last) / 1000, 0.032);
                last = now;
                var force = -340 * (ctrlY - 48) - 10 * velY;
                velY += force * dt;
                ctrlY += velY * dt;
                ctrlX += (120 - ctrlX) * Math.min(dt * 12, 1);
                setChord(ctrlX, ctrlY);
                if (Math.abs(ctrlY - 48) > 0.25 || Math.abs(velY) > 1.5) {
                    rafId = requestAnimationFrame(tick);
                } else {
                    ctrlX = 120;
                    ctrlY = 48;
                    velY = 0;
                    setChord(120, 48);
                    rafId = 0;
                }
            }
            rafId = requestAnimationFrame(tick);
        }

        function updateFromPointer(e: PointerEvent): void {
            var rect = wrap.getBoundingClientRect();
            if (!rect.width || !rect.height) return;
            var nx = Math.max(0.15, Math.min(0.85, (e.clientX - rect.left) / rect.width));
            var ny = Math.max(-0.15, Math.min(1.15, (e.clientY - rect.top) / rect.height));
            ctrlX = 16 + nx * 208;
            ctrlY = 48 + (ny - 0.5) * 86;
            setChord(ctrlX, ctrlY);
        }

        wrap.addEventListener('pointerdown', function (e: PointerEvent) {
            dragging = true;
            if (rafId) {
                cancelAnimationFrame(rafId);
                rafId = 0;
            }
            try { wrap.setPointerCapture(e.pointerId); } catch (_) { /* ignore */ }
            updateFromPointer(e);
        });

        wrap.addEventListener('pointermove', function (e: PointerEvent) {
            if (!dragging) {
                var rect = wrap.getBoundingClientRect();
                var dy = ((e.clientY - rect.top) / Math.max(rect.height, 1) - 0.5) * 32;
                setChord(120, 48 + dy);
                return;
            }
            updateFromPointer(e);
        });

        wrap.addEventListener('pointerup', function () {
            dragging = false;
            releaseSpring();
        });
        wrap.addEventListener('pointerleave', function () {
            if (!dragging) releaseSpring();
        });
    }

    function bindSnapGrid(root: HTMLElement): void {
        const rawGrid = root.querySelector<HTMLElement>('[data-ip-snapgrid]');
        const rawThumb = root.querySelector<HTMLElement>('[data-ip-thumb]');
        if (!rawGrid || !rawThumb) return;
        const grid: HTMLElement = rawGrid;
        const thumb: HTMLElement = rawThumb;
        const cells = Array.from(grid.querySelectorAll<HTMLButtonElement>('[data-ip-cell]'));

        function snapTo(cell: HTMLButtonElement): void {
            cells.forEach(function (c) { c.classList.remove('is-active'); });
            cell.classList.add('is-active');
            thumb.style.transform = 'translate(' + cell.offsetLeft + 'px,' + cell.offsetTop + 'px)';
        }

        cells.forEach(function (cell) {
            cell.addEventListener('click', function () { snapTo(cell); });
            cell.addEventListener('pointerenter', function () { snapTo(cell); });
        });
    }

    function bindClock(root: HTMLElement, reduced: boolean): void {
        const rawHour = root.querySelector<SVGElement>('[data-ip-hand="hour"]');
        const rawMin = root.querySelector<SVGElement>('[data-ip-hand="min"]');
        const rawSec = root.querySelector<SVGElement>('[data-ip-hand="sec"]');
        if (!rawHour || !rawMin || !rawSec) return;
        const hourEl: SVGElement = rawHour;
        const minEl: SVGElement = rawMin;
        const secEl: SVGElement = rawSec;

        function renderNow(): void {
            var now = new Date();
            var ms = now.getMilliseconds();
            var sec = now.getSeconds() + ms / 1000;
            var min = now.getMinutes() + sec / 60;
            var hr = (now.getHours() % 12) + min / 60;
            secEl.style.transform = 'rotate(' + (sec * 6).toFixed(2) + 'deg)';
            minEl.style.transform = 'rotate(' + (min * 6).toFixed(2) + 'deg)';
            hourEl.style.transform = 'rotate(' + (hr * 30).toFixed(2) + 'deg)';
        }

        renderNow();
        if (reduced) return;

        function loop(): void {
            if (!root.isConnected) return;
            if (!document.hidden) renderNow();
            requestAnimationFrame(loop);
        }
        requestAnimationFrame(loop);
    }

    function bindVinyl(root: HTMLElement, reduced: boolean): void {
        const rawWrap = root.querySelector<HTMLElement>('[data-ip-vinyl]');
        const rawBtn = root.querySelector<HTMLButtonElement>('[data-ip-disc]');
        const rawPlatter = root.querySelector<HTMLElement>('[data-ip-platter]');
        if (!rawWrap || !rawBtn || !rawPlatter) return;
        const wrap: HTMLElement = rawWrap;
        const btn: HTMLButtonElement = rawBtn;
        const platter: HTMLElement = rawPlatter;

        var angle = 0;
        var playing = !reduced;
        var scrubbing = false;
        var lastPtrAngle = 0;
        var moved = false;

        wrap.setAttribute('data-playing', playing ? '1' : '0');

        function ptrAngle(e: PointerEvent): number {
            var rect = platter.getBoundingClientRect();
            var cx = rect.left + rect.width / 2;
            var cy = rect.top + rect.height / 2;
            return Math.atan2(e.clientY - cy, e.clientX - cx) * (180 / Math.PI);
        }

        btn.addEventListener('pointerdown', function (e: PointerEvent) {
            scrubbing = true;
            moved = false;
            lastPtrAngle = ptrAngle(e);
            try { btn.setPointerCapture(e.pointerId); } catch (_) { /* ignore */ }
        });

        btn.addEventListener('pointermove', function (e: PointerEvent) {
            if (!scrubbing) return;
            var cur = ptrAngle(e);
            var delta = cur - lastPtrAngle;
            if (delta > 180) delta -= 360;
            if (delta < -180) delta += 360;
            if (Math.abs(delta) > 0.6) moved = true;
            angle += delta;
            lastPtrAngle = cur;
            platter.style.transform = 'rotate(' + angle.toFixed(1) + 'deg)';
        });

        btn.addEventListener('pointerup', function () {
            scrubbing = false;
        });

        btn.addEventListener('click', function () {
            if (moved) {
                moved = false;
                return;
            }
            playing = !playing;
            wrap.setAttribute('data-playing', playing ? '1' : '0');
        });

        var lastTime = performance.now();
        function spin(now: number): void {
            if (!root.isConnected) return;
            var dt = Math.min((now - lastTime) / 1000, 0.05);
            lastTime = now;
            if (playing && !scrubbing && !document.hidden) {
                angle = (angle + dt * 68) % 360;
                platter.style.transform = 'rotate(' + angle.toFixed(1) + 'deg)';
            }
            requestAnimationFrame(spin);
        }
        requestAnimationFrame(spin);
    }
}
