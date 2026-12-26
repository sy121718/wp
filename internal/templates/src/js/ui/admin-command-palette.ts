// admin-command-palette.ts — 后台 Ctrl/⌘+K 全局命令面板。
interface CommandItem {
    id?: number;
    title: string;
    zh?: string;
    en?: string;
    path?: string;
    group?: string;
    children?: CommandItem[];
}
interface PaletteEntry {
    title: string;
    zh: string;
    en: string;
    path: string;
    group: string;
}
(function () {
    'use strict';
    var RECENT_KEY = 'admin_command_recent';
    var RECENT_MAX = 8;
    (window.WBUI as WBUIRuntime).registerControl<HTMLDialogElement>('#admin-command-palette', 'CommandPalette', (dlg, signal) => {
        const inp = dlg.querySelector<HTMLInputElement>('#admin-command-input')!;
        const lst = dlg.querySelector<HTMLElement>('#admin-command-list')!;
        const empty = dlg.querySelector<HTMLElement>('#admin-command-empty');
        if (!inp || !lst) return;

        var entries: PaletteEntry[] = [];
        function flatten(items: CommandItem[], group: string): void {
            items.forEach(function (item) {
                var g = group || item.zh || item.title || '';
                if (item.path) {
                    entries.push({
                        title: item.title || item.zh || item.path,
                        zh: item.zh || item.title || '',
                        en: item.en || item.title || '',
                        path: item.path,
                        group: g,
                    });
                }
                if (item.children && item.children.length) flatten(item.children, g);
            });
        }
        try {
            var raw = document.getElementById('admin-command-data');
            flatten(raw && raw.textContent ? JSON.parse(raw.textContent) as CommandItem[] : [], '');
        } catch (e) { entries = []; }

        function readRecent(): string[] {
            try {
                var v = JSON.parse(localStorage.getItem(RECENT_KEY) || '[]');
                return Array.isArray(v) ? v.filter(function (x) { return typeof x === 'string'; }).slice(0, RECENT_MAX) : [];
            } catch (e) { return []; }
        }
        function saveRecent(path: string): void {
            var next = [path].concat(readRecent().filter(function (p) { return p !== path; })).slice(0, RECENT_MAX);
            try { localStorage.setItem(RECENT_KEY, JSON.stringify(next)); } catch (e) { /* 存储不可用时忽略 */ }
        }
        function fuzzy(text: string, query: string): boolean {
            var t = text.toLowerCase();
            var q = query.toLowerCase();
            if (!q) return true;
            if (t.indexOf(q) >= 0) return true;
            var pos = 0;
            for (var i = 0; i < q.length; i++) {
                pos = t.indexOf(q.charAt(i), pos);
                if (pos < 0) return false;
                pos++;
            }
            return true;
        }
        var filtered: PaletteEntry[] = [];
        var active = 0;
        function render(): void {
            var query = inp.value.trim();
            var pool = entries.slice();
            if (!query) {
                var recent = readRecent();
                pool.sort(function (a, b) {
                    var ai = recent.indexOf(a.path), bi = recent.indexOf(b.path);
                    if (ai >= 0 && bi >= 0) return ai - bi;
                    if (ai >= 0) return -1;
                    if (bi >= 0) return 1;
                    return 0;
                });
            } else {
                pool = pool.map(function (e, i) {
                    var score = -1;
                    if (fuzzy(e.title, query) || fuzzy(e.zh, query) || fuzzy(e.en, query) || fuzzy(e.path, query) || fuzzy(e.group, query)) {
                        score = e.path.toLowerCase().indexOf(query.toLowerCase()) === 0 ? 0 : 1;
                    }
                    return { e: e, i: i, score: score };
                }).filter(function (x) { return x.score >= 0; }).sort(function (a, b) {
                    return a.score - b.score || a.i - b.i;
                }).map(function (x) { return x.e; });
            }
            filtered = pool.slice(0, 40);
            active = Math.min(active, Math.max(0, filtered.length - 1));
            lst.innerHTML = '';
            filtered.forEach(function (e, idx) {
                var btn = document.createElement('button');
                btn.type = 'button';
                btn.className = 'admin-command-item' + (idx === active ? ' is-active' : '');
                btn.setAttribute('role', 'option');
                btn.setAttribute('aria-selected', idx === active ? 'true' : 'false');
                btn.dataset.path = e.path;
                var title = document.createElement('span');
                title.className = 'admin-command-item-title';
                title.textContent = e.title;
                var meta = document.createElement('span');
                meta.className = 'admin-command-item-meta';
                meta.textContent = (e.group ? e.group + ' · ' : '') + e.path;
                btn.appendChild(title); btn.appendChild(meta);
                lst.appendChild(btn);
            });
            if (empty) empty.hidden = filtered.length !== 0;
        }
        function isSafeSameOriginPath(raw: string): boolean {
            if (!raw || raw.startsWith('//')) return false;
            try {
                var u = new URL(raw, location.href);
                return u.origin === location.origin && (u.protocol === 'http:' || u.protocol === 'https:');
            } catch (_e) {
                return false;
            }
        }
        function go(path: string): void {
            if (!isSafeSameOriginPath(path)) {
                if (!/^https?:\/\//i.test(path) || !entries.some(function (item) { return item.path === path; })) return;
                window.open(path, '_blank', 'noopener,noreferrer');
                dlg.close();
                return;
            }
            saveRecent(path);
            if (dlg && dlg.open) dlg.close();
            location.href = path;
        }
        function move(delta: number): void {
            if (!filtered.length) return;
            const previous = lst.children[active];
            previous.classList.remove('is-active');
            previous.setAttribute('aria-selected', 'false');
            active = (active + delta + filtered.length) % filtered.length;
            const current = lst.children[active];
            current.classList.add('is-active');
            current.setAttribute('aria-selected', 'true');
            if (current && current.scrollIntoView) current.scrollIntoView({ block: 'nearest' });
        }
        function openPalette(): void {
            if (typeof dlg.showModal === 'function') {
                if (!dlg.open) dlg.showModal();
            } else {
                dlg.setAttribute('open', '');
            }
            inp.value = '';
            active = 0;
            render();
            inp.focus();
        }
        function closePalette(): void {
            if (typeof dlg.close === 'function') { if (dlg.open) dlg.close(); }
            else dlg.removeAttribute('open');
        }
        dlg.addEventListener('command:open', openPalette, { signal });
        dlg.addEventListener('keydown', function (e) {
            if (e.isComposing) return;
            if (!dlg.open) return;
            if (e.key === 'ArrowDown') { e.preventDefault(); move(1); }
            else if (e.key === 'ArrowUp') { e.preventDefault(); move(-1); }
            else if (e.key === 'Enter') {
                e.preventDefault();
                if (filtered[active]) go(filtered[active].path);
            } else if (e.key === 'Escape') { e.preventDefault(); closePalette(); }
        }, { signal });
        inp.addEventListener('input', function () { active = 0; render(); }, { signal });
        dlg.addEventListener('click', function (e) {
            if (e.target === dlg) closePalette();
            const item = e.target instanceof Element && e.target.closest('.admin-command-item');
            if (item && lst.contains(item)) {
                const entry = filtered[Array.prototype.indexOf.call(lst.children, item)];
                if (entry) go(entry.path);
            }
        }, { signal });
    });
})();
