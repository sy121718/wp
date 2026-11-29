    // ---------- 开关：点击切换 aria-checked，同步隐藏 input ----------
    function initToggleSwitches() {
        var els = document.querySelectorAll<HTMLElement>('[data-toggle-switch]');
        if (!els.length) return;
        els.forEach(function (el) {
            var btn = el.querySelector<HTMLElement>('.sky-toggle-track');
            if (!btn) return;
            if (btn.dataset.toggleBound === '1') return;
            btn.dataset.toggleBound = '1';
            var input = el.querySelector<HTMLInputElement>('input[type="hidden"]');
            btn.addEventListener('click', function () {
                var next = btn.getAttribute('aria-checked') !== 'true';
                btn.setAttribute('aria-checked', next ? 'true' : 'false');
                if (input) input.value = next ? '1' : '0';
            });
            // 键盘：空格/回车切换（role="switch" 的可访问语义要求）。
            btn.addEventListener('keydown', function (e: KeyboardEvent) {
                if (e.key === ' ' || e.key === 'Enter') {
                    e.preventDefault();
                    btn.click();
                }
            });
        });
    }
