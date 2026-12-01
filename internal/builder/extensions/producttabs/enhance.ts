    // ---------- 多页签商品陈列：点击与键盘切换 ----------
    function initProductTabs() {
        var hosts = document.querySelectorAll<HTMLElement>('[data-product-tabs-showcase]');
        hosts.forEach(function (host) {
            if (host.dataset.ptabsBound === '1') return;
            host.dataset.ptabsBound = '1';
            var tabs = [].slice.call(host.querySelectorAll<HTMLButtonElement>('[data-ptabs-tab]')) as HTMLButtonElement[];
            var panels = [].slice.call(host.querySelectorAll<HTMLElement>('[data-ptabs-panel]')) as HTMLElement[];
            if (!tabs.length || !panels.length) return;

            function activate(id: string) {
                tabs.forEach(function (btn) {
                    var on = (btn.dataset.ptabsTab || '') === id;
                    btn.classList.toggle('is-active', on);
                    btn.setAttribute('aria-selected', on ? 'true' : 'false');
                });
                panels.forEach(function (panel) {
                    var on = (panel.dataset.ptabsPanel || '') === id;
                    panel.classList.toggle('is-active', on);
                    panel.hidden = !on;
                });
            }

            tabs.forEach(function (btn, idx) {
                btn.addEventListener('click', function () {
                    activate(btn.dataset.ptabsTab || '');
                });
                btn.addEventListener('keydown', function (e: KeyboardEvent) {
                    var next = -1;
                    if (e.key === 'ArrowRight') next = (idx + 1) % tabs.length;
                    else if (e.key === 'ArrowLeft') next = (idx - 1 + tabs.length) % tabs.length;
                    if (next >= 0 && tabs[next]) {
                        e.preventDefault();
                        tabs[next].focus();
                        activate(tabs[next].dataset.ptabsTab || '');
                    }
                });
            });
        });
    }
