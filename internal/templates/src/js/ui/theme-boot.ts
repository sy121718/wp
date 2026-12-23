// theme-boot.ts — 首屏同步引导：主题、全局色板（含自定义 Hex）、列表视图在 CSS 前落定，避免闪烁。
//
// 优先级：明暗模式 = 个人切换（localStorage） > 系统设置默认（data-theme-mode，支持 system）；
// 品牌主色板（data-ui-palette / data-custom-primary）始终以系统设置为准。
(function (global: WBUIGlobalHost) {
    'use strict';
    const docEl = document.documentElement;
    if (docEl.dataset.uiSurface !== 'console') return;
    const key = 'gowp.console.mode';
    const controls = '[data-theme-toggle]';
    const hexRe = /^#[0-9a-fA-F]{6}$/;
    const ui = (global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime);

    function current() {
        return docEl.dataset.theme === 'dark' ? 'dark' : 'light';
    }

    function resolveSystemDefault(): 'light' | 'dark' {
        const pref = docEl.dataset.themeMode || '';
        if (pref === 'dark') return 'dark';
        if (pref === 'system' && window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches) {
            return 'dark';
        }
        return 'light';
    }

    function onColorFor(hex: string): string {
        const n = parseInt(hex.slice(1), 16);
        const r = (n >> 16) & 255;
        const g = (n >> 8) & 255;
        const b = n & 255;
        const lum = (0.299 * r + 0.587 * g + 0.114 * b) / 255;
        return lum > 0.62 ? '#151516' : '#ffffff';
    }

    function mixHex(hex: string, target: number[], t: number): string {
        const n = parseInt(hex.slice(1), 16);
        const r = Math.round(((n >> 16) & 255) * (1 - t) + target[0] * t);
        const g = Math.round(((n >> 8) & 255) * (1 - t) + target[1] * t);
        const b = Math.round((n & 255) * (1 - t) + target[2] * t);
        return '#' + [r, g, b].map(function (v) { return Math.max(0, Math.min(255, v)).toString(16).padStart(2, '0'); }).join('');
    }

    const customVars = ['--c-primary', '--c-primary-deep', '--c-primary-press', '--c-primary-soft', '--c-primary-bg', '--ui-on-primary'];

    function applyPalette(palette: string, customHex?: string) {
        const pal = palette || 'mono';
        const hex = (customHex || '').trim().toLowerCase();
        docEl.dataset.uiPalette = pal;
        if (pal === 'custom' && hexRe.test(hex)) {
            const dark = current() === 'dark';
            docEl.dataset.customPrimary = hex;
            docEl.style.setProperty('--c-primary', hex);
            docEl.style.setProperty('--c-primary-deep', mixHex(hex, dark ? [255, 255, 255] : [0, 0, 0], 0.18));
            docEl.style.setProperty('--c-primary-press', mixHex(hex, dark ? [255, 255, 255] : [0, 0, 0], 0.30));
            docEl.style.setProperty('--c-primary-soft', mixHex(hex, dark ? [0, 0, 0] : [255, 255, 255], 0.28));
            docEl.style.setProperty('--c-primary-bg', mixHex(hex, dark ? [24, 26, 30] : [255, 255, 255], 0.86));
            docEl.style.setProperty('--ui-on-primary', onColorFor(hex));
        } else {
            customVars.forEach(function (name) { docEl.style.removeProperty(name); });
            if (hexRe.test(hex)) {
                docEl.dataset.customPrimary = hex;
            }
        }
        window.dispatchEvent(new Event('wb:theme-change'));
    }

    function sync() {
        document.querySelectorAll<HTMLElement>(controls).forEach(function (button) {
            button.setAttribute('aria-pressed', String(current() === 'dark'));
            button.dataset.themeState = current();
        });
    }

    function render(value: string | null) {
        const mode = value === 'dark' ? 'dark' : value === 'light' ? 'light' : resolveSystemDefault();
        const changed = docEl.dataset.theme !== mode;
        docEl.dataset.theme = mode;
        if (changed && docEl.dataset.uiPalette === 'custom') {
            applyPalette('custom', docEl.dataset.customPrimary || '');
        }
        sync();
        if (changed) window.dispatchEvent(new Event('wb:theme-change'));
    }

    function restore() {
        let saved: string | null = null;
        try { saved = localStorage.getItem(key); } catch { saved = null; }
        render(saved);
    }

    function apply(value: string) {
        render(value);
        try { localStorage.setItem(key, current()); } catch { /* 仅本页生效 */ }
    }

    (ui as any).theme = { current, apply, applyPalette, resolveMode: render };
    applyPalette(docEl.dataset.uiPalette || 'mono', docEl.dataset.customPrimary || '');
    restore();

    document.addEventListener('DOMContentLoaded', sync, { once: true });
    document.addEventListener('click', function (event) {
        const button = event.target instanceof Element && event.target.closest(controls);
        if (button) apply(current() === 'dark' ? 'light' : 'dark');
    });
    window.addEventListener('storage', function (event) {
        if (event.key === key || event.key === null) restore();
    });
    window.addEventListener('pageshow', function (event) {
        if (event.persisted) restore();
    });

    var script = document.currentScript as HTMLScriptElement | null;
    if (!script || !script.hasAttribute('data-list-view-boot')) return;
    var mode = 'list';
    try {
        var saved = localStorage.getItem('admin_list_view');
        if (saved === 'cards' || saved === 'list') {
            mode = saved;
        } else if (window.matchMedia('(max-width: 720px)').matches) {
            mode = 'cards';
        }
    } catch (e) {
        if (window.matchMedia('(max-width: 720px)').matches) mode = 'cards';
    }
    docEl.classList.add(mode === 'cards' ? 'admin-list-view-cards' : 'admin-list-view-list');
})(window as WBUIGlobalHost);
