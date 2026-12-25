// container 聚光灯 Bento 网格增强：复用共享 skyBindPointerTrack 按容器内指针坐标照亮子项。
function initSpotlightGrids(): void {
    var grids = document.querySelectorAll<HTMLElement>('[data-spotlight]');
    if (!grids.length || !skyCanHoverFine()) return;

    grids.forEach(function (grid) {
        if (grid.dataset.spotlightBound === '1') return;
        grid.dataset.spotlightBound = '1';

        function getItems(): HTMLElement[] {
            var out: HTMLElement[] = [];
            var kids = grid.children;
            for (var i = 0; i < kids.length; i++) {
                var el = kids[i] as HTMLElement;
                if (el.classList.contains('sky-bg-layer') || el.classList.contains('sky-shape') || el.classList.contains('sky-container-link')) {
                    continue;
                }
                out.push(el);
            }
            return out;
        }

        skyBindPointerTrack(grid, {
            onMove: function (_nx, _ny, cx, cy) {
                var items = getItems();
                for (var i = 0; i < items.length; i++) {
                    var rect = items[i].getBoundingClientRect();
                    items[i].style.setProperty('--sky-spot-x', (cx - rect.left).toFixed(1) + 'px');
                    items[i].style.setProperty('--sky-spot-y', (cy - rect.top).toFixed(1) + 'px');
                    items[i].style.setProperty('--sky-spot-on', '1');
                }
            },
            onLeave: function () {
                var items = getItems();
                for (var i = 0; i < items.length; i++) {
                    items[i].style.setProperty('--sky-spot-on', '0');
                }
            },
        });
    });
}
