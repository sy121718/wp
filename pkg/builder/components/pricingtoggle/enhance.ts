    // ---------- 价格切换：切换周期时所有套餐卡（或单值价格）同步切换 ----------
    function initPricingToggles() {
        var els = document.querySelectorAll<HTMLElement>('[data-pricing-toggle]');
        if (!els.length) return;
        els.forEach(function (el) {
            if (el.dataset.ptBound === '1') return;
            el.dataset.ptBound = '1';
            var amounts = el.querySelectorAll<HTMLElement>('.sky-pt-amount');
            var periods = el.querySelectorAll<HTMLElement>('.sky-pt-period');
            var prefix = el.dataset.prefix || '';
            var suffix = el.dataset.suffix || '';
            var btns = el.querySelectorAll<HTMLElement>('.sky-pt-btn');
            const switchRaw = el.querySelector<HTMLElement>('.sky-pt-switch');
            function syncThumb(): void {
                if (!switchRaw) return;
                var active = switchRaw.querySelector<HTMLElement>('.sky-pt-btn.is-active');
                if (!active || active.offsetWidth === 0) return;
                switchRaw.style.setProperty('--pt-x', active.offsetLeft + 'px');
                switchRaw.style.setProperty('--pt-w', active.offsetWidth + 'px');
                switchRaw.setAttribute('data-thumb-ready', '1');
            }
            syncThumb();
            if (switchRaw && typeof ResizeObserver === 'function') {
                var ro = new ResizeObserver(function () { syncThumb(); });
                ro.observe(switchRaw);
            }
            function applyPeriod(period: string, fromSync: boolean): void {
                var isYearly = period === 'yearly';
                el.dataset.syncIndex = isYearly ? '1' : '0';
                el.classList.toggle('is-yearly', isYearly);
                btns.forEach(function (b) {
                    var on = (b.dataset.period || 'monthly') === (isYearly ? 'yearly' : 'monthly');
                    b.classList.toggle('is-active', on);
                    b.setAttribute('aria-pressed', on ? 'true' : 'false');
                });
                syncThumb();
                amounts.forEach(function (amount) {
                    var hasOwn = amount.dataset.monthly !== undefined || amount.dataset.yearly !== undefined;
                    if (hasOwn) {
                        amount.textContent = isYearly ? (amount.dataset.yearly || '0') : (amount.dataset.monthly || '0');
                    } else {
                        var target = isYearly ? (el.dataset.yearly || '0') : (el.dataset.monthly || '0');
                        amount.textContent = prefix + target + suffix;
                    }
                    amount.classList.remove('is-bump');
                    void amount.offsetWidth;
                    amount.classList.add('is-bump');
                });
                periods.forEach(function (per) {
                    per.textContent = isYearly ? (per.dataset.yearlyText || '') : (per.dataset.monthlyText || '');
                });
                el.dispatchEvent(new CustomEvent('sky:periodchange', { bubbles: true, detail: { period: isYearly ? 'yearly' : 'monthly' } }));
                if (!fromSync && el.hasAttribute('data-sync-group') && el.getAttribute('data-sync-role') !== 'target') {
                    el.dispatchEvent(new CustomEvent('sky:sync-change', { bubbles: true, detail: { index: isYearly ? 1 : 0 } }));
                }
            }
            el.addEventListener('sky:sync-set', function (ev: Event) {
                var detail = (ev as CustomEvent<{ index?: number }>).detail;
                if (!detail || typeof detail.index !== 'number') return;
                applyPeriod(detail.index >= 1 ? 'yearly' : 'monthly', true);
            });
            btns.forEach(function (btn) {
                btn.addEventListener('click', function () {
                    applyPeriod(btn.dataset.period || 'monthly', false);
                });
            });
        });
    }
