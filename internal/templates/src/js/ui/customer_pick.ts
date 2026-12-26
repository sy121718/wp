/* ui/customer_pick.js — 客户搜索选择器（把「手填访客 ID」换成按名字/邮箱搜）。
 *
 * 为什么需要它：会员归属页的筛选与手工指定原来是一个 <input name="userId">，
 * 运营得先知道内部 id 才能筛一个人 —— 这是把数据库主键当界面输入。
 *
 * 契约：真值仍是**隐藏域里那串 id**（name="userId"），表单收集逻辑一行都不用改；
 * 可见的搜索框只是 id 的视图。选项来自现成的 GET /api/customer/list?keyword=，
 * 会员模块不因此 import user（远程搜索走 HTTP，不走进程内跨模块调用）。
 *
 * 键盘：↓/↑ 移动、Enter 选中、Esc 收起；鼠标点击选中。搜索框清空即清掉已选 id。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = global.WBUI as WBUIRuntime | undefined;
    if (!WBUI) { return; }

    var SEARCH_URL = '/api/customer/list';
    var PAGE_SIZE = 8;
    var DEBOUNCE_MS = 250;

    interface CustomerHit {
        id: number;
        username?: string;
        email?: string;
        displayName?: string;
        nickname?: string;
    }

    function labelOf(hit: CustomerHit): string {
        var name = (hit.displayName || hit.nickname || hit.username || '').trim();
        var email = (hit.email || '').trim();
        if (name && email && name !== email) { return name + ' · ' + email; }
        return name || email || ('#' + hit.id);
    }

    function partsOf(root: HTMLElement) {
        return {
            value: root.querySelector<HTMLInputElement>('[data-customer-value]'),
            search: root.querySelector<HTMLInputElement>('[data-customer-search]'),
            results: root.querySelector<HTMLElement>('[data-customer-results]')
        };
    }

    function closeResults(results: HTMLElement | null) {
        if (!results) { return; }
        results.hidden = true;
        results.innerHTML = '';
    }

    function pick(root: HTMLElement, id: string, label: string) {
        var p = partsOf(root);
        if (p.value) { p.value.value = id; }
        if (p.search) { p.search.value = label; }
        closeResults(p.results);
        // 让宿主（如筛选表单的自动提交）能感知选择变化。
        root.dispatchEvent(new CustomEvent('wb:customer-picked', { bubbles: true, detail: { id: id } }));
    }

    function activeItem(results: HTMLElement): HTMLElement | null {
        return results.querySelector<HTMLElement>('[data-customer-hit][aria-selected="true"]');
    }

    function moveActive(results: HTMLElement, delta: number) {
        var hits = Array.prototype.slice.call(results.querySelectorAll<HTMLElement>('[data-customer-hit]')) as HTMLElement[];
        if (!hits.length) { return; }
        var current = activeItem(results);
        var index = current ? hits.indexOf(current) : -1;
        var next = index + delta;
        if (next < 0) { next = hits.length - 1; }
        if (next >= hits.length) { next = 0; }
        hits.forEach(function (hit) { hit.setAttribute('aria-selected', 'false'); });
        hits[next].setAttribute('aria-selected', 'true');
    }

    function renderResults(root: HTMLElement, hits: CustomerHit[], emptyLabel: string) {
        var results = partsOf(root).results;
        if (!results) { return; }
        var box: HTMLElement = results;
        box.innerHTML = '';
        if (!hits.length) {
            var empty = document.createElement('p');
            empty.className = 'hint';
            empty.textContent = emptyLabel;
            box.appendChild(empty);
            box.hidden = false;
            return;
        }
        hits.forEach(function (hit, i) {
            var item = document.createElement('button');
            item.type = 'button';
            item.className = 'wbs-option';
            item.setAttribute('data-customer-hit', String(hit.id));
            item.setAttribute('role', 'option');
            item.setAttribute('aria-selected', i === 0 ? 'true' : 'false');
            item.textContent = labelOf(hit);
            item.addEventListener('click', function () {
                pick(root, String(hit.id), labelOf(hit));
            });
            box.appendChild(item);
        });
        box.hidden = false;
    }

    function search(root: HTMLElement) {
        var p = partsOf(root);
        var keyword = (p.search ? p.search.value : '').trim();
        var emptyLabel = root.getAttribute('data-customer-empty') || '';
        var seq = String((parseInt(root.dataset.searchSeq || '0', 10) || 0) + 1);
        root.dataset.searchSeq = seq;
        if (!keyword) {
            closeResults(p.results);
            return;
        }
        var url = SEARCH_URL + '?keyword=' + encodeURIComponent(keyword) + '&limit=' + PAGE_SIZE;
        fetch(url, { headers: { Accept: 'application/json' }, credentials: 'same-origin' })
            .then(function (res) { return res.ok ? res.json() : null; })
            .then(function (body: unknown) {
                if (root.dataset.searchSeq !== seq) { return; }
                if (!body) { closeResults(p.results); return; }
                var payload = body as { data?: { list?: CustomerHit[] } };
                renderResults(root, (payload.data && payload.data.list) || [], emptyLabel);
            })
            .catch(function () {
                if (root.dataset.searchSeq !== seq) { return; }
                closeResults(p.results);
            });
    }

    WBUI.register(function (scope) {
        WBUI!.$$('[data-customer-pick]', scope).forEach(function (node) {
            var root = node as HTMLElement;
            if (!WBUI!.markOnce(root, 'CustomerPick')) { return; }
            var p = partsOf(root);
            if (!p.search || !p.value) { return; }
            // const 保住非空收窄：闭包里读 var 会让 TS 丢掉判断结果。
            const searchInput = p.search;
            const valueInput = p.value;
            var timer = 0;
            searchInput.addEventListener('input', function () {
                // 手改了文本就等于不再认同已选的 id：先清掉，避免「显示 A、提交 B」。
                valueInput.value = '';
                if (timer) { window.clearTimeout(timer); }
                timer = window.setTimeout(function () { search(root); }, DEBOUNCE_MS);
            });
            searchInput.addEventListener('keydown', function (e: KeyboardEvent) {
                var results = p.results;
                if (!results || results.hidden) {
                    if (e.key === 'ArrowDown') { search(root); }
                    return;
                }
                if (e.key === 'ArrowDown') { e.preventDefault(); moveActive(results, 1); return; }
                if (e.key === 'ArrowUp') { e.preventDefault(); moveActive(results, -1); return; }
                if (e.key === 'Escape') { closeResults(results); return; }
                if (e.key === 'Enter') {
                    var hit = activeItem(results);
                    if (!hit) { return; }
                    e.preventDefault();
                    pick(root, hit.getAttribute('data-customer-hit') || '', hit.textContent || '');
                }
            });
            searchInput.addEventListener('blur', function () {
                // 延迟关闭：blur 早于选项 click，立即关掉会点不中。
                window.setTimeout(function () { closeResults(p.results); }, 150);
            });
        });
    });
})(window as WBUIGlobalHost);
