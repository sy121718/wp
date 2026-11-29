    // ---------- 磁力选项：点击选中 + 整组朝指针倾靠 ----------
    function initMagneticOptions() {
        var els = document.querySelectorAll<HTMLElement>('[data-magnetic-options]');
        if (!els.length) return;
        els.forEach(function (el) {
            if (el.dataset.mgBound === '1') return;
            el.dataset.mgBound = '1';
            var items = el.querySelectorAll<HTMLElement>('.sky-mg-item');
            el.addEventListener('click', function (e) {
                var target = e.target as HTMLElement;
                const btn = target.closest<HTMLElement>('.sky-mg-item');
                if (!btn) return;
                items.forEach(function (b) {
                    var on = b === btn;
                    b.classList.toggle('is-active', on);
                    b.setAttribute('aria-checked', on ? 'true' : 'false');
                });
                el.dispatchEvent(new CustomEvent('sky:magnetic', { bubbles: true, detail: { value: btn.dataset.value } }));
            });
            // 倾靠：只在开启时监听指针，限制 ±6deg，离开回正。
            if (!el.hasAttribute('data-magnetic-tilt')) return;
            var reset = function () {
                el.style.setProperty('--sky-mg-rx', '0deg');
                el.style.setProperty('--sky-mg-ry', '0deg');
            };
            el.addEventListener('pointermove', function (e: PointerEvent) {
                var r = el.getBoundingClientRect();
                if (!r.width || !r.height) return;
                var nx = (e.clientX - r.left) / r.width - 0.5;
                var ny = (e.clientY - r.top) / r.height - 0.5;
                el.style.setProperty('--sky-mg-ry', (nx * 12).toFixed(2) + 'deg');
                el.style.setProperty('--sky-mg-rx', (-ny * 10).toFixed(2) + 'deg');
            });
            el.addEventListener('pointerleave', reset);
        });
    }
