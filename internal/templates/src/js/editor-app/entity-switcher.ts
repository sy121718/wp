import type { EditorMeta } from '../../../../../pkg/builder/editor/src/js/editor/contracts.js';

interface EntityHit {
    id: string;
    label: string;
}

type CsrfHeadersFn = (extra?: Record<string, string>) => Record<string, string>;

export function initTemplateEntitySwitcher(meta: EditorMeta, csrfHeaders: CsrfHeadersFn): void {
    var root = document.getElementById('wb-entity-switcher');
    var input = document.getElementById('wb-entity-switcher-input') as HTMLInputElement | null;
    var list = document.getElementById('wb-entity-switcher-list');
    if (!root || !input || !list) return;

    if (meta.saveBase !== 'template' || meta.noEntity) return;
    if (meta.entityType !== 'product' && meta.entityType !== 'article') return;

    root.hidden = false;
    var emptyText = root.getAttribute('data-empty-text') || '暂无匹配结果';
    var endpoint = meta.entityType === 'product' ? '/workbench/product-search' : '/workbench/article-search';
    var timer: number | undefined;
    var lastSeq = 0;

    function search(q: string, ids?: string[]): Promise<EntityHit[]> {
        var payload: Record<string, unknown> = { q: q, limit: 12, ids: ids || [] };
        if (meta.entityType === 'product') payload.projectId = meta.projectId || '';
        return fetch(endpoint, {
            method: 'POST',
            credentials: 'same-origin',
            headers: csrfHeaders({ 'Content-Type': 'application/json' }),
            body: JSON.stringify(payload)
        })
            .then(function (r: Response) { return r.json(); })
            .then(function (j: { code?: number; data?: Array<{ id?: string; name?: string; title?: string; slug?: string }> } | null) {
                if (!j || (j.code && j.code >= 400) || !Array.isArray(j.data)) return [];
                return j.data
                    .filter(function (row) { return !!(row && row.id); })
                    .map(function (row): EntityHit {
                        var title = String((meta.entityType === 'product' ? row.name : row.title) || row.slug || row.id);
                        return { id: String(row.id), label: title };
                    });
            })
            .catch(function (): EntityHit[] { return []; });
    }

    function applySelection(hit: EntityHit): void {
        meta.entityId = hit.id;
        input!.value = hit.label;
        list!.hidden = true;

        var previewLink = document.getElementById('wb-preview-link') as HTMLAnchorElement | null;
        if (previewLink) {
            try {
                var u = new URL(previewLink.getAttribute('href') || '', window.location.href);
                u.searchParams.set('entityId', hit.id);
                previewLink.setAttribute('href', u.pathname + u.search);
            } catch (_) { /* ignore */ }
        }
        try {
            var cur = new URL(window.location.href);
            cur.searchParams.set('entityId', hit.id);
            window.history.replaceState(null, '', cur.pathname + cur.search + cur.hash);
        } catch (_) { /* ignore */ }

        if (window.__wb && typeof window.__wb.submitCanvas === 'function') {
            window.__wb.submitCanvas();
        }
    }

    function renderHits(hits: EntityHit[]): void {
        list!.innerHTML = '';
        if (hits.length === 0) {
            var empty = document.createElement('div');
            empty.className = 'wb-entity-switcher-empty';
            empty.textContent = emptyText;
            list!.appendChild(empty);
            list!.hidden = false;
            return;
        }
        hits.forEach(function (hit) {
            var btn = document.createElement('button');
            btn.type = 'button';
            btn.className = 'wb-entity-switcher-item' + (hit.id === meta.entityId ? ' is-active' : '');
            btn.textContent = hit.label;
            btn.addEventListener('click', function () { applySelection(hit); });
            list!.appendChild(btn);
        });
        list!.hidden = false;
    }

    function triggerSearch(): void {
        var seq = ++lastSeq;
        search(input!.value.trim()).then(function (hits) {
            if (seq !== lastSeq) return;
            renderHits(hits);
        });
    }

    if (meta.entityId) {
        search('', [meta.entityId]).then(function (hits) {
            if (hits.length > 0 && !input!.value) {
                input!.value = hits[0].label;
            }
        });
    }

    input.addEventListener('focus', function () { triggerSearch(); });
    input.addEventListener('input', function () {
        if (timer !== undefined) window.clearTimeout(timer);
        timer = window.setTimeout(triggerSearch, 240);
    });
    document.addEventListener('click', function (e: MouseEvent) {
        var target = e.target;
        if (target instanceof Node && !root!.contains(target)) {
            list!.hidden = true;
        }
    });
}
