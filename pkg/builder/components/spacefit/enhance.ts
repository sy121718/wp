function initSpaceFit(): void {
    document.querySelectorAll<HTMLElement>('[data-space-fit]').forEach(root => {
        const fields = root.querySelector<HTMLElement>('[data-fit-inputs]');
        const inputs = Array.from(root.querySelectorAll<HTMLInputElement>('input'));
        const choices = Array.from(root.querySelectorAll<HTMLButtonElement>('[data-fit-width]'));
        const links = root.querySelectorAll<HTMLElement>('[data-fit-link]');
        const output = root.querySelector('output');
        const plan = root.querySelector<HTMLElement>('[data-fit-plan]');
        const floor = root.querySelector<HTMLElement>('[data-fit-floor]');
        const shape = root.querySelector<HTMLElement>('[data-fit-shape]');
        if (root.dataset.fitBound || !fields || inputs.length !== 2 || !choices.length || !output || !plan || !floor || !shape) return;
        root.dataset.fitBound = '1';
        let active = choices[Number(root.dataset.spaceFit) - 1] || choices[0];
        const side = (item: HTMLElement, axis: 'fitWidth' | 'fitDepth') => Number(item.dataset[axis]);
        const draw = () => {
            const valid = inputs.every(input => input.validity.valid && Number.isFinite(input.valueAsNumber));
            plan.hidden = !valid;
            choices.forEach(button => button.setAttribute('aria-pressed', String(button === active)));
            links.forEach((link, index) => { link.hidden = !valid || choices[index] !== active; });
            if (!valid) {
                output.textContent = output.dataset.invalid || '';
                return;
            }
            const [width, depth] = inputs.map(input => input.valueAsNumber);
            const w = side(active, 'fitWidth'), h = side(active, 'fitDepth');
            const scale = Math.max(width, depth, w, h);
            floor.style.width = width * 100 / scale + '%';
            floor.style.height = depth * 100 / scale + '%';
            shape.style.width = w * 100 / scale + '%';
            shape.style.height = h * 100 / scale + '%';
            shape.textContent = active.textContent;
            const room = Math.round(Math.min(width - w, depth - h) * 10) / 10;
            const fits = choices.filter(item => side(item, 'fitWidth') <= width && side(item, 'fitDepth') <= depth);
            shape.classList.toggle('is-overflow', room < 0);
            const status = (room < 0 ? output.dataset.short : output.dataset.fits) || '';
            const list = (fits.length ? output.dataset.available : output.dataset.none) || '';
            output.textContent = status.replace('{gap}', String(Math.abs(room))) + ' ' +
                list.replace('{items}', fits.map(button => button.textContent).join(' / '));
        };
        inputs.forEach(input => input.addEventListener('input', draw));
        choices.forEach(button => button.addEventListener('click', () => { active = button; draw(); }));
        fields.hidden = false;
        draw();
    });
}
