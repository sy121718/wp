    // ---------- 数字步进器：加减夹紧范围，数值弹动反馈 ----------
    function initNumberSteppers() {
        var els = document.querySelectorAll<HTMLElement>('[data-number-stepper]');
        if (!els.length) return;
        els.forEach(function (el) {
            if (el.dataset.numBound === '1') return;
            el.dataset.numBound = '1';
            // const 保留判空窄化：render/change 闭包仍读同一个 out。
            const out = el.querySelector<HTMLElement>('.sky-numstep-value');
            var input = el.querySelector<HTMLInputElement>('input[type="hidden"]');
            if (!out) return;
            var min = parseInt(el.dataset.min || '0', 10);
            var max = parseInt(el.dataset.max || '99', 10);
            var step = parseInt(el.dataset.step || '1', 10);
            var value = parseInt(el.dataset.value || '0', 10);
            var render = function (bump: boolean) {
                out.textContent = String(value);
                if (input) input.value = String(value);
                el.dataset.value = String(value);
                if (!bump) return;
                out.classList.remove('is-bump');
                // 强制回流再加重启动画，连续点击才会每次都弹。
                void out.offsetWidth;
                out.classList.add('is-bump');
            };
            var change = function (delta: number) {
                var next = value + delta;
                if (next < min || next > max) return;
                value = next;
                render(true);
                el.dispatchEvent(new CustomEvent('sky:numberchange', { bubbles: true, detail: { value: value } }));
            };
            var inc = el.querySelector<HTMLElement>('.sky-numstep-inc');
            var dec = el.querySelector<HTMLElement>('.sky-numstep-dec');
            if (inc) inc.addEventListener('click', function () { change(step); });
            if (dec) dec.addEventListener('click', function () { change(-step); });
        });
    }
