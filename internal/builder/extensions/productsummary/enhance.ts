    // ---------- 商品摘要区：响应规格切换更新价格/SKU + 分享链接复制 ----------
    function initProductSummaries() {
        var hosts = document.querySelectorAll<HTMLElement>('[data-product-summary]');
        hosts.forEach(function (host) {
            if (host.dataset.psBound === '1') return;
            host.dataset.psBound = '1';

            var priceEl = host.querySelector<HTMLElement>('[data-ps-price]');
            var compareEl = host.querySelector<HTMLElement>('[data-ps-compare]');
            var skuEl = host.querySelector<HTMLElement>('[data-ps-sku]');
            var origPrice = priceEl ? priceEl.textContent || '' : '';
            var origCompare = compareEl ? compareEl.textContent || '' : '';
            var origSku = skuEl ? skuEl.textContent || '' : '';

            document.addEventListener('sky:variant-change', function (e: Event) {
                var ce = e as CustomEvent<{ price?: string; comparePrice?: string; sku?: string }>;
                var d = ce.detail;
                if (!d) return;
                if (priceEl && d.price) priceEl.textContent = d.price;
                else if (priceEl && !d.price) priceEl.textContent = origPrice;
                if (compareEl) {
                    if (d.comparePrice) {
                        compareEl.textContent = d.comparePrice;
                        compareEl.hidden = false;
                    } else if (d.price) {
                        compareEl.hidden = true;
                    } else {
                        compareEl.textContent = origCompare;
                        compareEl.hidden = origCompare === '';
                    }
                }
                if (skuEl) skuEl.textContent = d.sku || origSku;
            });

            var shareBtn = host.querySelector<HTMLButtonElement>('[data-ps-share]');
            if (shareBtn) {
                var origLabel = shareBtn.textContent || '';
                shareBtn.addEventListener('click', function () {
                    var copied = shareBtn!.dataset.copied || 'Copied';
                    if (navigator.clipboard && navigator.clipboard.writeText) {
                        navigator.clipboard.writeText(window.location.href).then(function () {
                            shareBtn!.textContent = copied;
                            window.setTimeout(function () { shareBtn!.textContent = origLabel; }, 1800);
                        }).catch(function () {
                            shareBtn!.textContent = copied;
                        });
                    }
                });
            }
        });
    }
