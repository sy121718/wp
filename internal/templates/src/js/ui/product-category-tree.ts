/* 分类父级候选搜索。搜索只消费JSON，选择与展示留在前端。 */
(function () {
    'use strict';

    const path = '/api/product/category/parents';
    type Endpoint = WPBrowserEndpoints[`GET ${typeof path}`];


    type Category = Pick<NonNullable<NonNullable<Endpoint['data']>[number]>, 'id' | 'name' | 'depth'>;
    function category(v: unknown): v is Category | null {
        return v === null || (typeof v === 'object' && 'id' in v && typeof v.id === 'string' &&
            'name' in v && typeof v.name === 'string' && 'depth' in v && Number.isSafeInteger(v.depth));
    }

    // 一次搜索的在途状态：定时器与中止控制器。
    interface SearchState {
        timer: number | null;
        abort: AbortController | null;
    }

    var searches = new WeakMap<Element, SearchState>();

    // elementOf 事件目标收窄：只有 Element 才有 closest / matches。
    function elementOf(target: EventTarget | null): Element | null {
        return target instanceof Element ? target : null;
    }

    function searchParents(input: HTMLInputElement) {
        // 标记一定挂在触发器上；取不到时后续原样抛错（保持原行为）。
        var picker = input.closest('[data-category-parent-picker]') as Element;
        var previous = searches.get(picker);
        if (previous) { clearTimeout(previous.timer ?? undefined); if (previous.abort) previous.abort.abort(); }
        var state: SearchState = {timer: null, abort: null};
        searches.set(picker, state);
        var results = picker.querySelector('[data-category-parent-results]') as Element;
        results.replaceChildren();
        state.timer = setTimeout(function () {
            state.abort = new AbortController();
            var query = new URLSearchParams({project: picker.getAttribute('data-category-project') || '', keyword: input.value, page: '1', size: '50'} satisfies Endpoint['input']);
            fetch(path + '?' + query.toString(), {credentials: 'same-origin', redirect: 'error', signal: state.abort.signal, headers: {'Accept': 'application/json'}})
                .then(function (response) {
                    return (window as WBUIGlobalHost).WBUI!.writeBase!.readJSON(response).then(function (payload) {
                        if (!response.ok || payload.code >= 400) {
                            var error = new Error(typeof payload.message === 'string' ? payload.message : '') as Error & { productReadMessage?: boolean };
                            error.productReadMessage = true;
                            throw error;
                        }
                        if (payload.data === null) return [];
                        if (!Array.isArray(payload.data) || !payload.data.every(category)) throw new Error();
                        return payload.data;
                    });
                }).then(function (categories) {
                    if (searches.get(picker) !== state || !picker.isConnected) return;
                    var own = (picker.closest('form') as Element).querySelector<HTMLInputElement>('[name="id"]');
                    categories.forEach(function (category) {
                        if (!category) return;
                        // 自身不可被选作父级；循环与工程边界仍由后端校验。
                        if (own && own.value === category.id) return;
                        var choice = document.createElement('button');
                        choice.type = 'button'; choice.className = 'btn btn-sm';
                        choice.setAttribute('data-category-parent-choice', category.id);
                        choice.textContent = '　'.repeat(Math.max(0, Math.min(32, category.depth || 0))) + category.name;
                        results.appendChild(choice);
                    });
                    if (!results.children.length) results.textContent = picker.getAttribute('data-category-empty');
                }).catch(function (error) {
                    if (error.name !== 'AbortError' && searches.get(picker) === state && picker.isConnected) results.textContent = error.productReadMessage && error.message || picker.getAttribute('data-category-failed');
                });
        }, 180);
    }
    function searchEvent(event: Event) {
        var target = elementOf(event.target);
        if (target && target.matches('[data-category-parent-search]')) searchParents(target as HTMLInputElement);
    }
    document.addEventListener('input', searchEvent);
    document.addEventListener('search', searchEvent);
    document.addEventListener('click', function (event) {
        var target = elementOf(event.target);
        var choice = target && target.closest('[data-category-parent-choice]');
        if (!choice) return;
        var picker = choice.closest('[data-category-parent-picker]') as Element;
        var select = picker.querySelector<HTMLSelectElement>('[data-category-parent-select]');
        if (!select) return;
        var id = choice.getAttribute('data-category-parent-choice');
        var own = (picker.closest('form') as Element).querySelector<HTMLInputElement>('[name="id"]');
        if (own && own.value === id) return;
        var option = Array.from(select.options).find(function (entry) { return entry.value === id; });
        if (!option) {
            option = new Option(choice.textContent as string, id as string);
            select.add(option);
        }
        select.value = id as string;
        select.dispatchEvent(new Event('change', { bubbles: true }));
    });
})();
