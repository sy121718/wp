    // ---------- 币种兑换：点击互换上下两块，箭头弹簧转半圈 ----------
    function initCurrencySwaps() {
        var els = document.querySelectorAll<HTMLElement>('[data-currency-swap]');
        if (!els.length) return;
        els.forEach(function (el) {
            if (el.dataset.csBound === '1') return;
            el.dataset.csBound = '1';
            // const 保留判空窄化：pick/put/click 闭包仍读同一组元素。
            const from = el.querySelector<HTMLElement>('.sky-cs-from');
            const to = el.querySelector<HTMLElement>('.sky-cs-to');
            const btn = el.querySelector<HTMLElement>('.sky-cs-swap');
            if (!from || !to || !btn) return;
            var pick = function (block: HTMLElement) {
                var amt = block.querySelector('.sky-cs-amt');
                var cur = block.querySelector('.sky-cs-cur');
                var lab = block.querySelector('.sky-cs-label');
                return {
                    amount: amt ? (amt.textContent || '') : '',
                    currency: cur ? (cur.textContent || '') : '',
                    label: lab ? (lab.textContent || '') : ''
                };
            };
            var put = function (block: HTMLElement, data: { amount: string; currency: string; label: string }) {
                var amt = block.querySelector('.sky-cs-amt');
                var cur = block.querySelector('.sky-cs-cur');
                var lab = block.querySelector('.sky-cs-label');
                if (amt) amt.textContent = data.amount;
                if (cur) cur.textContent = data.currency;
                if (lab) lab.textContent = data.label;
            };
            btn.addEventListener('click', function () {
                var a = pick(from);
                var b = pick(to);
                put(from, b);
                put(to, a);
                el.classList.add('is-swapping');
                window.setTimeout(function () { el.classList.remove('is-swapping'); }, 420);
                el.dispatchEvent(new CustomEvent('sky:currencyswap', {
                    bubbles: true, detail: { from: b.currency, to: a.currency, amount: b.amount }
                }));
            });
        });
    }
