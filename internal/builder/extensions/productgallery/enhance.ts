    // ---------- 商品画廊：缩略图切换、悬停放大、灯箱与规格切图联动 ----------
    function initProductGalleries() {
        var hosts = document.querySelectorAll<HTMLElement>('[data-product-gallery]');
        hosts.forEach(function (host) {
            if (host.dataset.pgBound === '1') return;
            host.dataset.pgBound = '1';
            var mainImg = host.querySelector<HTMLImageElement>('[data-pg-main]');
            var lbImg = host.querySelector<HTMLImageElement>('[data-pg-lb-img]');
            var thumbs = [].slice.call(host.querySelectorAll<HTMLButtonElement>('[data-pg-thumb]')) as HTMLButtonElement[];
            var stage = host.querySelector<HTMLElement>('.sky-pg-stage');
            var dialog = host.querySelector<HTMLDialogElement>('[data-pg-dialog]');

            function setImage(src: string, alt: string) {
                if (!src) return;
                if (mainImg) {
                    var thumb = thumbs.find(function (btn) { return btn.dataset.pgSrc === src; });
                    var picture = mainImg.closest('picture');
                    var source = thumb?.querySelector('source');
                    var candidates = thumb?.querySelector('img')?.srcset;
                    picture?.querySelector('source')?.remove();
                    if (source) picture?.insertBefore(source.cloneNode(true), mainImg);
                    if (candidates) {
                        mainImg.sizes = '(max-width: 767px) 100vw, 50vw';
                        mainImg.srcset = candidates;
                    } else {
                        mainImg.removeAttribute('srcset');
                    }
                    mainImg.src = src;
                    if (alt) mainImg.alt = alt;
                    if (lbImg && dialog?.open) {
                        lbImg.src = src;
                        lbImg.alt = mainImg.alt;
                    }
                }
                thumbs.forEach(function (btn) {
                    var on = (btn.dataset.pgSrc || '') === src;
                    btn.classList.toggle('is-active', on);
                    btn.setAttribute('aria-selected', on ? 'true' : 'false');
                });
            }

            thumbs.forEach(function (btn, idx) {
                btn.addEventListener('click', function () {
                    setImage(btn.dataset.pgSrc || '', btn.dataset.pgAlt || '');
                });
                btn.addEventListener('keydown', function (e: KeyboardEvent) {
                    var next = -1;
                    if (e.key === 'ArrowRight' || e.key === 'ArrowDown') next = (idx + 1) % thumbs.length;
                    else if (e.key === 'ArrowLeft' || e.key === 'ArrowUp') next = (idx - 1 + thumbs.length) % thumbs.length;
                    if (next >= 0 && thumbs[next]) {
                        e.preventDefault();
                        thumbs[next].focus();
                        setImage(thumbs[next].dataset.pgSrc || '', thumbs[next].dataset.pgAlt || '');
                    }
                });
            });

            var wallItems = [].slice.call(host.querySelectorAll<HTMLElement>('[data-pg-wall-open]')) as HTMLElement[];
            if (dialog && wallItems.length) {
                var openWallItem = function (card: HTMLElement) {
                    if (lbImg && card.dataset.pgWallOpen) {
                        lbImg.src = card.dataset.pgWallOpen;
                        if (card.dataset.pgAlt) lbImg.alt = card.dataset.pgAlt;
                    }
                    if (typeof dialog!.showModal === 'function') dialog!.showModal();
                };
                wallItems.forEach(function (card) {
                    card.addEventListener('click', function () { openWallItem(card); });
                    card.addEventListener('keydown', function (e: KeyboardEvent) {
                        if (e.key === 'Enter' || e.key === ' ') {
                            e.preventDefault();
                            openWallItem(card);
                        }
                    });
                });
            }

            // 灯箱关闭绑定放在 mainImg 判空之前，避免图墙模式下灯箱无法关闭。
            if (dialog) {
                var openBtn = host.querySelector<HTMLElement>('[data-pg-open]');
                var closeBtn = host.querySelector<HTMLElement>('[data-pg-close]');
                if (openBtn) {
                    openBtn.addEventListener('click', function () {
                        if (lbImg && mainImg) {
                            lbImg.src = mainImg.src;
                            lbImg.alt = mainImg.alt;
                        }
                        if (typeof dialog!.showModal === 'function') dialog!.showModal();
                    });
                }
                if (closeBtn) {
                    closeBtn.addEventListener('click', function () {
                        dialog!.close();
                    });
                }
                dialog.addEventListener('click', function (e: MouseEvent) {
                    if (e.target === dialog) dialog!.close();
                });
            }

            if (!mainImg) return;

            if (stage && stage.dataset.pgZoom === '1') {
                stage.addEventListener('mousemove', function (e: MouseEvent) {
                    if (!stage!.classList.contains('is-zoomed')) {
                        mainImg!.closest('picture')?.querySelector('source')?.remove();
                        mainImg!.removeAttribute('srcset');
                    }
                    var rect = stage!.getBoundingClientRect();
                    if (!rect.width || !rect.height) return;
                    var x = Math.max(0, Math.min(100, ((e.clientX - rect.left) / rect.width) * 100));
                    var y = Math.max(0, Math.min(100, ((e.clientY - rect.top) / rect.height) * 100));
                    mainImg!.style.transformOrigin = x.toFixed(1) + '% ' + y.toFixed(1) + '%';
                    stage!.classList.add('is-zoomed');
                });
                stage.addEventListener('mouseleave', function () {
                    stage!.classList.remove('is-zoomed');
                    mainImg!.style.transformOrigin = '50% 50%';
                });
            }

            // 暴露给同页规格联动（由下方单例事件按 productId / 最近公共区块定向调用）
            (host as HTMLElement & { __skyPgSetImage?: (src: string, alt: string) => void }).__skyPgSetImage = function (src: string, alt: string) {
                setImage(src, alt || mainImg!.alt);
            };
        });

        if (document.documentElement.dataset.skyPgVariantBound !== '1') {
            document.documentElement.dataset.skyPgVariantBound = '1';
            document.addEventListener('sky:variant-change', function (e: Event) {
                var ce = e as CustomEvent<{ image?: string; imageAlt?: string; productId?: string }>;
                if (!ce.detail || !ce.detail.image) return;
                var srcEl = e.target instanceof Element ? e.target : null;
                var srcScope = srcEl ? srcEl.closest('.sky-cardstack-card, .sky-marquee-track, .sky-section, main') : null;
                var all = document.querySelectorAll<HTMLElement>('[data-product-gallery]');
                all.forEach(function (host) {
                    var fn = (host as HTMLElement & { __skyPgSetImage?: (src: string, alt: string) => void }).__skyPgSetImage;
                    if (!fn) return;
                    var hostPid = host.dataset.productId || '';
                    if (ce.detail.productId && hostPid && ce.detail.productId !== hostPid) return;
                    if (all.length > 1 && srcScope && (!ce.detail.productId || !hostPid)) {
                        var hostScope = host.closest('.sky-cardstack-card, .sky-marquee-track, .sky-section, main');
                        if (hostScope && hostScope !== srcScope) return;
                    }
                    fn(ce.detail.image!, ce.detail.imageAlt || '');
                });
            });
        }
    }
