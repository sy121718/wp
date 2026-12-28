// gallery 分类筛选增强：点击分类胶囊无刷新过滤画廊项，保留灯箱点击能力。
function initGalleryFilters(): void {
    var bars = document.querySelectorAll<HTMLElement>('[data-gallery-filter]');
    if (!bars.length) return;
    bars.forEach(function (bar) {
        if (bar.dataset.galFilterBound === '1') return;
        bar.dataset.galFilterBound = '1';
        var gallery = bar.parentElement;
        if (!gallery) return;
        var buttons = bar.querySelectorAll<HTMLButtonElement>('[data-gal-filter-btn]');
        var items = gallery.querySelectorAll<HTMLElement>('[data-gal-cat]');
        if (!buttons.length || !items.length) return;
        buttons.forEach(function (btn) {
            btn.addEventListener('click', function () {
                var cat = btn.dataset.galFilterBtn || '*';
                buttons.forEach(function (b) {
                    var on = b === btn;
                    b.classList.toggle('is-active', on);
                    b.setAttribute('aria-pressed', on ? 'true' : 'false');
                });
                items.forEach(function (item) {
                    var match = cat === '*' || item.dataset.galCat === cat;
                    if (match) item.removeAttribute('hidden');
                    else item.setAttribute('hidden', '');
                });
            });
        });
    });
}
