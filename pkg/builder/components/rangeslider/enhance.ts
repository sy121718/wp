    // ---------- 区间滑块：两端互相夹紧，气泡跟随并更新隐藏 input ----------
    function initRangeSliders() {
        var els = document.querySelectorAll<HTMLElement>('[data-range-slider]');
        if (!els.length) return;
        els.forEach(function (el) {
            if (el.dataset.rangeBound === '1') return;
            el.dataset.rangeBound = '1';
            // const 保留判空窄化：paint 闭包与事件回调仍读同一组元素。
            const low = el.querySelector<HTMLInputElement>('.sky-range-low');
            const high = el.querySelector<HTMLInputElement>('.sky-range-high');
            const bubbleLow = el.querySelector<HTMLElement>('.sky-range-bubble-low');
            const bubbleHigh = el.querySelector<HTMLElement>('.sky-range-bubble-high');
            var hidden = el.querySelectorAll<HTMLInputElement>('input[type="hidden"]');
            if (!low || !high) return;
            var min = parseInt(el.dataset.min || '0', 10);
            var max = parseInt(el.dataset.max || '100', 10);
            var prefix = el.dataset.prefix || '';
            var span = max - min || 1;
            var paint = function () {
                var lv = parseInt(low.value, 10);
                var hv = parseInt(high.value, 10);
                var lp = ((lv - min) * 100) / span;
                var hp = ((hv - min) * 100) / span;
                el.style.setProperty('--sky-range-low', lp + '%');
                el.style.setProperty('--sky-range-high', hp + '%');
                if (bubbleLow) { bubbleLow.textContent = prefix + lv; bubbleLow.style.left = lp + '%'; }
                if (bubbleHigh) { bubbleHigh.textContent = prefix + hv; bubbleHigh.style.left = hp + '%'; }
                if (hidden[0]) hidden[0].value = String(lv);
                if (hidden[1]) hidden[1].value = String(hv);
            };
            low.addEventListener('input', function () {
                // 下限不得越过上限。
                if (parseInt(low.value, 10) > parseInt(high.value, 10)) low.value = high.value;
                paint();
            });
            high.addEventListener('input', function () {
                if (parseInt(high.value, 10) < parseInt(low.value, 10)) high.value = low.value;
                paint();
            });
            paint();
        });
    }
