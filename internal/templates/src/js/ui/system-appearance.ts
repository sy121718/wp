// system-appearance.ts — 系统设置「外观与登录页」页签：色板/自定义调色盘/图案/风格实时预览联动。
(window.WBUI as WBUIRuntime).registerControl('[data-appearance-panel]', 'Appearance', (form, signal) => {
    const theme = (window.WBUI as WBUIRuntime).theme;
    const hexRe = /^#[0-9a-fA-F]{6}$/;
    const colorHex = form.querySelector<HTMLInputElement>('input[name="customPrimary"]');
    const modeSelect = form.querySelector<HTMLSelectElement>('[data-appearance-mode]');
    const presetSelect = form.querySelector<HTMLSelectElement>('[data-appearance-preset]');
    const styleSelect = form.querySelector<HTMLSelectElement>('[data-appearance-style]');
    const domainInput = form.querySelector<HTMLInputElement>('[data-appearance-domain]');
    const preview = form.querySelector<HTMLElement>('[data-login-visual]');
    const previewBadge = form.querySelector<HTMLElement>('[data-preview-domain]');

    function selectedPalette(): string {
        const checked = form.querySelector<HTMLInputElement>('input[name="themePalette"]:checked');
        return (checked && checked.value) || 'mono';
    }

    function syncPaletteUI(): void {
        const pal = selectedPalette();
        const hex = colorHex ? colorHex.value.trim() : '';
        theme?.applyPalette?.(pal, hexRe.test(hex) ? hex : '#4e6337');
    }

    form.addEventListener('change', event => {
        const field = event.target;
        if (field instanceof HTMLInputElement && field.name === 'themePalette') syncPaletteUI();
        if (modeSelect && field === modeSelect) {
            document.documentElement.dataset.themeMode = modeSelect.value;
            theme?.resolveMode?.(modeSelect.value);
        }
        if (preview && presetSelect && field === presetSelect) preview.dataset.defaultPreset = presetSelect.value;
        if (preview && styleSelect && field === styleSelect) preview.dataset.defaultStyle = styleSelect.value;
    }, { signal });

    form.addEventListener('input', event => {
        if (domainInput && previewBadge && event.target === domainInput) {
            previewBadge.textContent = domainInput.value.trim() || 'kilnea.com';
        }
        if (event.target === colorHex && selectedPalette() === 'custom') syncPaletteUI();
    }, { signal });
    syncPaletteUI();
});
