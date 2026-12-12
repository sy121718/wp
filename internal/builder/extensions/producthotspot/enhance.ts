    // ---------- 场景图热区导购：点击/悬停展开商品浮窗 + Esc 关闭 ----------
    function initProductHotspots() {
        var hosts = document.querySelectorAll<HTMLElement>('[data-product-hotspot]');
        hosts.forEach(function (host) {
            if (host.dataset.phBound === '1') return;
            host.dataset.phBound = '1';
            var spots = [].slice.call(host.querySelectorAll<HTMLElement>('[data-ph-spot]')) as HTMLElement[];
            var trigger = host.dataset.phTrigger || 'click';

            function closeAll(except?: HTMLElement) {
                spots.forEach(function (sp) {
                    if (sp === except) return;
                    sp.classList.remove('is-open');
                    var dot = sp.querySelector<HTMLElement>('[data-ph-dot]');
                    var pop = sp.querySelector<HTMLElement>('[data-ph-pop]');
                    if (dot) dot.setAttribute('aria-expanded', 'false');
                    if (pop) pop.hidden = true;
                });
            }

            function openSpot(sp: HTMLElement) {
                closeAll(sp);
                sp.classList.add('is-open');
                var dot = sp.querySelector<HTMLElement>('[data-ph-dot]');
                var pop = sp.querySelector<HTMLElement>('[data-ph-pop]');
                if (dot) dot.setAttribute('aria-expanded', 'true');
                if (pop) pop.hidden = false;
            }

            spots.forEach(function (sp) {
                var dot = sp.querySelector<HTMLElement>('[data-ph-dot]');
                var closeBtn = sp.querySelector<HTMLElement>('[data-ph-close]');
                if (dot) {
                    dot.addEventListener('click', function (e: Event) {
                        e.stopPropagation();
                        var pop = sp.querySelector<HTMLElement>('[data-ph-pop]');
                        if (pop && !pop.hidden) closeAll();
                        else openSpot(sp);
                    });
                    if (trigger === 'hover') {
                        sp.addEventListener('mouseenter', function () { openSpot(sp); });
                    }
                }
                if (closeBtn) {
                    closeBtn.addEventListener('click', function (e: Event) {
                        e.stopPropagation();
                        closeAll();
                    });
                }
            });

            (host as HTMLElement & { __skyPhCloseAll?: () => void }).__skyPhCloseAll = function () { closeAll(); };
        });

        if (document.documentElement.dataset.skyPhDocBound !== '1') {
            document.documentElement.dataset.skyPhDocBound = '1';
            document.addEventListener('click', function (e: Event) {
                var target = e.target as Node | null;
                document.querySelectorAll<HTMLElement>('[data-product-hotspot]').forEach(function (host) {
                    var fn = (host as HTMLElement & { __skyPhCloseAll?: () => void }).__skyPhCloseAll;
                    if (fn && (!target || !host.contains(target))) fn();
                });
            });
            document.addEventListener('keydown', function (e: KeyboardEvent) {
                if (e.key !== 'Escape') return;
                if (document.querySelector('dialog[open], [data-lightbox-dialog]')) return;
                document.querySelectorAll<HTMLElement>('[data-product-hotspot]').forEach(function (host) {
                    var fn = (host as HTMLElement & { __skyPhCloseAll?: () => void }).__skyPhCloseAll;
                    if (fn) fn();
                });
            });
        }
    }
