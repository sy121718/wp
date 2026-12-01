    // ---------- 站内搜索弹窗：打开、关闭、Esc 与焦点回退 ----------
    function initSearchModals() {
        var hosts = document.querySelectorAll<HTMLElement>('[data-search-modal]');
        hosts.forEach(function (host) {
            if (host.dataset.searchModalBound === '1') return;
            host.dataset.searchModalBound = '1';
            var trigger = host.querySelector<HTMLButtonElement>('[data-search-open]');
            var dialog = host.querySelector<HTMLElement>('[data-search-dialog]');
            if (!trigger || !dialog) return;

            var close = function () {
                if (dialog!.hasAttribute('hidden')) return;
                dialog!.setAttribute('hidden', '');
                trigger!.setAttribute('aria-expanded', 'false');
                trigger!.focus();
            };

            trigger.addEventListener('click', function () {
                dialog!.removeAttribute('hidden');
                trigger!.setAttribute('aria-expanded', 'true');
                var input = dialog!.querySelector<HTMLInputElement>('.sky-search-input');
                if (input) input.focus();
            });

            host.querySelectorAll<HTMLElement>('[data-search-close]').forEach(function (btn) {
                btn.addEventListener('click', close);
            });

            document.addEventListener('keydown', function (e) {
                if (e.key === 'Escape' && !dialog!.hasAttribute('hidden')) {
                    close();
                }
            });
        });
    }
