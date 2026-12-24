import type { EditorMeta } from '../../../../../pkg/builder/editor/src/js/editor/contracts.ts';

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

    function isJSONResponse(r: Response): boolean {
        var ct = r.headers && typeof r.headers.get === 'function' ? (r.headers.get('content-type') || '') : '';
        return ct === '' || ct.toLowerCase().indexOf('application/json') !== -1;
    }

    function isRecord(value: unknown): value is Record<string, unknown> {
        return value !== null && typeof value === 'object' && !Array.isArray(value);
    }

    function search(q: string, ids?: string[]): Promise<EntityHit[]> {
        var bodyJSON: string;
        if (meta.entityType === 'product') {
            type ProductEndpoint = WPBrowserEndpoints['POST /workbench/product-search'];
            bodyJSON = JSON.stringify({ q: q, limit: 12, ids: ids || [], projectId: meta.projectId || '' } satisfies ProductEndpoint['input']);
        } else {
            type ArticleEndpoint = WPBrowserEndpoints['POST /workbench/article-search'];
            bodyJSON = JSON.stringify({ q: q, limit: 12, ids: ids || [], projectId: meta.projectId || '' } satisfies ArticleEndpoint['input']);
        }
        return fetch(endpoint, {
            method: 'POST',
            credentials: 'same-origin',
            redirect: 'error',
            headers: csrfHeaders({ 'Content-Type': 'application/json', Accept: 'application/json' }),
            body: bodyJSON
        })
            .then(function (r: Response): Promise<unknown> {
                if (!r.ok || !isJSONResponse(r)) return Promise.resolve(null);
                return r.json().catch(function () { return null; });
            })
            .then(function (raw: unknown): EntityHit[] {
                if (!isRecord(raw)) return [];
                var code = raw['code'];
                if (code !== undefined && (typeof code !== 'number' || code >= 400)) return [];
                var rows = raw['data'];
                if (!Array.isArray(rows)) return [];
                var hits: EntityHit[] = [];
                for (var i = 0; i < rows.length; i++) {
                    var row: unknown = rows[i];
                    if (!isRecord(row) || typeof row['id'] !== 'string' || !row['id']) continue;
                    var primary = meta.entityType === 'product' ? row['name'] : row['title'];
                    var label = typeof primary === 'string' && primary
                        ? primary
                        : (typeof row['slug'] === 'string' && row['slug'] ? row['slug'] : row['id']);
                    hits.push({ id: row['id'], label: label });
                }
                return hits;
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
