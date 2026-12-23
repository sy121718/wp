// system-appearance.ts — 系统设置「外观与登录页」页签：色板/自定义调色盘/图案/风格实时预览联动。
(function () {
    'use strict';

    var form = document.querySelector<HTMLElement>('[data-appearance-panel]');
    if (!form || form.dataset.appearanceReady === '1') return;
    form.dataset.appearanceReady = '1';

    var hexRe = /^#[0-9a-fA-F]{6}$/;
    var swatches = form.querySelectorAll<HTMLLabelElement>('[data-palette-swatch]');
    var customWrap = form.querySelector<HTMLElement>('[data-custom-picker-wrap]');
    var colorPicker = form.querySelector<HTMLInputElement>('[data-custom-color-picker]');
    var colorHex = form.querySelector<HTMLInputElement>('[data-custom-color-hex]');
    var modeSelect = form.querySelector<HTMLSelectElement>('[data-appearance-mode]');
    var presetSelect = form.querySelector<HTMLSelectElement>('[data-appearance-preset]');
    var styleSelect = form.querySelector<HTMLSelectElement>('[data-appearance-style]');
    var domainInput = form.querySelector<HTMLInputElement>('[data-appearance-domain]');
    var preview = form.querySelector<HTMLElement>('[data-login-visual]');
    var previewBadge = form.querySelector<HTMLElement>('[data-preview-domain]');

    function selectedPalette(): string {
        var checked = form!.querySelector<HTMLInputElement>('input[name="themePalette"]:checked');
        return (checked && checked.value) || 'mono';
    }

    function syncPaletteUI(): void {
        var pal = selectedPalette();
        swatches.forEach(function (label) {
            var input = label.querySelector<HTMLInputElement>('input[type="radio"]');
            label.classList.toggle('is-active', Boolean(input && input.checked));
        });
        if (customWrap) customWrap.hidden = pal !== 'custom';
        var hex = colorHex ? colorHex.value.trim() : '';
        var ui = (window as any).WBUI;
        if (ui && ui.theme && typeof ui.theme.applyPalette === 'function') {
            ui.theme.applyPalette(pal, hexRe.test(hex) ? hex : '#4e6337');
        }
    }

    swatches.forEach(function (label) {
        var input = label.querySelector<HTMLInputElement>('input[type="radio"]');
        if (!input) return;
        input.addEventListener('change', syncPaletteUI);
    });

    if (colorPicker && colorHex) {
        colorPicker.addEventListener('input', function () {
            colorHex!.value = colorPicker!.value.toLowerCase();
            if (selectedPalette() === 'custom') syncPaletteUI();
        });
        colorHex.addEventListener('input', function () {
            var v = colorHex!.value.trim();
            if (hexRe.test(v)) {
                colorPicker!.value = v.toLowerCase();
                if (selectedPalette() === 'custom') syncPaletteUI();
            }
        });
    }

    if (modeSelect) {
        modeSelect.addEventListener('change', function () {
            var mode = modeSelect!.value;
            document.documentElement.dataset.themeMode = mode;
            var resolved = mode === 'system'
                ? (window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light')
                : mode;
            document.documentElement.dataset.theme = resolved;
            window.dispatchEvent(new Event('wb:theme-change'));
        });
    }

    if (presetSelect && preview) {
        presetSelect.addEventListener('change', function () {
            preview!.dataset.defaultPreset = presetSelect!.value;
        });
    }
    if (styleSelect && preview) {
        styleSelect.addEventListener('change', function () {
            preview!.dataset.defaultStyle = styleSelect!.value;
        });
    }
    if (domainInput && previewBadge) {
        domainInput.addEventListener('input', function () {
            previewBadge!.textContent = domainInput!.value.trim() || 'kilnea.com';
        });
    }

    // 初始化预览渲染（脚本按 defer 顺序加载）
    if ((window as any).GowpLoginVisual && typeof (window as any).GowpLoginVisual.scan === 'function') {
        (window as any).GowpLoginVisual.scan();
    }
    syncPaletteUI();
})();
