function initImageLens(): void {
    document.querySelectorAll<HTMLElement>('[data-image-lens]').forEach(root => {
        const lens = root.querySelector<HTMLElement>('[data-lens]');
        const zoom = lens?.querySelector('img');
        if (!lens || !zoom || root.dataset.lensBound) return;
        root.dataset.lensBound = '1';
        root.tabIndex = 0;
        const factor = Number(root.dataset.imageLens) / 100;
        let px = .5, py = .5;
        const clamp = (v: number, low: number, high: number) => Math.max(low, Math.min(high, v));
        const move = (x: number, y: number) => {
            const w = root.clientWidth, h = root.clientHeight, r = lens.offsetWidth / 2;
            if (!w || !h) return;
            px = clamp(x, r / (factor * w), 1 - r / (factor * w));
            py = clamp(y, r / (factor * h), 1 - r / (factor * h));
            lens.style.left = clamp(px * w, r, w - r) + 'px';
            lens.style.top = clamp(py * h, r, h - r) + 'px';
            zoom.style.width = w * factor + 'px';
            zoom.style.height = h * factor + 'px';
            zoom.style.transform = 'translate(' + (-100 * px) + '%,' + (-100 * py) + '%)';
        };
        const point = (event: PointerEvent) => {
            const rect = root.getBoundingClientRect();
            move((event.clientX - rect.left) / rect.width, (event.clientY - rect.top) / rect.height);
        };
        root.addEventListener('pointerdown', point);
        root.addEventListener('pointermove', point);
        root.addEventListener('keydown', event => {
            const step = event.shiftKey ? .01 : .05;
            switch (event.key) {
                case 'ArrowLeft': move(px - step, py); break;
                case 'ArrowRight': move(px + step, py); break;
                case 'ArrowUp': move(px, py - step); break;
                case 'ArrowDown': move(px, py + step); break;
                case 'Escape': {
                    const first = root.closest('.sky-tabs')?.querySelector<HTMLInputElement>('.sky-tabs-radio');
                    if (first) { first.click(); first.focus(); }
                    else root.blur();
                    break;
                }
                default: return;
            }
            event.preventDefault();
        });
        lens.hidden = false;
        move(px, py);
        if (typeof ResizeObserver !== 'undefined') {
            new ResizeObserver(() => move(px, py)).observe(root);
        }
    });
}
