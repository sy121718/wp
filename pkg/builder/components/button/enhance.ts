// button 磁吸交互增强：复用共享 skyBindPointerTrack，使用独立 translate 属性与 transform 正交叠加。
function initMagneticButtons(): void {
    var btns = document.querySelectorAll<HTMLElement>('[data-magnetic]');
    if (!btns.length || !skyCanHoverFine()) return;

    var strength = 0.28;
    var maxShift = 10;
    btns.forEach(function (btn) {
        if (btn.dataset.magneticBound === '1') return;
        btn.dataset.magneticBound = '1';

        skyBindPointerTrack(btn, {
            onEnter: function () { btn.classList.add('is-magnetized'); },
            onMove: function (_nx, _ny, cx, cy) {
                var rect = btn.getBoundingClientRect();
                var dx = (cx - (rect.left + rect.width / 2)) * strength;
                var dy = (cy - (rect.top + rect.height / 2)) * strength;
                var tx = Math.max(-maxShift, Math.min(maxShift, dx));
                var ty = Math.max(-maxShift, Math.min(maxShift, dy));
                btn.style.setProperty('--sky-mag-x', tx.toFixed(1) + 'px');
                btn.style.setProperty('--sky-mag-y', ty.toFixed(1) + 'px');
            },
            onLeave: function () {
                btn.classList.remove('is-magnetized');
                btn.style.removeProperty('--sky-mag-x');
                btn.style.removeProperty('--sky-mag-y');
            },
        });
    });
}
