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
            const sortSelect = host.querySelector<HTMLSelectElement>('[data-ce-sort]');
            var viewBtns = [].slice.call(host.querySelectorAll<HTMLButtonElement>('[data-ce-view]')) as HTMLButtonElement[];
            var activeBar = host.querySelector<HTMLElement>('[data-ce-active-bar]');
            var countEl = host.querySelector<HTMLElement>('[data-ce-count]');
            var emptyEl = host.querySelector<HTMLElement>('[data-ce-empty]');
            const search = host.querySelector<HTMLInputElement>('[data-ce-search]');
            let query = '';
            let composing = false;
            let searchTimer = 0;
            let feedback: Animation | undefined;
            const normalize = (value: string) => value.normalize('NFKC').toLowerCase();
            const filterNames = search ? new Map(checks.map(check => [(check.dataset.ceFilter || '') + '/' + check.value, check.dataset.ceLabel || ''])) : undefined;
            const searchable = search ? new Map(cards.map(card => [card, normalize([
                card.dataset.ceTitle || card.querySelector('.sky-ce-title')?.textContent || '',
                card.dataset.brand || '', card.dataset.cat || '',
                filterNames?.get('cat/' + card.dataset.cat) || '', filterNames?.get('brand/' + card.dataset.brand) || ''
            ].join(' '))])) : undefined;
            function animateResults(): void {
                const reduced = typeof skyReducedMotion === 'function' ? skyReducedMotion()?.matches : matchMedia('(prefers-reduced-motion: reduce)').matches;
                if (reduced || !grid?.animate) return;
                feedback?.cancel();
                feedback = grid.animate([{opacity: .6}, {opacity: 1}], {duration: 180, easing: 'ease-out'});
            }
            var openBtn = host.querySelector<HTMLButtonElement>('[data-ce-drawer-open]');
            var closeBtn = host.querySelector<HTMLButtonElement>('[data-ce-drawer-close]');

            cards.forEach(function (c, i) { c.dataset.ceOrig = String(i); });

            const apply = host.querySelector<HTMLButtonElement>('[data-ce-apply]');
            const badge = host.querySelector<HTMLElement>('[data-ce-filter-count]');
            const price = host.querySelector<HTMLButtonElement>('[data-ce-price-sort]');
            const fields = [...checks, minInput, maxInput, saleCheck, search].filter((v): v is HTMLInputElement => !!v);
            const mobile = window.matchMedia('(max-width: 767px)');
            let draft: {field: HTMLInputElement; checked: boolean; value: string}[] | undefined;

            // 与提交共用一次匹配。草稿只展示计数，不碰卡片、已选标签或结果总数。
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

                if (query) chips.push({label: query, clear: () => {query = ''; if (search) search.value = '';}});
                const terms = normalize(query).split(/\s+/).filter(Boolean);
                var visible = 0;
                let changed = false;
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

                    if (ok && terms.length && !terms.every(term => searchable?.get(card)?.includes(term))) ok = false;
                    if (!draft) { if (card.hidden === ok) changed = true; card.hidden = !ok; }
                    if (ok) visible++;
                });

                const count = chips.length - (Number.isFinite(minV) && Number.isFinite(maxV) ? 1 : 0);
                if (badge) badge.textContent = count ? String(count) : '';
                if (draft) {
                    if (apply) apply.textContent = apply.dataset.show!.replace('{n}', String(visible));
                    return;
                }
                if (changed) animateResults();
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

            if (search) {
                search.disabled = false;
                const wrap = host.querySelector<HTMLElement>('[data-ce-search-wrap]');
                if (wrap) wrap.hidden = false;
                const commitSearch = () => { window.clearTimeout(searchTimer); query = search.value.trim().slice(0, 120); applyAll(); };
                search.addEventListener('compositionstart', () => { composing = true; window.clearTimeout(searchTimer); });
                search.addEventListener('compositionend', () => { composing = false; commitSearch(); });
                search.addEventListener('input', event => {
                    if (composing || (event as InputEvent).isComposing) return;
                    window.clearTimeout(searchTimer);
                    searchTimer = window.setTimeout(commitSearch, 140);
                });
                search.addEventListener('search', commitSearch);
                search.addEventListener('keydown', event => {
                    if (composing || event.isComposing) return;
                    if (event.key === 'Enter') { event.preventDefault(); commitSearch(); }
                    if (event.key === 'Escape') { search.value = ''; commitSearch(); }
                });
                host.addEventListener('wb:node-dispose', () => {window.clearTimeout(searchTimer); feedback?.cancel();});
            }
            let beforeSort = sortSelect?.value;
            if (sortSelect && grid) {
                const syncPrice = () => {
                    if (!price) return;
                    const ascending = sortSelect.value === 'price-asc';
                    price.querySelector('span')!.textContent = ascending ? '↑' : sortSelect.value === 'price-desc' ? '↓' : '↕';
                    price.setAttribute('aria-label', sortSelect.options[ascending ? 2 : 1].text);
                };
                price?.addEventListener('click', () => {
                    sortSelect.value = sortSelect.value === 'price-asc' ? 'price-desc' : 'price-asc';
                    sortSelect.dispatchEvent(new Event('change', {bubbles: true}));
                });
                syncPrice();
                sortSelect.addEventListener('change', function () {
                    syncPrice();
                    if (draft) return;
                    var mode = sortSelect.value;
                    var sorted = cards.slice().sort(function (a, b) {
                        if (mode === 'price-asc') return (parseFloat(a.dataset.price || '0') || 0) - (parseFloat(b.dataset.price || '0') || 0);
                        if (mode === 'price-desc') return (parseFloat(b.dataset.price || '0') || 0) - (parseFloat(a.dataset.price || '0') || 0);
                        return (parseInt(a.dataset.ceOrig || '0', 10) || 0) - (parseInt(b.dataset.ceOrig || '0', 10) || 0);
                    });
                    sorted.forEach(function (el) { grid!.appendChild(el); });
                    animateResults();
                });
            }

            // 只在当前断点可用的布局中选择。缩窄时临时降列，放宽时恢复访客选择。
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
                animateResults();
            }));
            const events = new AbortController();
            const options = { signal: events.signal };
            mobile.addEventListener('change',syncColumns,options);
            compact.addEventListener('change',syncColumns,options);
            host.addEventListener('wb:node-dispose', () => events.abort(),options);
            syncColumns();

            var drawer = host.querySelector<HTMLElement>('[data-ce-panel]');
            var setDrawerOpen = function (open: boolean) {
                if (draft && !open) {
                    for (const {field,checked,value} of draft) {
                        if (field.type === 'checkbox') field.checked = checked;
                        else field.value = value;
                    }
                    query = search?.value.trim().slice(0, 120) || '';
                    draft = undefined;
                    if (sortSelect && beforeSort && beforeSort !== sortSelect.value) {
                        sortSelect.value = beforeSort;
                        sortSelect.dispatchEvent(new Event('change'));
                    }
                    applyAll();
                }
                if (open && mobile.matches && !draft) {
                    beforeSort = sortSelect?.value;
                    draft = fields.map(field => ({field,checked:field.checked,value:field.value}));
                    applyAll();
                }
                host.classList.toggle('is-drawer-open', open);
                if (openBtn) openBtn.setAttribute('aria-expanded', open ? 'true' : 'false');
            };
            apply?.addEventListener('click', () => {
                draft = undefined;
                if (sortSelect && beforeSort !== sortSelect.value) sortSelect.dispatchEvent(new Event('change'));
                applyAll();
                setDrawerOpen(false);
                openBtn?.focus({preventScroll:true});
            });
            host.querySelector('[data-ce-reset]')?.addEventListener('click', () => {
                query = ''; if (search) search.value = ''; window.clearTimeout(searchTimer);
                for (const field of fields) {
                    if (field.type === 'checkbox') field.checked = false;
                    else field.value = '';
                }
                applyAll();
            });
            mobile.addEventListener('change', () => {
                if (host.classList.contains('is-drawer-open')) {
                    if (mobile.matches) setDrawerOpen(true);
                    else if (draft) {
                        setDrawerOpen(false);
                        setDrawerOpen(true);
                    }
                }
            }, options);
            if (openBtn) {
                openBtn.setAttribute('aria-expanded', host.classList.contains('is-drawer-open') ? 'true' : 'false');
                openBtn.addEventListener('click', function () {
                    setDrawerOpen(!host.classList.contains('is-drawer-open'));
                    if (mobile.matches && draft && host.getBoundingClientRect().top < 0) host.scrollIntoView({block:'start'});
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
                if (draft && (price?.contains(target) || sortSelect?.contains(target))) return;
                if (openBtn && openBtn.contains(target)) return;
                setDrawerOpen(false);
            }, options);
        });
    }
