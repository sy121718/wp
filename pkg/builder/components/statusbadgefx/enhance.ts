// statusbadgefx 交互增强：点击切换激活态，连击火焰模式下递增末尾数字（禁止使用 export）。
function initStatusBadgeFx(): void {
    var btns = document.querySelectorAll<HTMLButtonElement>('[data-statusbadgefx]');
    if (!btns.length) return;

    btns.forEach(function (btn) {
        if (btn.dataset.sbxBound === '1') return;
        btn.dataset.sbxBound = '1';

        btn.addEventListener('click', function () {
            var nextActive = btn.getAttribute('data-active') !== '1';
            var variant = btn.dataset.variant || 'gears';
            btn.setAttribute('data-active', nextActive ? '1' : '0');
            btn.setAttribute('aria-pressed', nextActive ? 'true' : 'false');

            if (variant === 'streak' && nextActive) {
                const rawSubEl = btn.querySelector<HTMLElement>('[data-sbx-sub]');
                if (rawSubEl && rawSubEl.textContent) {
                    const subEl: HTMLElement = rawSubEl;
                    var updated = subEl.textContent.replace(/(\d+)(?!.*\d)/, function (m) {
                        return String(parseInt(m, 10) + 1);
                    });
                    if (updated !== subEl.textContent) {
                        subEl.textContent = updated;
                        subEl.classList.remove('is-pop');
                        void subEl.offsetWidth;
                        subEl.classList.add('is-pop');
                        window.setTimeout(function () {
                            subEl.classList.remove('is-pop');
                        }, 360);
                    }
                }
            }

            btn.dispatchEvent(new CustomEvent('sky:statusfx', {
                bubbles: true,
                detail: { variant: variant, active: nextActive }
            }));
        });
    });
}
