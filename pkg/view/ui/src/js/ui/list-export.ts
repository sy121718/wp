// 首次点击导出按钮时才构造字段选择及筛选范围对话框。
(function () {
    function checkedItemIDs(card: HTMLElement): string[] {
        var out: string[] = [];
        Array.prototype.forEach.call(card.querySelectorAll<HTMLInputElement>('input[type="checkbox"][data-check-item]:checked'), function (cb: HTMLInputElement) {
            if (!cb.disabled && cb.value) { out.push(cb.value); }
        });
        return out;
    }

    function filterFormForCard(card: HTMLElement): HTMLFormElement | null {
        var prev = card.previousElementSibling;
        while (prev) {
            if (prev.matches && prev.matches('.filter-card')) {
                var f = prev.querySelector<HTMLFormElement>('form');
                if (f) { return f; }
            }
            prev = prev.previousElementSibling;
        }
        return document.querySelector<HTMLFormElement>('.filter-card form');
    }

    function openExportDialog(card: HTMLElement) {
        const template = card.querySelector<HTMLTemplateElement>('template[data-export-url]');
        const exportURL = template?.dataset.exportUrl?.trim();
        const dlg = template?.content.querySelector('dialog')?.cloneNode(true) as HTMLDialogElement | undefined;
        const form = dlg?.querySelector('form');
        const errEl = dlg?.querySelector<HTMLElement>('[data-export-err]');
        if (!template || !dlg || !form || !errEl || !exportURL || document.querySelector('dialog.export-dialog[open]')) return;
        var selectedIDs = checkedItemIDs(card);
        var filterForm = filterFormForCard(card);
        var ignoredFilterKeys: Record<string, boolean> = { project: true, projectId: true, limit: true, page: true, offset: true, size: true, preset: true };
        var hasActiveFilter = false;
        if (filterForm && typeof FormData === 'function') {
            new FormData(filterForm).forEach(function (val, key) {
                if (ignoredFilterKeys[key]) { return; }
                if (typeof val === 'string' && val.trim() !== '') {
                    hasActiveFilter = true;
                }
            });
        }
        var defaultScope = selectedIDs.length > 0 ? 'selected' : (hasActiveFilter ? 'filtered' : 'all');

        const count = dlg.querySelector('[data-export-count]');
        if (count) count.textContent = String(selectedIDs.length);
        const hint = dlg.querySelector('.export-scope-hint');
        dlg.querySelectorAll<HTMLInputElement>('input[name="exportScope"]').forEach(input => {
            if ((input.value === 'filtered' && !hasActiveFilter) || (input.value === 'selected' && !selectedIDs.length)) {
                input.closest('label')?.remove();
                return;
            }
            const updateHint = () => {
                if (hint && input.checked) hint.textContent = input.dataset.hint || '';
            };
            input.checked = input.value === defaultScope;
            updateHint();
            input.addEventListener('change', updateHint);
        });
        const fields = dlg.querySelectorAll<HTMLInputElement>('input[name="exportField"]');
        dlg.addEventListener('click', event => {
            const target = event.target;
            if (!(target instanceof Element)) return;
            if (target === dlg || target.closest('[data-export-close]')) dlg.close();
            const toggle = target.closest('[data-export-all],[data-export-none]');
            if (!toggle) return;
            const checked = toggle.hasAttribute('data-export-all');
            fields.forEach(field => { field.checked = checked; });
            if (checked) errEl.hidden = true;
        });
        dlg.addEventListener('close', () => dlg.remove(), { once: true });
        form.addEventListener('submit', ev => {
            ev.preventDefault();
            if (!card.isConnected || !template.isConnected) { dlg.close(); return; }
            const pickedFields = Array.from(fields).filter(field => field.checked).map(field => field.value);
            if (!pickedFields.length) {
                errEl.hidden = false;
                return;
            }
            var formatEl = dlg.querySelector<HTMLInputElement>('input[name="exportFormat"]:checked');
            var format = formatEl ? formatEl.value : 'xlsx';
            var scopeEl = dlg.querySelector<HTMLInputElement>('input[name="exportScope"]:checked');
            var scope = scopeEl ? scopeEl.value : 'all';

            var params = new URLSearchParams();

            var scopeKeySet: Record<string, boolean> = { project: true, projectId: true };
            if (filterForm && typeof FormData === 'function') {
                new FormData(filterForm).forEach(function (val, key) {
                    if (typeof val !== 'string' || val.trim() === '') { return; }
                    if (scope === 'filtered' || scopeKeySet[key]) {
                        params.append(key, val);
                    }
                });
            }
            // 补齐工程参数（若不在筛选表单中，沿用当前 URL query）。
            var curQS = new URLSearchParams(window.location.search || '');
            ['project', 'projectId'].forEach(function (k) {
                if (!params.has(k) && curQS.get(k)) {
                    params.set(k, String(curQS.get(k)));
                }
            });
            params.set('format', format);
            params.set('fields', pickedFields.join(','));
            if (scope === 'selected') {
                selectedIDs.forEach(function (id) {
                    params.append('ids', id);
                });
            }
            var sep = exportURL.indexOf('?') >= 0 ? '&' : '?';
            var dl = document.createElement('a');
            dl.href = exportURL + sep + params.toString();
            dl.setAttribute('download', '');
            dl.hidden = true;
            document.body.appendChild(dl);
            dl.click();
            if (dl.parentNode) { dl.parentNode.removeChild(dl); }
            dlg.close();
        });

        document.body.appendChild(dlg);
        dlg.showModal();
    }

    document.addEventListener('click', function (ev) {
        var t = ev.target as Element | null;
        var btn = t && typeof t.closest === 'function' ? t.closest<HTMLElement>('[data-list-export]') : null;
        if (!btn) { return; }
        var card = btn.closest<HTMLElement>('.list-card');
        if (card) { openExportDialog(card); }
    });
})();
