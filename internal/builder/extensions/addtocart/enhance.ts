// 选项读取期间不沿用上个规格的选择，写按钮在新 HTML 事实到达后才启用。
document.addEventListener('click', function(event) {
    const target = event.target;
    if (!(target instanceof Element)) return;
    const button = target.closest<HTMLButtonElement>('[data-purchase-refresh]');
    const form = button?.form;
    if (!form) return;
    form.querySelector('[data-purchase-options]')?.replaceChildren();
    form.querySelectorAll<HTMLButtonElement>('[data-cart-submit]').forEach(submit => { submit.disabled = true; });
}, true);
// 规格变化只触发声明的共享 HTML 读取，不在浏览器计算购买规则。
document.addEventListener('change', function(event) {
    var field = event.target;
    if (!(field instanceof HTMLSelectElement) || field.name !== 'variantId') return;
    field.form?.querySelector<HTMLButtonElement>('[data-purchase-refresh]')?.click();
});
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
            link.addEventListener('click', function (e: MouseEvent) {
                if (e.defaultPrevented || e.button > 0 || e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return;
                e.preventDefault();
                if (link.dataset.atcBuying === '1') return;
                var host = link.closest<HTMLElement>('[data-add-to-cart]');
                if (!host) return;
                var form = host.querySelector<HTMLFormElement>('form[data-cart-operation="add"]');
                var variantEl = host.querySelector<HTMLInputElement | HTMLSelectElement>('[name="variantId"]');
                var statusBox = host.querySelector<HTMLElement>('[data-write-status]');
                var showErr = function (msg: string) {
                    if (statusBox) {
                        statusBox.textContent = msg;
                        statusBox.hidden = false;
                    }
                };
                if (variantEl && !variantEl.value) {
                    variantEl.focus();
                    if (form && typeof form.reportValidity === 'function') form.reportValidity();
                    return;
                }
                var dest = '';
                try {
                    var targetURL = new URL(link.getAttribute('href') || '/checkout', window.location.origin);
                    if (targetURL.origin !== window.location.origin) return;
                    dest = targetURL.pathname + targetURL.search + targetURL.hash;
                } catch (_err) {
                    return;
                }
                var win = window as unknown as { WPSiteSession?: { csrfToken?: string } };
                var csrf = win.WPSiteSession && win.WPSiteSession.csrfToken ? win.WPSiteSession.csrfToken : '';
                if (!csrf) {
                    showErr(link.dataset.sessionError || '访客会话未就绪，请刷新页面后重试。');
                    return;
                }

                if (!form || !form.reportValidity()) return;
                var body = new URLSearchParams();
                new FormData(form).forEach(function(value, key) { if (typeof value === 'string') body.append(key, value); });
                link.dataset.atcBuying = '1';
                link.setAttribute('aria-busy', 'true');
                if (statusBox) {
                    statusBox.textContent = '';
                    statusBox.hidden = true;
                }
                fetch('/api/site/cart/add', {
                    method: 'POST',
                    credentials: 'same-origin',
                    headers: {
                        'Content-Type': 'application/x-www-form-urlencoded;charset=UTF-8',
                        'X-CSRF-Token': csrf
                    },
                    body: body.toString()
                }).then(function (res) {
                    var rotated = res.headers.get('X-CSRF-Token');
                    if (rotated && win.WPSiteSession) {
                        win.WPSiteSession.csrfToken = rotated;
                    }
                    if (res.ok) {
                        window.location.assign(dest);
                        return;
                    }
                    return res.json().catch(function () { return null; }).then(function (payload) {
                        var msg = payload && typeof payload.message === 'string' && payload.message
                            ? payload.message
                            : (link.dataset.cartError || '加入购物车失败，请重试。');
                        showErr(msg);
                        delete link.dataset.atcBuying;
                        link.removeAttribute('aria-busy');
                    });
                }).catch(function () {
                    showErr(link.dataset.networkError || '网络异常，请稍后重试。');
                    delete link.dataset.atcBuying;
                    link.removeAttribute('aria-busy');
                });
            });
        });
    }
