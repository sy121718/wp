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
                var qtyEl = host.querySelector<HTMLInputElement>('[name="quantity"]');
                var projectEl = host.querySelector<HTMLInputElement>('[name="projectId"]');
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
                    showErr(document.documentElement.lang.indexOf('zh') === 0 ? '访客会话未就绪，请刷新页面后重试。' : 'Session not ready. Please refresh and try again.');
                    return;
                }
                var projectId = (projectEl && projectEl.value) || host.getAttribute('data-project-id') || '';
                var variantId = variantEl ? variantEl.value : '';
                var quantity = qtyEl && qtyEl.value ? qtyEl.value : '1';
                var body = new URLSearchParams({ projectId: projectId, variantId: variantId, quantity: quantity });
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
                            : (document.documentElement.lang.indexOf('zh') === 0 ? '加入购物车失败，请重试。' : 'Failed to add to cart. Please try again.');
                        showErr(msg);
                        delete link.dataset.atcBuying;
                        link.removeAttribute('aria-busy');
                    });
                }).catch(function () {
                    showErr(document.documentElement.lang.indexOf('zh') === 0 ? '网络异常，请稍后重试。' : 'Network error. Please try again.');
                    delete link.dataset.atcBuying;
                    link.removeAttribute('aria-busy');
                });
            });
        });
    }
