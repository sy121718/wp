    // ---------- 液体滑块：拖动时关过渡跟手，松手后用弹性曲线回摆 ----------
    function initLiquidSliders() {
        var els = document.querySelectorAll<HTMLElement>('[data-liquid-slider]');
        if (!els.length) return;
        els.forEach(function (el) {
            if (el.dataset.lqBound === '1') return;
            el.dataset.lqBound = '1';
            const range = el.querySelector<HTMLInputElement>('.sky-lq-range');
            if (!range) return;
            var hidden = el.querySelector<HTMLInputElement>('input[type="hidden"]');
            var out = el.querySelector<HTMLElement>('.sky-lq-value');
            var paint = function () {
                var min = parseFloat(range.min || '0');
                var max = parseFloat(range.max || '100');
                var span = max - min || 1;
                var pct = ((parseFloat(range.value) - min) * 100) / span;
                el.style.setProperty('--sky-lq-pct', pct + '%');
                if (hidden) hidden.value = range.value;
                if (out) out.textContent = range.value;
            };
            // 拖动中去掉过渡：把手即时跟手；松手恢复过渡，填充滞后追赶形成回摆。
            range.addEventListener('pointerdown', function () { el.classList.add('is-dragging'); });
            var end = function () { el.classList.remove('is-dragging'); };
            range.addEventListener('pointerup', end);
            range.addEventListener('pointercancel', end);
            range.addEventListener('input', paint);
            paint();
        });
    }
