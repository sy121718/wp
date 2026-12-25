// glassmetrics 交互增强：复用共享 skyBindPointerTrack 更新流体光晕与轻量 3D 倾角。
function initGlassMetrics(): void {
    var roots = document.querySelectorAll<HTMLElement>('[data-glassmetrics]');
    if (!roots.length || !skyCanHoverFine()) return;

    roots.forEach(function (root) {
        if (root.dataset.glassmetricsBound === '1') return;
        root.dataset.glassmetricsBound = '1';

        root.querySelectorAll<HTMLElement>('.sky-gm-card').forEach(function (card) {
            skyBindPointerTrack(card, {
                onMove: function (nx, ny) {
                    card.classList.add('is-lit');
                    card.style.setProperty('--gm-x', (nx * 100).toFixed(2) + '%');
                    card.style.setProperty('--gm-y', (ny * 100).toFixed(2) + '%');
                    card.style.setProperty('--gm-rx', ((0.5 - ny) * 6).toFixed(2) + 'deg');
                    card.style.setProperty('--gm-ry', ((nx - 0.5) * 6).toFixed(2) + 'deg');
                },
                onLeave: function () {
                    card.classList.remove('is-lit');
                    card.style.setProperty('--gm-rx', '0deg');
                    card.style.setProperty('--gm-ry', '0deg');
                },
            });
        });
    });
}
