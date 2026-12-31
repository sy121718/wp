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
                inp.focus({ preventScroll: true });
            }
        }

        function panelOf(item: Element) {
            return item.querySelector<HTMLElement>(':scope > .sky-nav-panel');
        }
        // 全宽菜单可被页眉内的图标、搜索框等包进窄列。只在同一页眉的横排容器内
        // 向外寻找较宽的内容行，保留站点的最大布局宽度和两侧留白。
        function fitHeaderRow(item: Element, panel: HTMLElement, viewport: number): number | null {
            var header = item.closest('header');
            var owner = panel.offsetParent;
            if (!header || !owner || !header.contains(owner) || item.closest('.sky-nav-panel')) return null;
            var base = owner.getBoundingClientRect();
            var row = base;
            for (var parent = owner.parentElement; parent && header.contains(parent); parent = parent.parentElement) {
                var css = getComputedStyle(parent);
                if (css.display !== 'grid' && !(css.display === 'flex' && css.flexDirection.startsWith('row'))) continue;
                var candidate = parent.getBoundingClientRect();
                if (candidate.width > row.width + 1) row = candidate;
            }
            if (row === base) return null;
            var left = Math.max(16, row.left);
            var right = Math.min(viewport - 16, row.right);
            if (right <= left) return null;
            panel.style.left = (left - base.left - owner.clientLeft) + 'px';
            panel.style.top = (row.bottom - base.top - owner.clientTop) + 'px';
            panel.style.width = (right - left) + 'px';
            return row.bottom;
        }
        function fitPanel(item: Element) {
            var panel = panelOf(item);
            if (!panel) return;
            panel.style.removeProperty('--sky-panel-shift');
            panel.style.removeProperty('--sky-panel-side');
            panel.style.removeProperty('--sky-panel-height');
            panel.removeAttribute('data-open-left');
            var full = panel.classList.contains('sky-nav-panel-full');
            if (full) {
                panel.style.removeProperty('left');
                panel.style.removeProperty('top');
                panel.style.removeProperty('width');
            }
            if (getComputedStyle(panel).position !== 'absolute') return;
            var rect = panel.getBoundingClientRect();
            if (!rect.width) return;
            var anchor = item.getBoundingClientRect();
            var viewport = document.documentElement.clientWidth;
            var vertical = item.parentElement && getComputedStyle(item.parentElement).flexDirection === 'column';
            if (vertical) {
                // 垂直子菜单沿入口侧面展开，不能遮挡同级入口。优先右侧，空间不足时换边。
                var right = viewport - 16 - anchor.right;
                var left = anchor.left - 16;
                if (right < rect.width && left > right) panel.setAttribute('data-open-left', '');
                panel.style.setProperty('--sky-panel-side', Math.max(1, right, left).toFixed(1) + 'px');
                rect = panel.getBoundingClientRect();
            }
            var rowBottom = full && !vertical ? fitHeaderRow(item, panel, viewport) : null;
            var top = rowBottom ?? rect.top;
            var pad = getComputedStyle(panel);
            var room = window.innerHeight - Math.max(0, top) - parseFloat(pad.paddingTop) - parseFloat(pad.paddingBottom) - 16;
            panel.style.setProperty('--sky-panel-height', Math.max(96,room).toFixed(1) + 'px');
            // 通栏面板相对上层定位，悬停桥只能覆盖菜单项底部到面板顶部之间的空隙。
            var gap = Math.max(0, top - anchor.bottom);
            panel.style.setProperty('--sky-panel-bridge', gap.toFixed(2) + 'px');
            // 侧开面板已按入口两侧剩余空间限宽。过渡帧的旧宽度不能再用于横向偏移。
            if (vertical || rowBottom !== null) return;
            var delta = Math.max(16 - rect.left, Math.min(0, document.documentElement.clientWidth - 16 - rect.right));
            if (Math.abs(delta) > 0.5) panel.style.setProperty('--sky-panel-shift', delta.toFixed(1) + 'px');
        }
        function closePanel(item: HTMLElement, restore: boolean) {
            var toggle = item.querySelector<HTMLInputElement>(':scope > .sky-nav-panel-toggle');
            if (toggle) toggle.checked = false;
            item.dataset.panelClosed = '';
            if (restore) item.querySelector<HTMLElement>(':scope > a')?.focus({ preventScroll: true });
        }
        function closeOtherPanels(target: Element) {
            document.querySelectorAll<HTMLElement>('.sky-nav-item[data-panel-key] > .sky-nav-panel-toggle:checked').forEach(function (toggle) {
                var item = toggle.parentElement;
                if (item && !item.contains(target)) closePanel(item, false);
            });
        }
        // 子菜单的 visibility:hidden 仍参与滚动宽度。先清旧偏移，再按字体加载后的真实位置校正。
        function fitSubmenu(sub: HTMLElement) {
            sub.style.removeProperty('translate');
            if (sub.style.maxWidth) {
                sub.style.removeProperty('max-width');
                sub.querySelectorAll<HTMLElement>(':scope > li > a').forEach(function (link) {
                    link.style.removeProperty('white-space');
                    link.style.removeProperty('overflow-wrap');
                });
            }
            if (getComputedStyle(sub).position !== 'absolute') return;
            var limit = document.documentElement.clientWidth;
            var rect = sub.getBoundingClientRect();
            if (!rect.width) return;
            if (rect.width > limit - 32) {
                sub.style.maxWidth = 'calc(100vw - 32px)';
                sub.querySelectorAll<HTMLElement>(':scope > li > a').forEach(function (link) {
                    link.style.whiteSpace = 'normal';
                    link.style.overflowWrap = 'anywhere';
                });
                rect = sub.getBoundingClientRect();
            }
            var delta = Math.max(16 - rect.left, Math.min(0, limit - 16 - rect.right));
            if (Math.abs(delta) > 0.5) sub.style.translate = delta.toFixed(1) + 'px 0';
        }
        function syncAllOpen() {
            document.querySelectorAll<HTMLElement>('[data-nav-submenu] > .sky-nav-list > li > .sky-nav-sub').forEach(fitSubmenu);
            document.querySelectorAll('[data-nav-inline] > .sky-nav-list > .sky-nav-item[data-panel-key]').forEach(fitPanel);
            document.querySelectorAll<HTMLInputElement>('.sky-nav-toggle:checked').forEach(function (inp) {
                var nav = inp.closest<HTMLElement>('.sky-nav');
                if (nav) clampFloatingList(nav);
            });
            syncDrawerScrollLock();
        }

        syncAllOpen();
        if (document.fonts?.status === 'loading') document.fonts.ready.then(syncAllOpen);
        if (document.documentElement.dataset.skyNavBound !== '1') {
            document.documentElement.dataset.skyNavBound = '1';
            document.addEventListener('change', function (e: Event) {
                var target = e.target as HTMLInputElement | null;
                if (!target || !target.classList) return;
                if (target.matches('.sky-nav-item[data-panel-key] > .sky-nav-panel-toggle') && target.parentElement) {
                    var item = target.parentElement;
                    if (!target.checked) closePanel(item, false);
                    else {
                        closeOtherPanels(target);
                        delete item.dataset.panelClosed;
                        fitPanel(item);
                    }
                    return;
                }
                if (!target.classList.contains('sky-nav-toggle')) return;
                var nav = target.closest<HTMLElement>('.sky-nav');
                if (!nav) return;
                if (target.checked) clampFloatingList(nav);
                else {
                    var list = nav.querySelector<HTMLElement>('.sky-nav-list');
                    if (list) list.style.removeProperty('--sky-nav-shift');
                }
                syncDrawerScrollLock();
            });
            // 键盘关闭时焦点仍在菜单项里，须等下次进入再恢复悬停或聚焦展开。
            function enterPanel(e: FocusEvent | PointerEvent) {
                var target = e.target;
                if (!(target instanceof Element)) return;
                var owner = target.closest('.sky-nav-item.has-children');
                if (owner && !(e.relatedTarget instanceof Node && owner.contains(e.relatedTarget))) {
                    var sub = owner.querySelector<HTMLElement>(':scope > .sky-nav-sub');
                    if (sub) fitSubmenu(sub);
                }
                var item = target.closest<HTMLElement>('.sky-nav-item[data-panel-key]');
                if (!item || (e.relatedTarget instanceof Node && item.contains(e.relatedTarget))) return;
                delete item.dataset.panelClosed;
                fitPanel(item);
            }
            document.addEventListener('pointerover', enterPanel);
            document.addEventListener('focusin', enterPanel);
            document.addEventListener('keydown', function (e: KeyboardEvent) {
                if (e.key !== 'Escape') return;
                var el = e.target instanceof Element ? e.target : null;
                var item = el?.closest<HTMLElement>('.sky-nav-item[data-panel-key]');
                while (item) {
                    if (panelOf(item)?.getClientRects().length) {
                        closePanel(item, true);
                        return;
                    }
                    item = item.parentElement?.closest<HTMLElement>('.sky-nav-item[data-panel-key]');
                }
                var active = document.querySelector<HTMLElement>('[data-nav-inline] > .sky-nav-list > .sky-nav-item[data-panel-key]:hover, .sky-nav-item[data-panel-key] > .sky-nav-panel-toggle:checked');
                var owner = active?.closest<HTMLElement>('.sky-nav-item[data-panel-key]');
                if (owner && panelOf(owner)?.getClientRects().length) {
                    closePanel(owner, true);
                    return;
                }
                var open = document.querySelectorAll<HTMLInputElement>('.sky-nav-toggle:checked');
                if (!open.length) return;
                for (var i = 0; i < open.length; i++) closeNav(open[i], i === 0);
            });
            document.addEventListener('click', function (e: MouseEvent) {
                var el = e.target instanceof Element ? e.target : null;
                if (!el) return;
                closeOtherPanels(el);
                // 无跳转目标的标题和右侧箭头控制同一开关，避免请求当前页面。
                var heading = el.closest('.sky-nav-item > a[tabindex="-1"]:not([href])');
                if (heading) {
                    heading.parentElement?.querySelector<HTMLInputElement>(':scope > .sky-nav-panel-toggle, :scope > .sky-nav-sub-toggle')?.click();
                    return;
                }
                var nav = el.closest<HTMLElement>('.sky-nav');
                var link = nav ? el.closest<HTMLAnchorElement>('.sky-nav-list a[href]') : null;
                if (nav && link) {
                    var inp = nav.querySelector<HTMLInputElement>(':scope > .sky-nav-toggle:checked');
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

        document.querySelectorAll<HTMLElement>('[data-nav-scrollspy]').forEach(function (nav) {
            if (nav.dataset.spyBound === '1') return;
            nav.dataset.spyBound = '1';
            var anchors: Array<{ id: string; item: HTMLElement; link: HTMLAnchorElement; target: HTMLElement }> = [];
            nav.querySelectorAll<HTMLAnchorElement>(':scope > .sky-nav-list > .sky-nav-item > a[href^="#"]').forEach(function (link) {
                var raw = link.getAttribute('href') || '';
                if (raw.length < 2) return;
                var id = raw.slice(1);
                try { id = decodeURIComponent(id); } catch (_) {}
                var target = document.getElementById(id);
                var item = link.closest<HTMLElement>('.sky-nav-item');
                if (target && item) anchors.push({ id: id, item: item, link: link, target: target });
            });
            if (!anchors.length) return;

            function setActive(activeId: string): void {
                anchors.forEach(function (a) {
                    var on = a.id === activeId;
                    a.item.classList.toggle('is-spy-active', on);
                    if (on) a.link.setAttribute('aria-current', 'location');
                    else if (a.link.getAttribute('aria-current') === 'location') a.link.removeAttribute('aria-current');
                });
            }

            if ('IntersectionObserver' in window) {
                var visible = new Map<string, number>();
                var io = new IntersectionObserver(function (entries) {
                    entries.forEach(function (entry) {
                        var id = (entry.target as HTMLElement).id;
                        if (entry.isIntersecting) visible.set(id, entry.intersectionRatio);
                        else visible.delete(id);
                    });
                    if (visible.size > 0) {
                        for (var i = 0; i < anchors.length; i++) {
                            if (visible.has(anchors[i].id)) {
                                setActive(anchors[i].id);
                                return;
                            }
                        }
                    }
                }, { rootMargin: '-20% 0px -65% 0px', threshold: [0, 0.25, 0.5, 1] });
                anchors.forEach(function (a) { io.observe(a.target); });
            }
            setActive(anchors[0].id);
        });
    }
