    // ---------- 液体滑块：拖动即时跟手并让前缘倾斜，松手甩出回摆 ----------
    // 原生 range 是唯一的数值来源（键盘、触屏与表单都走它）；脚本只把比值写进
    // --sky-lq-ratio / --sky-lq-pct，用 --sky-lq-tilt 表达前缘倾斜。滞后、过冲与
    // 回摆全部留在 CSS：拖动中填充走短过渡落在把手后面，松手切回带过冲的长曲线，
    // 并按松手速度挂一次晃动动画（--sky-lq-splash 决定幅度与方向）。
    function initLiquidSliders() {
        var els = document.querySelectorAll<HTMLElement>('[data-liquid-slider]');
        if (!els.length) return;
        els.forEach(function (el) {
            if (el.dataset.lqBound === '1') return;
            el.dataset.lqBound = '1';
            // const 保留判空窄化：paint / 回摆 / 指针回调仍读同一组元素。
            const range = el.querySelector<HTMLInputElement>('.sky-lq-range');
            if (!range) return;
            const fill = el.querySelector<HTMLElement>('.sky-lq-fill');
            var hidden = el.querySelector<HTMLInputElement>('input[type="hidden"]');
            var out = el.querySelector<HTMLElement>('.sky-lq-value');
            var dragging = false;
            var lastX = 0;
            var lastT = 0;
            var velocity = 0;
            var dir = 1;
            var ratio = 0;
            var paint = function () {
                var min = parseFloat(range.min || '0');
                var max = parseFloat(range.max || '100');
                var span = max - min || 1;
                ratio = (parseFloat(range.value) - min) / span;
                if (ratio < 0) ratio = 0;
                if (ratio > 1) ratio = 1;
                el.style.setProperty('--sky-lq-pct', (ratio * 100).toFixed(2) + '%');
                el.style.setProperty('--sky-lq-ratio', ratio.toFixed(4));
                if (hidden) hidden.value = range.value;
                if (out) out.textContent = range.value;
            };
            var setTilt = function (deg: number) {
                el.style.setProperty('--sky-lq-tilt', deg.toFixed(1) + 'deg');
            };
            var onMove = function (e: PointerEvent) {
                if (!dragging) return;
                var now = Date.now();
                // 同毫秒内的连续事件按 1ms 计，避免整帧位移被丢掉。
                var dt = Math.max(1, now - lastT);
                var dx = e.clientX - lastX;
                if (dx !== 0) dir = dx > 0 ? 1 : -1;
                // 速度做低通：抖动不会直接变成前缘角度。
                velocity = velocity * 0.6 + (dx / dt) * 0.4;
                lastX = e.clientX;
                lastT = now;
                setTilt(Math.max(-9, Math.min(9, velocity * 6)));
            };
            var endDrag = function () {
                if (!dragging) return;
                dragging = false;
                // 只在拖动期间占用 window 上的指针监听，松手即摘。
                window.removeEventListener('pointermove', onMove);
                window.removeEventListener('pointerup', endDrag);
                window.removeEventListener('pointercancel', endDrag);
                var speed = Math.abs(velocity);
                velocity = 0;
                // 恢复过渡：先去掉拖动类，CSS 的过冲曲线从这里重新生效。
                el.classList.remove('is-dragging');
                if (fill && speed >= 0.04) {
                    // 液体整体朝松手方向晃一下：幅度按松手速度取，方向即运动方向。
                    var splash = Math.max(3, Math.min(10, speed * 18)) * dir;
                    el.style.setProperty('--sky-lq-splash', splash.toFixed(1) + 'px');
                    el.classList.remove('is-splash');
                    // 强制回流再挂类：连续拖动时每次松手都会重新起播。
                    void fill.offsetWidth;
                    el.classList.add('is-splash');
                }
                // 前缘回正同样交给过渡曲线，松手后带一点回摆。
                setTilt(0);
            };
            range.addEventListener('pointerdown', function (e: PointerEvent) {
                dragging = true;
                lastX = e.clientX;
                lastT = Date.now();
                velocity = 0;
                el.classList.add('is-dragging');
                window.addEventListener('pointermove', onMove);
                window.addEventListener('pointerup', endDrag);
                window.addEventListener('pointercancel', endDrag);
            });
            if (fill) {
                // 晃动结束摘掉类，之后键盘改值仍走宽度过渡（否则动画会盖住过渡）。
                fill.addEventListener('animationend', function () {
                    el.classList.remove('is-splash');
                });
            }
            range.addEventListener('blur', endDrag);
            range.addEventListener('input', paint);
            paint();
        });
    }
