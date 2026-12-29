    // ---------- 商城多维筛选目录：多面筛选、已选条件清除条、排序与视图切换 ----------
    function initCatalogExplorers() {
        var hosts = document.querySelectorAll<HTMLElement>('[data-catalog-explorer]');
        hosts.forEach(function (host) {
            if (host.dataset.ceBound === '1') return;
            host.dataset.ceBound = '1';

            var grid = host.querySelector<HTMLElement>('[data-ce-grid]');
            var cards = [].slice.call(host.querySelectorAll<HTMLElement>('[data-ce-item]')) as HTMLElement[];
            var checks = [].slice.call(host.querySelectorAll<HTMLInputElement>('[data-ce-filter]')) as HTMLInputElement[];
            var minInput = host.querySelector<HTMLInputElement>('[data-ce-min]');
            var maxInput = host.querySelector<HTMLInputElement>('[data-ce-max]');
            var saleCheck = host.querySelector<HTMLInputElement>('[data-ce-sale]');
            var sortSelect = host.querySelector<HTMLSelectElement>('[data-ce-sort]');
            var viewBtns = [].slice.call(host.querySelectorAll<HTMLButtonElement>('[data-ce-view]')) as HTMLButtonElement[];
            var activeBar = host.querySelector<HTMLElement>('[data-ce-active-bar]');
            var countEl = host.querySelector<HTMLElement>('[data-ce-count]');
            var emptyEl = host.querySelector<HTMLElement>('[data-ce-empty]');
            var openBtn = host.querySelector<HTMLButtonElement>('[data-ce-drawer-open]');
            var closeBtn = host.querySelector<HTMLButtonElement>('[data-ce-drawer-close]');

            cards.forEach(function (c, i) { c.dataset.ceOrig = String(i); });

            function applyAll() {
                var cats: string[] = [];
                var brands: string[] = [];
                var chips: Array<{ label: string; clear: () => void }> = [];

                checks.forEach(function (cb) {
                    if (!cb.checked) return;
                    var kind = cb.dataset.ceFilter || '';
                    if (kind === 'cat') cats.push(cb.value);
                    else if (kind === 'brand') brands.push(cb.value);
                    chips.push({
                        label: cb.dataset.ceLabel || cb.value,
                        clear: function () { cb.checked = false; }
                    });
                });

                var minV = minInput && minInput.value !== '' ? parseFloat(minInput.value) : NaN;
                var maxV = maxInput && maxInput.value !== '' ? parseFloat(maxInput.value) : NaN;
                if (!isNaN(minV)) {
                    chips.push({ label: '>= ' + minV, clear: function () { if (minInput) minInput.value = ''; } });
                }
                if (!isNaN(maxV)) {
                    chips.push({ label: '<= ' + maxV, clear: function () { if (maxInput) maxInput.value = ''; } });
                }
                var onlySale = !!(saleCheck && saleCheck.checked);
                if (onlySale) {
                    chips.push({ label: (saleCheck && saleCheck.dataset.ceLabel) || 'Sale', clear: function () { if (saleCheck) saleCheck.checked = false; } });
                }

                var visible = 0;
                cards.forEach(function (card) {
                    var cCat = card.dataset.cat || '';
                    var cBrand = card.dataset.brand || '';
                    var cPrice = parseFloat(card.dataset.price || '0') || 0;
                    var cSale = card.dataset.sale === '1';

                    var ok = true;
                    if (cats.length && cats.indexOf(cCat) < 0) ok = false;
                    if (ok && brands.length && brands.indexOf(cBrand) < 0) ok = false;
                    if (ok && !isNaN(minV) && cPrice < minV) ok = false;
                    if (ok && !isNaN(maxV) && cPrice > maxV) ok = false;
                    if (ok && onlySale && !cSale) ok = false;

                    card.hidden = !ok;
                    if (ok) visible++;
                });

                if (countEl) countEl.textContent = String(visible);
                if (emptyEl) emptyEl.hidden = visible > 0;

                if (activeBar) {
                    activeBar.textContent = '';
                    activeBar.hidden = chips.length === 0;
                    chips.forEach(function (ch) {
                        var btn = document.createElement('button');
                        btn.type = 'button';
                        btn.className = 'sky-ce-chip btn btn-secondary btn-sm';
                        btn.textContent = ch.label + ' ×';
                        btn.addEventListener('click', function () { ch.clear(); applyAll(); });
                        activeBar!.appendChild(btn);
                    });
                    if (chips.length > 0) {
                        var clr = document.createElement('button');
                        clr.type = 'button';
                        clr.className = 'sky-ce-chip btn btn-secondary btn-sm';
                        clr.textContent = host.dataset.ceClearText || 'Clear';
                        clr.addEventListener('click', function () {
                            chips.forEach(function (c) { c.clear(); });
                            applyAll();
                        });
                        activeBar.appendChild(clr);
                    }
                }
            }

            checks.forEach(function (cb) { cb.addEventListener('change', applyAll); });
            if (minInput) minInput.addEventListener('input', applyAll);
            if (maxInput) maxInput.addEventListener('input', applyAll);
            if (saleCheck) saleCheck.addEventListener('change', applyAll);

            if (sortSelect && grid) {
                sortSelect.addEventListener('change', function () {
                    var mode = sortSelect!.value;
                    var sorted = cards.slice().sort(function (a, b) {
                        if (mode === 'price-asc') return (parseFloat(a.dataset.price || '0') || 0) - (parseFloat(b.dataset.price || '0') || 0);
                        if (mode === 'price-desc') return (parseFloat(b.dataset.price || '0') || 0) - (parseFloat(a.dataset.price || '0') || 0);
                        return (parseInt(a.dataset.ceOrig || '0', 10) || 0) - (parseInt(b.dataset.ceOrig || '0', 10) || 0);
                    });
                    sorted.forEach(function (el) { grid!.appendChild(el); });
                });
            }

            // 只在当前断点可用的布局中选择。缩窄时临时降列，放宽时恢复访客选择。
            const mobile = window.matchMedia('(max-width: 767px)');
            const compact = window.matchMedia('(max-width: 1024px)');
            const controls = host.querySelector<HTMLElement>('.sky-ce-cols');
            let preferred = host.dataset.ceCols || '3';
            const syncColumns = () => {
                const allowed = compact.matches ? ['1','2','list'] : ['2','3','4','list'];
                const selected = allowed.includes(preferred) ? preferred : mobile.matches ? '1' : '2';
                host.classList.remove('cols-1', 'cols-2', 'cols-3', 'cols-4', 'cols-list');
                host.classList.add('cols-' + selected);
                viewBtns.forEach(btn => {
                    const choice = btn.dataset.ceView || '';
                    btn.hidden = !allowed.includes(choice);
                    btn.classList.toggle('is-active',choice===selected);
                    btn.setAttribute('aria-pressed',String(choice===selected));
                });
                if (controls) controls.hidden = false;
            };
            viewBtns.forEach(btn => btn.addEventListener('click', () => {
                if (btn.hidden) return;
                preferred = btn.dataset.ceView || preferred;
                syncColumns();
            }));
            const events = new AbortController();
            const options = { signal: events.signal };
            mobile.addEventListener('change',syncColumns,options);
            compact.addEventListener('change',syncColumns,options);
            host.addEventListener('wb:node-dispose', () => events.abort(),options);
            syncColumns();

            var drawer = host.querySelector<HTMLElement>('[data-ce-panel]');
            var setDrawerOpen = function (open: boolean) {
                host.classList.toggle('is-drawer-open', open);
                if (openBtn) openBtn.setAttribute('aria-expanded', open ? 'true' : 'false');
            };
            if (openBtn) {
                openBtn.setAttribute('aria-expanded', host.classList.contains('is-drawer-open') ? 'true' : 'false');
                openBtn.addEventListener('click', function () {
                    setDrawerOpen(!host.classList.contains('is-drawer-open'));
                });
            }
            if (closeBtn) closeBtn.addEventListener('click', function () { setDrawerOpen(false); });
            document.addEventListener('keydown', function (e: KeyboardEvent) {
                if (e.key === 'Escape' && host.classList.contains('is-drawer-open')) {
                    setDrawerOpen(false);
                    if (openBtn) openBtn.focus();
                }
            }, options);
            document.addEventListener('click', function (e: MouseEvent) {
                if (!host.classList.contains('is-drawer-open')) return;
                var target = e.target as Node | null;
                if (!target) return;
                if (drawer && drawer.contains(target)) return;
                if (controls && controls.contains(target)) return;
                if (openBtn && openBtn.contains(target)) return;
                setDrawerOpen(false);
            }, options);
        });
    }
