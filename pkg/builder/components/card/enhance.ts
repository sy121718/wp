// card 3D 倾角 + 镜面扫光增强：复用共享 skyBindPointerTrack（精细指针 + 减动效 + rAF 合帧）。
function initCardTilt(): void {
    var cards = document.querySelectorAll<HTMLElement>('[data-card-tilt]');
    if (!cards.length || !skyCanHoverFine()) return;

    var maxDeg = 8;
    cards.forEach(function (card) {
        if (card.dataset.cardTiltBound === '1') return;
        card.dataset.cardTiltBound = '1';

        skyBindPointerTrack(card, {
            onEnter: function () { card.classList.add('is-tilting'); },
            onMove: function (nx, ny) {
                var rx = (0.5 - ny) * 2 * maxDeg;
                var ry = (nx - 0.5) * 2 * maxDeg;
                card.style.setProperty('--sky-rx', rx.toFixed(2) + 'deg');
                card.style.setProperty('--sky-ry', ry.toFixed(2) + 'deg');
                card.style.setProperty('--sky-gx', (nx * 100).toFixed(1) + '%');
                card.style.setProperty('--sky-gy', (ny * 100).toFixed(1) + '%');
            },
            onLeave: function () {
                card.classList.remove('is-tilting');
                card.style.removeProperty('--sky-rx');
                card.style.removeProperty('--sky-ry');
                card.style.removeProperty('--sky-gx');
                card.style.removeProperty('--sky-gy');
            },
        });
    });
}
