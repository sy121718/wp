/* 翻译工作台：一键复制原文 / 单卡复制 / 套用记忆。
   三者都只改前端控件值，保存仍由 #l10n-batch-form 的原生提交完成 ——
   这里不发起任何写请求，也不碰 CSRF。html 槽位挂的是 Trix，值要经 editor API 灌入。 */
(function () {
    function targetOf(index: string): HTMLInputElement | HTMLTextAreaElement | null {
        return document.querySelector<HTMLInputElement | HTMLTextAreaElement>(
            '[data-l10n-target="' + index + '"]');
    }

    function trixOf(el: Element | null): { editor?: { loadHTML: (html: string) => void } } | null {
        if (!el || !el.id) return null;
        return document.querySelector('trix-editor[input="' + el.id + '"]') as unknown as
            { editor?: { loadHTML: (html: string) => void } } | null;
    }

    function markDirty(from: Element | null) {
        var root = (from && from.closest('#l10n-slots')) || document.getElementById('l10n-slots');
        if (!root) return;
        var hint = root.querySelector<HTMLElement>('[data-l10n-dirty-hint]');
        if (hint) hint.hidden = false;
        var bar = root.querySelector<HTMLElement>('.l10n-sheet-foot');
        if (bar) bar.classList.add('is-dirty');
    }

    function applyFilter(btn: HTMLElement) {
        var filter = btn.getAttribute('data-l10n-filter') || 'all';
        var root = btn.closest('#l10n-slots') || document;
        Array.prototype.forEach.call(root.querySelectorAll<HTMLElement>('[data-l10n-filter]'), function (b: HTMLElement) {
            var active = b === btn;
            b.classList.toggle('is-active', active);
            b.setAttribute('aria-pressed', active ? 'true' : 'false');
        });
        Array.prototype.forEach.call(root.querySelectorAll<HTMLElement>('.l10n-row[data-l10n-state]'), function (row: HTMLElement) {
            var state = row.getAttribute('data-l10n-state') || '';
            if (filter === 'all') row.hidden = false;
            else if (filter === 'synced') row.hidden = state !== 'synced';
            else row.hidden = state === 'synced';
        });
    }

    function fillSlot(index: string, text: string) {
        var target = targetOf(index);
        var trix = trixOf(target);
        if (trix && trix.editor) {
            trix.editor.loadHTML(text);
            markDirty(target);
            return;
        }
        if (target) {
            target.value = text;
            markDirty(target);
        }
    }

    function sourceTextOf(index: string): string {
        var source = document.querySelector('[data-l10n-source="' + index + '"]');
        return source ? (source.textContent || '') : '';
    }

    document.addEventListener('input', function (e) {
        var el = e.target as Element | null;
        if (el && el.matches('[data-l10n-target]')) markDirty(el);
    });

    document.addEventListener('trix-change', function (e) {
        var el = e.target as Element | null;
        if (el && el.closest('.l10n-row')) markDirty(el);
    });

    document.addEventListener('click', function (e) {
        var el = e.target as HTMLElement;
        var filterBtn = el.closest<HTMLElement>('[data-l10n-filter]');
        if (filterBtn) {
            applyFilter(filterBtn);
            return;
        }
        var one = el.closest<HTMLElement>('[data-l10n-copy-slot]');
        if (one) {
            var idx = one.getAttribute('data-l10n-copy-slot') || '';
            fillSlot(idx, sourceTextOf(idx));
            return;
        }
        var tm = el.closest<HTMLElement>('[data-l10n-tm-slot]');
        if (tm) {
            var tmIdx = tm.getAttribute('data-l10n-tm-slot') || '';
            fillSlot(tmIdx, tm.getAttribute('data-l10n-tm-text') || '');
            return;
        }
        var all = el.closest<HTMLElement>('[data-l10n-copy-all]');
        if (all) {
            Array.prototype.forEach.call(
                document.querySelectorAll<HTMLElement>('[data-l10n-source]'),
                function (node: HTMLElement) {
                    var i = node.getAttribute('data-l10n-source') || '';
                    fillSlot(i, node.textContent || '');
                });
        }
    });
})();
