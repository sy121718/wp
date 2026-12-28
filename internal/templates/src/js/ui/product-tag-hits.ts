/* 标签命中列表和分页只消费一个JSON结果，计数与行数据保持同一口径。 */
(function (global: WBUIGlobalHost) {
    'use strict';

    // 接口返回的分页数据（计数与行数据同一口径）。
    const path = '/api/product/tag/products';
    type Endpoint = WPBrowserEndpoints[`GET ${typeof path}`];


    type Result = NonNullable<Endpoint['data']>;
    type Row = Pick<NonNullable<NonNullable<Result['items']>[number]>, 'name' | 'slug' | 'status'>;
    type TagData = Pick<Result, 'tagId' | 'tagName' | 'total'> & {
        items: (Row | null)[] | null;
        pagination: Pick<Result['pagination'], 'Start' | 'End' | 'Total' | 'Limit' | 'HasPrev' | 'HasNext' | 'PrevPage' | 'NextPage'>;
    };
    function validTag(v: unknown, id: string): v is TagData {
        if (!v || typeof v !== 'object' || !('tagId' in v) || v.tagId !== id ||
            !('tagName' in v) || typeof v.tagName !== 'string' || !('total' in v) || !Number.isSafeInteger(v.total) ||
            !('items' in v) || (v.items !== null && (!Array.isArray(v.items) || !v.items.every(row => row === null ||
                (row && typeof row.name === 'string' && typeof row.slug === 'string' && typeof row.status === 'string')))) ||
            !('pagination' in v) || !v.pagination || typeof v.pagination !== 'object') return false;
        const pg = v.pagination;
        return 'Start' in pg && 'End' in pg && 'Total' in pg && 'Limit' in pg &&
            [pg.Start, pg.End, pg.Total, pg.Limit].every(Number.isSafeInteger) &&
            'HasPrev' in pg && typeof pg.HasPrev === 'boolean' && 'HasNext' in pg && typeof pg.HasNext === 'boolean' &&
            'PrevPage' in pg && Number.isSafeInteger(pg.PrevPage) &&
            'NextPage' in pg && Number.isSafeInteger(pg.NextPage);
    }

    // 当前请求状态：分页参数、请求代数与中止器。
    interface TagState {
        id: string;
        project: string;
        paging?: TagData["pagination"];
        size: number;
        abort: AbortController;
    }

    // 读取失败的错误由本文件附加可读文案标记。
    interface TagError extends Error {
        productReadMessage?: boolean;
    }

    var active: TagState | null = null;
    function text(root: ParentNode, selector: string, value: unknown) { (root.querySelector(selector) as HTMLElement).textContent = value == null ? '' : String(value); }
    function render(panel: HTMLElement, data: TagData, state: TagState) {
        text(panel, '[data-tag-name]', data.tagName);
        text(panel, '[data-tag-total]', (panel.getAttribute('data-hit-text') as string).replace(/\{count\}/g, String(data.total)));
        const rows = panel.querySelector<HTMLElement>('[data-tag-rows] tbody')!;
        const empty = panel.querySelector<HTMLTemplateElement>('[data-tag-empty]')!;
        rows.replaceChildren(empty);
        var items = data.items || [];
        items.forEach(function (product) {
            if (!product) return;
            var row = panel.querySelector<HTMLTemplateElement>('[data-tag-row]')!.content.cloneNode(true) as DocumentFragment;
            text(row, '[data-tag-product-name]', product.name);
            text(row, '[data-tag-product-slug]', product.slug || '—');
            text(row, '[data-tag-product-status]', product.status);
            rows.appendChild(row);
        });
        if (!items.length) rows.appendChild(empty.content.cloneNode(true));
        var pg = data.pagination;
        var values = [pg.Total, pg.Start, pg.End];
        text(panel, '[data-tag-page-info]', (panel.getAttribute('data-page-info') as string).replace(/%s/g, function () { return String(values.shift()); }));
        (panel.querySelector('[data-tag-page="prev"]') as HTMLButtonElement).disabled = !pg.HasPrev;
        (panel.querySelector('[data-tag-page="next"]') as HTMLButtonElement).disabled = !pg.HasNext;
        state.paging = pg;
        state.size = pg.Limit;
        var trigger = document.getElementById('tag-hit-count-' + data.tagId);
        if (trigger) trigger.textContent = (panel.getAttribute('data-count-text') as string).replace(/\{count\}/g, String(data.total));
        (panel.querySelector('[data-tag-result]') as HTMLElement).hidden = false;
    }
    function load(id: string, project: string, page: number, size?: number) {
        const panel = document.querySelector<HTMLElement>('[data-product-tag-panel]');
        if (!panel || !Number.isSafeInteger(page) || (size !== undefined && !Number.isSafeInteger(size))) return;
        if (active) active.abort.abort();
        var state: TagState = {id: id, project: project, size: size || 20, abort: new AbortController()};
        active = state;
        panel.hidden = false;
        panel.setAttribute('aria-busy', 'true');
        (panel.querySelector('[data-tag-result]') as HTMLElement).hidden = true;
        var status = panel.querySelector<HTMLElement>('[data-tag-status]')!;
        status.hidden = true;
        var query = new URLSearchParams({id: id, projectId: project, page: `${BigInt(page)}`, size: `${BigInt(state.size)}`} satisfies Endpoint['input']);
        fetch(path + '?' + query.toString(), {credentials: 'same-origin', redirect: 'error', signal: state.abort.signal, headers: {'Accept': 'application/json'}})
            .then(function (response) {
                return global.WBUI!.writeBase!.readJSON(response).then(function (payload) {
                    if (!response.ok || payload.code >= 400) {
                        var error = new Error(typeof payload.message === 'string' ? payload.message : '') as TagError;
                        error.productReadMessage = true;
                        throw error;
                    }
                    if (!validTag(payload.data, id)) throw new Error();
                    return payload.data;
                });
            }).then(function (data) {
                if (active === state && panel.isConnected) render(panel, data, state);
            }).catch(function (error) {
                if (error.name === 'AbortError' || active !== state || !panel.isConnected) return;
                status.textContent = error.productReadMessage && error.message || panel.getAttribute('data-failed');
                status.hidden = false;
            }).finally(function () { if (active === state) panel.removeAttribute('aria-busy'); });
    }
    document.addEventListener('click', function (event) {
        var target = event.target as Element;
        var trigger = target.closest('[data-product-tag-hits]');
        if (trigger) { load(trigger.getAttribute('data-product-tag-hits') as string, trigger.getAttribute('data-project-id') as string, 1, 20); return; }
        var next = target.closest('[data-tag-page]') as HTMLButtonElement | null;
        if (next && active?.paging && !next.disabled) {
            var targetPage = next.dataset.tagPage === 'prev' ? active.paging.PrevPage : active.paging.NextPage;
            load(active.id, active.project, targetPage, active.size);
        }
    });
    (global.WBUI as WBUIRuntime).productTagHits = {render: render};
})(window as WBUIGlobalHost);
