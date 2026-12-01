    // ---------- 商品详情选项卡：键盘方向键导航与面板切换 ----------
    function initProductTabsSections() {
        var hosts = document.querySelectorAll<HTMLElement>('[data-product-tabs]');
        hosts.forEach(function (host) {
            if (host.dataset.ptsBound === '1') return;
            host.dataset.ptsBound = '1';
            var tabs = [].slice.call(host.querySelectorAll<HTMLButtonElement>('[data-pts-tab]')) as HTMLButtonElement[];
            var mobileHeads = [].slice.call(host.querySelectorAll<HTMLButtonElement>('[data-pts-mobile-tab]')) as HTMLButtonElement[];
            var panels = [].slice.call(host.querySelectorAll<HTMLElement>('[data-pts-panel]')) as HTMLElement[];
            if (!tabs.length || !panels.length) return;

            function activate(id: string) {
                tabs.forEach(function (tab) {
                    var on = (tab.dataset.ptsTab || '') === id;
                    tab.classList.toggle('is-active', on);
                    tab.setAttribute('aria-selected', on ? 'true' : 'false');
                    tab.tabIndex = on ? 0 : -1;
                });
                mobileHeads.forEach(function (btn) {
                    var on = (btn.dataset.ptsMobileTab || '') === id;
                    btn.classList.toggle('is-active', on);
                });
                panels.forEach(function (panel) {
                    var on = (panel.dataset.ptsPanel || '') === id;
                    panel.classList.toggle('is-active', on);
                    panel.hidden = !on;
                });
            }

            mobileHeads.forEach(function (btn) {
                btn.addEventListener('click', function () {
                    activate(btn.dataset.ptsMobileTab || '');
                });
            });

            tabs.forEach(function (tab, idx) {
                tab.addEventListener('click', function () {
                    activate(tab.dataset.ptsTab || '');
                });
                tab.addEventListener('keydown', function (e: KeyboardEvent) {
                    var next = -1;
                    if (e.key === 'ArrowRight') next = (idx + 1) % tabs.length;
                    else if (e.key === 'ArrowLeft') next = (idx - 1 + tabs.length) % tabs.length;
                    else if (e.key === 'Home') next = 0;
                    else if (e.key === 'End') next = tabs.length - 1;
                    if (next >= 0 && tabs[next]) {
                        e.preventDefault();
                        tabs[next].focus();
                        activate(tabs[next].dataset.ptsTab || '');
                    }
                });
            });
        });
    }
