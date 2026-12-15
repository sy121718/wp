    // ---------- 加购组件步进器与立即购买 ----------
    function initAddToCartSteppers() {
        var steppers = document.querySelectorAll<HTMLElement>('[data-atc-stepper]');
        steppers.forEach(function (box) {
            if (box.dataset.atcBound === '1') return;
            box.dataset.atcBound = '1';
            var input = box.querySelector<HTMLInputElement>('input[name="quantity"]');
            if (!input) return;
            box.addEventListener('click', function (e: Event) {
                var target = e.target as HTMLElement | null;
                var btn = target && target.closest ? target.closest<HTMLElement>('[data-atc-dec], [data-atc-inc]') : null;
                if (!btn) return;
                var cur = parseInt(input!.value || '1', 10);
                if (!isFinite(cur) || cur < 1) cur = 1;
                if (btn.hasAttribute('data-atc-dec')) {
                    cur = Math.max(1, cur - 1);
                } else {
                    var maxQty = parseInt(input!.max || '', 10);
                    cur = cur + 1;
                    if (isFinite(maxQty) && maxQty > 0) cur = Math.min(maxQty, cur);
                }
                input!.value = String(cur);
                input!.dispatchEvent(new Event('change', { bubbles: true }));
            });
        });

        var buyBtns = document.querySelectorAll<HTMLAnchorElement>('[data-atc-buy-now]');
        buyBtns.forEach(function (link) {
            if (link.dataset.atcBuyBound === '1') return;
            link.dataset.atcBuyBound = '1';
            link.addEventListener('click', function () {
                var host = link.closest<HTMLElement>('[data-add-to-cart]');
                if (!host) return;
                var variantEl = host.querySelector<HTMLInputElement | HTMLSelectElement>('[name="variantId"]');
                var qtyEl = host.querySelector<HTMLInputElement>('[name="quantity"]');
                var base = link.getAttribute('href') || '/checkout';
                try {
                    var u = new URL(base, window.location.origin);
                    if (variantEl && variantEl.value) u.searchParams.set('variantId', variantEl.value);
                    if (qtyEl && qtyEl.value) u.searchParams.set('qty', qtyEl.value);
                    link.href = u.pathname + u.search + u.hash;
                } catch (_err) {
                    // 无效相对地址保持原 href
                }
            });
        });
    }
