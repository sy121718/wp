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
                    mainImg.src = src;
                    if (alt) mainImg.alt = alt;
                }
                if (lbImg) {
                    lbImg.src = src;
                    if (alt) lbImg.alt = alt;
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
                wallItems.forEach(function (card) {
                    card.addEventListener('click', function () {
                        if (lbImg && card.dataset.pgWallOpen) {
                            lbImg.src = card.dataset.pgWallOpen;
                            if (card.dataset.pgAlt) lbImg.alt = card.dataset.pgAlt;
                        }
                        if (typeof dialog!.showModal === 'function') dialog!.showModal();
                    });
                });
            }

            if (!mainImg) return;

            if (stage && stage.dataset.pgZoom === '1') {
                stage.addEventListener('mousemove', function (e: MouseEvent) {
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

            if (dialog) {
                var openBtn = host.querySelector<HTMLElement>('[data-pg-open]');
                var closeBtn = host.querySelector<HTMLElement>('[data-pg-close]');
                if (openBtn) {
                    openBtn.addEventListener('click', function () {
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

            // 监听同页规格选择器发出的 sky:variant-change，实时切图
            document.addEventListener('sky:variant-change', function (e: Event) {
                var ce = e as CustomEvent<{ image?: string }>;
                if (ce.detail && ce.detail.image) {
                    setImage(ce.detail.image, mainImg!.alt);
                }
            });
        });
    }
