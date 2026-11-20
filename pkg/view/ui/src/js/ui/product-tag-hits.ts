/* 标签命中列表和分页只消费一个JSON结果，计数与行数据保持同一口径。 */
(function (global: WBUIGlobalHost) {
    'use strict';

    // 商品行：接口按列表接口原样返回。
    interface TagItem {
        name?: string;
        slug?: string;
        status?: string;
    }

    // 接口返回的分页数据（计数与行数据同一口径）。
    interface TagData {
        tagName?: string;
        tagId?: string;
        total: number;
        page: number;
        pageSize: number;
        items: TagItem[];
    }

    // 当前请求状态：分页参数、请求代数与中止器。
    interface TagState {
        id: string;
        project: string;
        page: number;
        size: number;
        abort: AbortController;
    }

    // 读取失败的错误由本文件附加可读文案标记。
    interface TagError extends Error {
        productReadMessage?: boolean;
    }

    var active: TagState | null = null;
    function text(root: ParentNode, selector: string, value: unknown) { (root.querySelector(selector) as HTMLElement).textContent = value == null ? '' : String(value); }
    function render(panel: HTMLElement, rawData: unknown, rawState: unknown) {
        var data = rawData as TagData;
        var state = rawState as TagState;
        text(panel, '[data-tag-name]', data.tagName);
        text(panel, '[data-tag-total]', (panel.getAttribute('data-hit-text') as string).replace(/\{count\}/g, String(data.total)));
        var rows = panel.querySelector('[data-tag-rows]') as HTMLElement;
        rows.replaceChildren();
        data.items.forEach(function (product: TagItem) {
            var row = panel.querySelector<HTMLTemplateElement>('[data-tag-row]')!.content.cloneNode(true) as DocumentFragment;
            text(row, '[data-tag-product-name]', product.name);
            text(row, '[data-tag-product-slug]', product.slug || '—');
            text(row, '[data-tag-product-status]', product.status);
            rows.appendChild(row);
        });
        if (!data.items.length) rows.appendChild(panel.querySelector<HTMLTemplateElement>('[data-tag-empty]')!.content.cloneNode(true));
        var from = data.items.length > 0 ? (data.page - 1) * data.pageSize + 1 : 0;
        var to = data.items.length ? from + data.items.length - 1 : 0;
        var values = [data.total, from, to];
        text(panel, '[data-tag-page-info]', (panel.getAttribute('data-page-info') as string).replace(/%s/g, function () { return String(values.shift()); }));
        (panel.querySelector('[data-tag-page="-1"]') as HTMLButtonElement).disabled = data.page <= 1;
        (panel.querySelector('[data-tag-page="1"]') as HTMLButtonElement).disabled = data.page * data.pageSize >= data.total;
        state.page = data.page;
        state.size = data.pageSize;
        var trigger = document.getElementById('tag-hit-count-' + data.tagId);
        if (trigger) trigger.textContent = (panel.getAttribute('data-count-text') as string).replace(/\{count\}/g, String(data.total));
        (panel.querySelector('[data-tag-result]') as HTMLElement).hidden = false;
    }
    function load(id: string, project: string, page: number, size?: number) {
        const panel = document.querySelector<HTMLElement>('[data-product-tag-panel]');
        if (!panel) return;
        if (active) active.abort.abort();
        var state: TagState = {id: id, project: project, page: page, size: size || 20, abort: new AbortController()};
        active = state;
        panel.hidden = false;
        panel.setAttribute('aria-busy', 'true');
        (panel.querySelector('[data-tag-result]') as HTMLElement).hidden = true;
        var status = panel.querySelector<HTMLElement>('[data-tag-status]')!;
        status.hidden = true;
        var query = new URLSearchParams({id: id, projectId: project, page: String(page), size: String(state.size)});
        fetch('/api/product/tag/products?' + query.toString(), {credentials: 'same-origin', redirect: 'error', signal: state.abort.signal, headers: {'Accept': 'application/json'}})
            .then(function (response) {
                if (!(response.headers.get('content-type') || '').includes('application/json')) throw new Error(panel.getAttribute('data-failed') as string);
                return response.json().then(function (payload) {
                    if (!payload || typeof payload !== 'object' || typeof payload.code !== 'number') throw new Error();
                    if (!response.ok || payload.code >= 400) {
                        var error = new Error(typeof payload.message === 'string' ? payload.message : '') as TagError;
                        error.productReadMessage = true;
                        throw error;
                    }
                    if (!payload.data || !Array.isArray(payload.data.items)) throw new Error();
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
        if (next && active && !next.disabled) load(active.id, active.project, active.page + Number(next.getAttribute('data-tag-page')), active.size);
    });
    (global.WBUI as WBUIRuntime).productTagHits = {render: render};
})(window as WBUIGlobalHost);
