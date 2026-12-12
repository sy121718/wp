    // ---------- 导航移动端悬浮/抽屉菜单：视口边缘防裁切 + Escape/点外/点锚点关闭 + 抽屉锁滚动 ----------
    function initNavMenus() {
        function clampFloatingList(nav: HTMLElement) {
            var list = nav.querySelector<HTMLElement>('.sky-nav-list');
            if (!list) return;
            list.style.removeProperty('--sky-nav-shift');
            var cs = getComputedStyle(list);
            if (cs.display === 'none' || cs.position !== 'absolute') return;
            var r = list.getBoundingClientRect();
            if (r.width === 0) return;
            var pad = 16;
            var vw = document.documentElement.clientWidth || window.innerWidth;
            var shift = 0;
            if (r.left < pad) shift = pad - r.left;
            else if (r.right > vw - pad) shift = (vw - pad) - r.right;
            if (Math.abs(shift) > 0.5) {
                list.style.setProperty('--sky-nav-shift', shift.toFixed(1) + 'px');
            }
        }

        function syncDrawerScrollLock() {
            if (!document.body || !document.documentElement) return;
            var rootEl = document.documentElement;
            var wantLock = false;
            document.querySelectorAll<HTMLInputElement>('.sky-nav-toggle:checked').forEach(function (inp) {
                var nav = inp.closest<HTMLElement>('.sky-nav');
                var list = nav ? nav.querySelector<HTMLElement>('.sky-nav-list') : null;
                if (list && getComputedStyle(list).position === 'fixed') {
                    wantLock = true;
                }
            });
            var lockedByNav = document.body.dataset.skyNavDrawerLock === '1';
            if (wantLock && !lockedByNav) {
                document.body.dataset.skyNavDrawerLock = '1';
                var count = parseInt(rootEl.dataset.skyScrollLock || '0', 10) || 0;
                if (count === 0) rootEl.dataset.skyPrevOverflow = document.body.style.overflow;
                rootEl.dataset.skyScrollLock = String(count + 1);
                document.body.style.overflow = 'hidden';
            } else if (!wantLock && lockedByNav) {
                delete document.body.dataset.skyNavDrawerLock;
                var next = Math.max(0, (parseInt(rootEl.dataset.skyScrollLock || '0', 10) || 0) - 1);
                if (next === 0) {
                    document.body.style.overflow = rootEl.dataset.skyPrevOverflow || '';
                    delete rootEl.dataset.skyScrollLock;
                    delete rootEl.dataset.skyPrevOverflow;
                } else {
                    rootEl.dataset.skyScrollLock = String(next);
                }
            }
        }

        function closeNav(inp: HTMLInputElement, restoreFocus: boolean) {
            if (!inp.checked) return;
            inp.checked = false;
            var nav = inp.closest<HTMLElement>('.sky-nav');
            var list = nav ? nav.querySelector<HTMLElement>('.sky-nav-list') : null;
            if (list) list.style.removeProperty('--sky-nav-shift');
            syncDrawerScrollLock();
            if (restoreFocus && nav) {
                var burger = nav.querySelector<HTMLElement>('.sky-nav-burger');
                if (burger && burger.focus) burger.focus();
            }
        }

        function syncAllOpen() {
            document.querySelectorAll<HTMLInputElement>('.sky-nav-toggle:checked').forEach(function (inp) {
                var nav = inp.closest<HTMLElement>('.sky-nav');
                if (nav) clampFloatingList(nav);
            });
            syncDrawerScrollLock();
        }

        syncAllOpen();
        if (document.documentElement.dataset.skyNavBound !== '1') {
            document.documentElement.dataset.skyNavBound = '1';
            document.addEventListener('change', function (e: Event) {
                var target = e.target as HTMLInputElement | null;
                if (!target || !target.classList || !target.classList.contains('sky-nav-toggle')) return;
                var nav = target.closest<HTMLElement>('.sky-nav');
                if (!nav) return;
                if (target.checked) clampFloatingList(nav);
                else {
                    var list = nav.querySelector<HTMLElement>('.sky-nav-list');
                    if (list) list.style.removeProperty('--sky-nav-shift');
                }
                syncDrawerScrollLock();
            });
            document.addEventListener('keydown', function (e: KeyboardEvent) {
                if (e.key !== 'Escape') return;
                var open = document.querySelectorAll<HTMLInputElement>('.sky-nav-toggle:checked');
                if (!open.length) return;
                for (var i = 0; i < open.length; i++) closeNav(open[i], i === 0);
            });
            document.addEventListener('click', function (e: MouseEvent) {
                var el = e.target instanceof Element ? e.target : null;
                if (!el) return;
                var nav = el.closest<HTMLElement>('.sky-nav');
                var link = nav ? el.closest<HTMLAnchorElement>('.sky-nav-list a[href]') : null;
                if (nav && link) {
                    var inp = nav.querySelector<HTMLInputElement>('.sky-nav-toggle:checked');
                    if (inp) {
                        var rawHref = link.getAttribute('href') || '';
                        if (rawHref.indexOf('#') === 0 && rawHref.length > 1) {
                            var targetEl = document.getElementById(decodeURIComponent(rawHref.slice(1)));
                            if (targetEl) {
                                e.preventDefault();
                                closeNav(inp, false);
                                var scrollToAnchor = function () {
                                    var syncFn = (window as unknown as { skySyncStickyScrollPadding?: () => void }).skySyncStickyScrollPadding;
                                    if (typeof syncFn === 'function') syncFn();
                                    targetEl!.scrollIntoView({ block: 'start' });
                                };
                                if (window.history && window.history.replaceState) {
                                    window.history.replaceState(null, '', rawHref);
                                }
                                if (typeof window.requestAnimationFrame === 'function') {
                                    window.requestAnimationFrame(scrollToAnchor);
                                } else {
                                    window.setTimeout(scrollToAnchor, 0);
                                }
                                return;
                            }
                        }
                        closeNav(inp, false);
                    }
                    return;
                }
                if (!nav) {
                    document.querySelectorAll<HTMLInputElement>('.sky-nav-toggle:checked').forEach(function (inp) {
                        closeNav(inp, false);
                    });
                }
            });
            window.addEventListener('resize', syncAllOpen, { passive: true });
        }
    }
