/* ui/select.js — 原始控件：<select> 的可控替身（渐进增强）。
 *
 * 为什么换掉原生下拉：原生 <select> 的弹层由浏览器/桌面环境提供，在 Linux + Wayland 的
 * Chrome 上是 GTK 弹窗——点击中部会瞬开瞬关（表现为「点中间直接选中、只有点边缘才展开」），
 * 且各平台表现不一致。换成 DOM 自绘后交互由我们控制，跨平台一致，也能在无头环境断言。
 *
 * 契约（不破坏既有用法）：
 *   - 原生 <select> 原样保留（视觉隐藏），表单提交、name/value、label[for] 全部照旧；
 *   - 键盘：Enter/Space/↑/↓ 展开与移动，Home/End 首尾，Enter 选中，Esc 收起，字母键前缀跳转；
 *   - 无障碍：combobox + listbox + aria-expanded/aria-selected；点 label 时焦点转给可见触发器；
 *   - 声明了 data-wb-native 的 select 跳过（如工作台的 wb-unit-select 单位选择器，
 *     它们与 spacing 控件直接联动，接管只会打架）；
 *   - SSR 表单与动态字段共用这一实现；动态字段通过 WBUI.select.create 创建。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = (global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime);
    global.WBUI = WBUI;
    WBUI.controls = WBUI.controls || [];
    var OPEN_CLASS = 'is-open';
    var SEARCH_THRESHOLD = 4;
    var openRoot: HTMLElement | null = null;
    var instances = new WeakMap<HTMLSelectElement, WBSelectInstance>();
    var nextId = 0;

    function uiText(el: Element | null, attr: string, fallback: string): string {
        var v = el && typeof el.getAttribute === 'function' ? el.getAttribute(attr) : null;
        if (v) { return v; }
        if (typeof document !== 'undefined' && document.body && typeof document.body.getAttribute === 'function') {
            v = document.body.getAttribute(attr);
            if (v) { return v; }
        }
        return fallback;
    }

    function readControlAttr(el: HTMLElement, attr: string, dataKey: string): string {
        var fromData = el.dataset ? el.dataset[dataKey] : undefined;
        if (fromData !== undefined && fromData !== '') { return String(fromData); }
        var fromAttr = el.getAttribute ? el.getAttribute(attr) : null;
        return fromAttr || '';
    }

    function resolveSearchable(el: HTMLElement, optionCount: number): boolean {
        var mode = readControlAttr(el, 'data-wb-search', 'wbSearch').trim().toLowerCase();
        if (mode === '1' || mode === 'always' || mode === 'true') { return true; }
        if (mode === '0' || mode === 'none' || mode === 'false') { return false; }
        var rawTh = readControlAttr(el, 'data-wb-search-threshold', 'wbSearchThreshold').trim();
        var th = rawTh ? Number(rawTh) : SEARCH_THRESHOLD;
        if (isNaN(th) || th < 1) { th = SEARCH_THRESHOLD; }
        return optionCount >= th;
    }

    // elementOf 事件目标收窄：只有 Element 才有 closest / contains。
    function elementOf(target: EventTarget | null): Element | null {
        return target instanceof Element ? target : null;
    }

    // 不支持顶层浮层的浏览器中，变换祖先会截断 fixed 菜单。只搬面板，原生 select 留在表单。
    const mountedPanels = new WeakMap<HTMLElement, () => void>();
    let openPanel: HTMLElement | null = null;
    function openMenu(trigger: HTMLElement, panel: HTMLElement, close: () => void) {
        openPanel = panel;
        if (!WBUI.popover) { panel.hidden = false; return; }
        WBUI.popover.open(trigger, panel, { matchWidth: true });
        if (panel.hasAttribute('popover') || mountedPanels.has(panel)) return;
        const host = trigger.closest('dialog[open]') || document.body;
        const anchor = document.createComment('select');
        panel.before(anchor);
        // 多选框随面板移动时，表单提交和 reset 仍须覆盖这些控件。
        const form = panel.closest('form');
        const fields = panel.querySelectorAll<HTMLInputElement>('input:not([form])');
        let generatedID = '';
        if (form && !form.contains(host)) {
            if (!form.id) {
                do { generatedID = 'wbs-form-' + (++nextId); } while (document.getElementById(generatedID));
                form.id = generatedID;
            }
            fields.forEach(field => field.setAttribute('form', form.id));
        }
        host.appendChild(panel);
        WBUI.popover.reposition(trigger, panel, { matchWidth: true });
        const observer = new MutationObserver(() => {
            if (!anchor.isConnected || !trigger.isConnected) close();
        });
        observer.observe(document.body, { subtree: true, childList: true });
        mountedPanels.set(panel, () => {
            observer.disconnect();
            if (anchor.parentNode) anchor.replaceWith(panel);
            else panel.remove();
            if (form && !form.contains(host)) {
                fields.forEach(field => field.removeAttribute('form'));
                if (generatedID && form.id === generatedID) form.removeAttribute('id');
            }
        });
    }

    function closeMenu(panel: HTMLElement) {
        if (openPanel === panel) openPanel = null;
        if (WBUI.popover) WBUI.popover.close(panel);
        else panel.hidden = true;
        const restore = mountedPanels.get(panel);
        if (restore) {
            mountedPanels.delete(panel);
            restore();
        }
    }

    function closeAll(except: Element | null) {
        if (openRoot && openRoot !== except) {
            var oldSel = openRoot.querySelector<HTMLSelectElement>('select');
            var oldApi = oldSel ? instances.get(oldSel) : undefined;
            if (oldApi) {
                oldApi.close();
            } else {
                var t = openRoot.querySelector('.wbs-trigger');
                var m = openRoot.querySelector<HTMLElement>('.wbs-menu');
                if (m) { m.hidden = true; }
                openRoot.classList.remove(OPEN_CLASS);
                if (t) { t.setAttribute('aria-expanded', 'false'); }
                if (t) { t.removeAttribute('aria-activedescendant'); }
            }
        }
        openRoot = except instanceof HTMLElement ? except : null;
    }

    function labelTextFor(sel: HTMLSelectElement): string {
        if (sel.getAttribute('aria-label')) { return sel.getAttribute('aria-label') || ''; }
        if (sel.labels && sel.labels.length) { return (sel.labels[0].textContent || '').trim(); }
        var wrap = sel.closest('label');
        if (wrap) {
            // label 里既有说明文字又有控件：取控件之前的文本节点。
            var t = '';
            for (var n = wrap.firstChild; n && n !== sel; n = n.nextSibling) {
                if (n.nodeType === 1 && (n as Element).tagName === 'SELECT') { break; }
                t += n.textContent || '';
            }
            return t.trim();
        }
        return sel.getAttribute('aria-label') || '';
    }

    // 目录只在所属表单内共享。只读 datalist 由服务端输出，动态换目录时整体替换 datalist。
    const optionLists = new WeakMap<HTMLDataListElement, Map<string, HTMLOptionElement>>();
    function sharedList(sel: HTMLSelectElement): Map<string, HTMLOptionElement> | undefined {
        const id = sel.getAttribute('data-options-from');
        if (!id) return;
        const source = sel.ownerDocument.getElementById(id);
        if (!(source instanceof HTMLDataListElement) || !sel.form || !sel.form.contains(source)) return;
        let index = optionLists.get(source);
        if (!index) {
            index = new Map();
            for (const opt of source.querySelectorAll('option')) index.set(opt.value, opt);
            optionLists.set(source, index);
        }
        return index;
    }

    // 原生 select 始终保留占位、逐行推荐和默认值。选择目录项时仅复制当前值，连同价格等声明一起保留。
    function selectValue(sel: HTMLSelectElement, value: string): boolean {
        let choice = Array.from(sel.options).find(opt => opt.value === value);
        if (!choice) {
            const source = sharedList(sel)?.get(value);
            if (!source || source.disabled || source.hidden) return false;
            choice = source.cloneNode(true) as HTMLOptionElement;
            choice.defaultSelected = false;
            choice.setAttribute('data-shared-choice', '');
            sel.add(choice);
        }
        choice.selected = true;
        for (const old of sel.querySelectorAll('option[data-shared-choice]')) {
            if (old !== choice) old.remove();
        }
        instances.get(sel)?.sync();
        return true;
    }

    function enhance(sel: HTMLSelectElement): WBSelectInstance {
        if (sel.hasAttribute('data-wb-native') || sel.hasAttribute('data-wb-tree-select') || sel.multiple || sel.size > 1) {
            // 跳过时不接管：返回一个空实例保持返回类型一致（调用方只在动态创建时使用）。
            return { root: sel, trigger: sel, open: function () {}, close: function () {}, sync: function () {}, value: sel.value, destroy: function () {} };
        }
        // 状态属于实际 DOM 实例，不能用会随 morph/clone 复制的 data 标记代表监听器。
        var previous = instances.get(sel);
        if (previous && sel.parentNode === previous.root && previous.root.contains(previous.trigger)) { return previous; }
        if (previous) { previous.destroy(); }
        var label = labelTextFor(sel);

        var parent = sel.parentElement;
        var root: HTMLElement;
        if (parent && parent.classList.contains('wbs')) {
            // 整个表单被 clone/morph 时，外观会复制，事件不会；清除旧外观后重新增强。
            parent.replaceChildren(sel);
            parent.classList.remove(OPEN_CLASS);
            root = parent;
        } else {
            root = document.createElement('div');
            root.className = 'wbs';
            if (sel.parentNode) { sel.parentNode.insertBefore(root, sel); }
            root.appendChild(sel);
        }
        function keepNativeHidden() {
            if (!sel.classList.contains('wbs-native')) { sel.classList.add('wbs-native'); }
            if (sel.getAttribute('tabindex') !== '-1') { sel.setAttribute('tabindex', '-1'); }
            if (sel.getAttribute('aria-hidden') !== 'true') { sel.setAttribute('aria-hidden', 'true'); }
        }
        keepNativeHidden();

        var trigger = document.createElement('button');
        trigger.type = 'button';
        trigger.className = 'wbs-trigger';
        trigger.setAttribute('role', 'combobox');
        trigger.setAttribute('aria-haspopup', 'listbox');
        trigger.setAttribute('aria-expanded', 'false');
        if (label) { trigger.setAttribute('aria-label', label); }

        var value = document.createElement('span');
        value.className = 'wbs-value';
        trigger.appendChild(value);
        var caret = document.createElement('span');
        caret.className = 'wbs-caret';
        caret.setAttribute('aria-hidden', 'true');
        trigger.appendChild(caret);

        var menu = document.createElement('ul');
        menu.className = 'wbs-menu';
        menu.setAttribute('role', 'listbox');
        menu.hidden = true;
        menu.id = 'wbs-menu-' + (++nextId);
        trigger.setAttribute('aria-controls', menu.id);

        // rebuild 按当前原生 option 重建菜单项。
        //
        // 为什么不是建一次就完：页面会**动态改 option** —— 后台「上级菜单候选过滤」就按类型
        // 逐项 setAttribute('hidden'/'disabled')，抽屉插入的新表单也自带选项。菜单若不同步，
        // 用户看到的是过期列表，选了还会被服务端打回。所以这里既支持重建，也挂 MutationObserver。
        var items: HTMLLIElement[] = [];
        var active = -1;
        var query = '';
        var searchWrap = document.createElement('li');
        searchWrap.className = 'wbs-search-wrap';
        searchWrap.setAttribute('role', 'presentation');
        var searchPlaceholder = uiText(sel, 'data-wbs-search', '搜索选项…');
        var searchInput = document.createElement('input');
        searchInput.type = 'search';
        searchInput.className = 'wbs-search';
        searchInput.placeholder = searchPlaceholder;
        searchInput.setAttribute('aria-label', searchPlaceholder);
        searchInput.autocomplete = 'off';
        searchWrap.appendChild(searchInput);
        var emptyLi = document.createElement('li');
        emptyLi.className = 'wbs-empty';
        emptyLi.setAttribute('role', 'presentation');
        emptyLi.hidden = true;
        var emptyTextDefault = uiText(sel, 'data-wbs-empty', '没有匹配项');
        var loadingTextDefault = uiText(sel, 'data-wbs-loading', '加载中…');
        var errorTextDefault = uiText(sel, 'data-wbs-error', '加载失败，请重试');
        emptyLi.textContent = emptyTextDefault;

        var remoteSeq = 0;
        var remoteTimer: number | null = null;
        var remoteAbort: AbortController | null = null;
        var remoteState: 'idle' | 'loading' | 'error' = 'idle';
        var updatingRemote = false;

        function remoteUrl(): string {
            return readControlAttr(sel, 'data-search-url', 'searchUrl').trim();
        }
        function cancelRemote() {
            if (remoteTimer !== null) {
                window.clearTimeout(remoteTimer);
                remoteTimer = null;
            }
            if (remoteAbort) {
                try { remoteAbort.abort(); } catch (_) { /* ignore */ }
                remoteAbort = null;
            }
            remoteSeq++;
        }
        function setStatusMessage(mode: 'idle' | 'loading' | 'error') {
            remoteState = mode;
            emptyLi.classList.toggle('is-error', mode === 'error');
            if (mode === 'loading') {
                emptyLi.textContent = loadingTextDefault;
                emptyLi.hidden = false;
            } else if (mode === 'error') {
                emptyLi.textContent = errorTextDefault;
                emptyLi.hidden = false;
            } else {
                emptyLi.textContent = emptyTextDefault;
            }
        }
        function parseRemoteOptions(payload: unknown): Array<{ value: string; label: string; disabled?: boolean }> {
            var rootObj = payload as Record<string, unknown> | null;
            var list: unknown = Array.isArray(payload) ? payload : null;
            if (!list && rootObj && typeof rootObj === 'object') {
                var data = rootObj.data as Record<string, unknown> | unknown[] | undefined;
                if (Array.isArray(data)) { list = data; }
                else if (data && typeof data === 'object' && Array.isArray((data as Record<string, unknown>).list)) {
                    list = (data as Record<string, unknown>).list;
                } else if (Array.isArray(rootObj.list)) {
                    list = rootObj.list;
                } else if (Array.isArray(rootObj.options)) {
                    list = rootObj.options;
                }
            }
            if (!Array.isArray(list)) { return []; }
            var out: Array<{ value: string; label: string; disabled?: boolean }> = [];
            for (var k = 0; k < list.length; k++) {
                var row = list[k] as Record<string, unknown> | null;
                if (!row || typeof row !== 'object') { continue; }
                var rawVal = row.value !== undefined ? row.value : (row.id !== undefined ? row.id : row.key);
                var rawLabel = row.label !== undefined ? row.label : (row.name !== undefined ? row.name : (row.title !== undefined ? row.title : row.text));
                if (rawVal === undefined || rawVal === null) { continue; }
                var vStr = String(rawVal);
                var lStr = rawLabel !== undefined && rawLabel !== null ? String(rawLabel) : vStr;
                out.push({ value: vStr, label: lStr, disabled: Boolean(row.disabled) });
            }
            return out;
        }

        const shared = sel.hasAttribute('data-options-from');
        let choices: ArrayLike<HTMLOptionElement> = sel.options;
        function selectedIndex(): number {
            return choices === sel.options ? sel.selectedIndex : Array.from(choices).findIndex(opt => opt.value === sel.value);
        }
        function isSearchable(): boolean {
            return !!remoteUrl() || resolveSearchable(sel, choices.length);
        }
        function baseHidden(i: number): boolean {
            var opt = choices[i];
            var group = opt && opt.parentElement;
            return !opt || Boolean(opt.hidden) || !!(group && group.tagName === 'OPTGROUP' &&
                (group as HTMLOptGroupElement).hidden);
        }
        function baseAvailable(i: number): boolean {
            var opt = choices[i];
            var group = opt && opt.parentElement;
            return !!opt && !opt.disabled && !opt.hidden &&
                !(group && group.tagName === 'OPTGROUP' &&
                    ((group as HTMLOptGroupElement).disabled || (group as HTMLOptGroupElement).hidden));
        }
        function matchesQuery(i: number): boolean {
            if (!query) { return true; }
            var opt = choices[i];
            if (!opt) { return false; }
            var labelText = (opt.label || opt.textContent || '').toLowerCase();
            var valText = (opt.value || '').toLowerCase();
            return labelText.indexOf(query) >= 0 || valText.indexOf(query) >= 0;
        }
        function available(i: number): boolean {
            return baseAvailable(i) && (!!remoteUrl() || matchesQuery(i));
        }
        function applyFilter(raw: string) {
            query = (raw || '').trim().toLowerCase();
            var isRemote = !!remoteUrl();
            var visibleCount = 0;
            items.forEach(function (li, i) {
                var hide = baseHidden(i) || (!isRemote && !matchesQuery(i));
                li.hidden = hide;
                if (!hide) { visibleCount++; }
            });
            if (remoteState === 'loading' || remoteState === 'error') {
                setStatusMessage(remoteState);
            } else {
                setStatusMessage('idle');
                emptyLi.hidden = visibleCount > 0;
            }
            if (root.classList.contains(OPEN_CLASS)) {
                if (active < 0 || !available(active)) { highlight(0, 1); }
            }
        }
        function applyRemoteOptions(rows: Array<{ value: string; label: string; disabled?: boolean }>) {
            var prevVal = sel.value;
            var prevOpt = sel.selectedIndex >= 0 ? sel.options[sel.selectedIndex] : null;
            var prevLabel = prevOpt ? (prevOpt.label || prevOpt.textContent || prevVal) : '';
            updatingRemote = true;
            try {
                while (sel.firstChild) { sel.removeChild(sel.firstChild); }
                var matchedSelected = false;
                for (var idx = 0; idx < rows.length; idx++) {
                    var item = rows[idx];
                    var opt = document.createElement('option');
                    opt.value = item.value;
                    opt.textContent = item.label;
                    if (item.disabled) { opt.disabled = true; }
                    if (prevVal !== '' && item.value === prevVal) {
                        opt.selected = true;
                        matchedSelected = true;
                    }
                    sel.appendChild(opt);
                }
                if (prevVal !== '' && !matchedSelected) {
                    var kept = document.createElement('option');
                    kept.value = prevVal;
                    kept.textContent = prevLabel;
                    kept.selected = true;
                    kept.hidden = true;
                    sel.insertBefore(kept, sel.firstChild);
                }
            } finally {
                if (observer) { observer.takeRecords(); }
                updatingRemote = false;
            }
            rebuild();
        }
        function triggerRemoteSearch(rawQuery: string) {
            var url = remoteUrl();
            if (!url) { return; }
            cancelRemote();
            var seq = ++remoteSeq;
            var rawDebounce = readControlAttr(sel, 'data-search-debounce', 'searchDebounce').trim();
            var delay = rawDebounce ? Number(rawDebounce) : 250;
            if (isNaN(delay) || delay < 0) { delay = 250; }
            setStatusMessage('loading');
            remoteTimer = window.setTimeout(function () {
                remoteTimer = null;
                if (seq !== remoteSeq) { return; }
                var paramName = readControlAttr(sel, 'data-search-param', 'searchParam').trim() || 'q';
                var reqUrl: string;
                try {
                    var u = new URL(url, window.location.href);
                    u.searchParams.set(paramName, rawQuery.trim());
                    reqUrl = u.toString();
                } catch (_) {
                    reqUrl = url + (url.indexOf('?') >= 0 ? '&' : '?') + encodeURIComponent(paramName) + '=' + encodeURIComponent(rawQuery.trim());
                }
                if (typeof AbortController !== 'undefined') {
                    remoteAbort = new AbortController();
                }
                fetch(reqUrl, {
                    method: 'GET',
                    headers: { 'Accept': 'application/json' },
                    signal: remoteAbort ? remoteAbort.signal : undefined
                }).then(function (resp) {
                    if (!resp.ok) { throw new Error('HTTP ' + resp.status); }
                    return resp.json();
                }).then(function (payload) {
                    if (seq !== remoteSeq) { return; }
                    remoteAbort = null;
                    setStatusMessage('idle');
                    applyRemoteOptions(parseRemoteOptions(payload));
                }).catch(function (err: unknown) {
                    if (seq !== remoteSeq) { return; }
                    if (err && typeof err === 'object' && (err as { name?: string }).name === 'AbortError') { return; }
                    remoteAbort = null;
                    setStatusMessage('error');
                });
            }, delay);
        }
        function rebuild() {
            choices = sel.options;
            if (shared && root.classList.contains(OPEN_CLASS)) {
                const pool = sharedList(sel);
                if (pool) {
                    const local = Array.from(sel.options).filter(opt => !opt.hasAttribute('data-shared-choice'));
                    const seen = new Set(local.map(opt => opt.value));
                    for (const [key, opt] of pool) if (!seen.has(key)) local.push(opt);
                    choices = local;
                }
            }
            menu.innerHTML = '';
            items = [];
            var searchable = isSearchable();
            if (searchable) { menu.appendChild(searchWrap); }
            WBUI.each(choices, function (opt, i) {
                var li = document.createElement('li');
                li.className = 'wbs-option';
                li.setAttribute('role', 'option');
                li.dataset.index = String(i);
                li.id = menu.id + '-' + i;
                li.textContent = opt.label;
                li.hidden = baseHidden(i);
                if (!baseAvailable(i)) { li.setAttribute('aria-disabled', 'true'); }
                menu.appendChild(li);
                items.push(li);
            });
            if (searchable) { menu.appendChild(emptyLi); }
            applyFilter(query);
            sync();
            if (root.classList.contains(OPEN_CLASS)) { highlight(selectedIndex(), 1); }
        }
        rebuild();

        root.appendChild(trigger);
        root.appendChild(menu);

        function sync() {
            var opt = sel.options[sel.selectedIndex];
            value.textContent = opt ? opt.label : '';
            trigger.disabled = sel.disabled;
            trigger.setAttribute('aria-disabled', sel.disabled ? 'true' : 'false');
            if (sel.disabled && root.classList.contains(OPEN_CLASS)) { close(); }
            const selected = selectedIndex();
            items.forEach(function (li, i) {
                li.classList.toggle('is-selected', i === selected);
                li.setAttribute('aria-selected', i === selected ? 'true' : 'false');
            });
        }

        function highlight(i: number, direction?: number) {
            active = -1;
            for (var n = 0; n < items.length; n++) {
                var candidate = ((i + n * (direction || 1)) % items.length + items.length) % items.length;
                if (available(candidate)) { active = candidate; break; }
            }
            items.forEach(function (li, k) { li.classList.toggle('is-active', k === active); });
            var el = items[active];
            if (el) { trigger.setAttribute('aria-activedescendant', el.id); }
            else { trigger.removeAttribute('aria-activedescendant'); }
            if (el && el.scrollIntoView) { el.scrollIntoView({ block: 'nearest' }); }
        }

        function open() {
            if (sel.disabled) { return; }
            query = '';
            searchInput.value = '';
            setStatusMessage('idle');
            closeMultiAll(null);
            closeAll(root);
            root.classList.add(OPEN_CLASS);
            if (shared) rebuild();
            applyFilter('');
            sync();
            openMenu(trigger, menu, close);
            root.setAttribute('data-state', 'open');
            trigger.setAttribute('aria-expanded', 'true');
            highlight(Math.max(0, selectedIndex()));
            if (WBUI.layer) {
                WBUI.layer.push(menu.id, {
                    element: menu,
                    trigger: trigger,
                    onDismiss: function () { close(); }
                });
            }
            if (isSearchable()) {
                try { searchInput.focus({ preventScroll: true }); } catch (_) { searchInput.focus(); }
            }
            if (remoteUrl() && readControlAttr(sel, 'data-search-preload', 'searchPreload').trim().toLowerCase() === 'true') {
                triggerRemoteSearch('');
            }
        }

        function close() {
            cancelRemote();
            setStatusMessage('idle');
            query = '';
            searchInput.value = '';
            applyFilter('');
            if (WBUI.layer) { WBUI.layer.pop(menu.id); }
            closeMenu(menu);
            root.classList.remove(OPEN_CLASS);
            root.setAttribute('data-state', 'closed');
            trigger.setAttribute('aria-expanded', 'false');
            trigger.removeAttribute('aria-activedescendant');
            if (shared && choices !== sel.options) rebuild();
            if (openRoot === root) { openRoot = null; }
        }

        function choose(i: number) {
            if (sel.disabled) { return; }
            if (i < 0 || i >= choices.length) { return; }
            if (!available(i)) { return; }
            var changed = selectedIndex() !== i;
            if (shared) {
                if (!selectValue(sel, choices[i].value)) return;
            } else {
                sel.selectedIndex = i;
            }
            sync();
            close();
            trigger.focus();
            // 回调可能同步重建检查器：先收尾旧控件，再提交一次真实变更。
            if (changed) {
                sel.dispatchEvent(new Event('input', { bubbles: true }));
                sel.dispatchEvent(new Event('change', { bubbles: true }));
            }
        }

        function triggerClick(e: Event) {
            e.preventDefault();
            if (root.classList.contains(OPEN_CLASS)) { close(); } else { open(); }
        }
        function triggerKeydown(e: KeyboardEvent) {
            var opened = root.classList.contains(OPEN_CLASS);
            switch (e.key) {
            case 'ArrowDown': e.preventDefault(); opened ? highlight(active + 1) : open(); break;
            case 'ArrowUp': e.preventDefault(); opened ? highlight(active - 1, -1) : open(); break;
            case 'Home': if (opened) { e.preventDefault(); highlight(0); } break;
            case 'End': if (opened) { e.preventDefault(); highlight(items.length - 1, -1); } break;
            case 'Enter': case ' ': e.preventDefault(); opened ? choose(active) : open(); break;
            case 'Escape': if (opened) { e.preventDefault(); e.stopPropagation(); close(); } break;
            case 'Tab': close(); break;
            default:
                if (e.key.length === 1 && !e.ctrlKey && !e.metaKey) {
                    if (shared && !opened) { open(); opened = true; }
                    var ch = e.key.toLowerCase();
                    var hit = -1;
                    for (var i = 0; i < choices.length; i++) {
                        if (available(i) && (choices[i].label || '').trim().toLowerCase().indexOf(ch) === 0) { hit = i; break; }
                    }
                    if (hit >= 0) { e.preventDefault(); opened ? highlight(hit) : choose(hit); }
                }
            }
        }
        function menuClick(e: MouseEvent) {
            var li = elementOf(e.target)?.closest<HTMLElement>('.wbs-option');
            if (!li) { return; }
            e.preventDefault();
            choose(parseInt(li.dataset.index || '0', 10));
        }
        var searchComposing = false;
        function handleSearchChange() {
            if (remoteUrl()) {
                query = (searchInput.value || '').trim().toLowerCase();
                triggerRemoteSearch(searchInput.value);
            } else {
                applyFilter(searchInput.value);
            }
        }
        function searchOnInput() {
            if (searchComposing) { return; }
            handleSearchChange();
        }
        function searchOnCompositionStart() { searchComposing = true; }
        function searchOnCompositionEnd() {
            searchComposing = false;
            handleSearchChange();
        }
        function searchOnClick(e: Event) { e.stopPropagation(); }
        function searchOnKeydown(e: KeyboardEvent) {
            if (searchComposing || e.isComposing) { return; }
            switch (e.key) {
            case 'ArrowDown': e.preventDefault(); highlight(active + 1, 1); break;
            case 'ArrowUp': e.preventDefault(); highlight(active - 1, -1); break;
            case 'Enter': e.preventDefault(); e.stopPropagation(); if (active >= 0) { choose(active); } break;
            case 'Escape': e.preventDefault(); e.stopPropagation(); close(); trigger.focus(); break;
            case 'Tab': close(); break;
            }
        }
        trigger.addEventListener('click', triggerClick);
        trigger.addEventListener('keydown', triggerKeydown);
        menu.addEventListener('click', menuClick);
        searchInput.addEventListener('input', searchOnInput);
        searchInput.addEventListener('compositionstart', searchOnCompositionStart);
        searchInput.addEventListener('compositionend', searchOnCompositionEnd);
        searchInput.addEventListener('click', searchOnClick);
        searchInput.addEventListener('keydown', searchOnKeydown);
        // label[for] 点击会把焦点交给被隐藏的原生 select，转给可见触发器。
        function focusTrigger() { trigger.focus(); }
        // 标签还会转发 click。阻止隐藏的原生菜单抢走键盘输入，保留焦点转移。
        function preventNativePicker(e: Event) { e.preventDefault(); }
        sel.addEventListener('click', preventNativePicker);
        sel.addEventListener('focus', focusTrigger);
        sel.addEventListener('change', sync);
        // option 增删/禁用/隐藏后重建菜单；若 局部更新移除 wbs-native 等隐藏属性，立即补回。
        var observer: MutationObserver | null = null;
        if (window.MutationObserver) {
            observer = new MutationObserver(function (records) {
                keepNativeHidden();
                if (updatingRemote) { return; }
                var needRebuild = records.some(function (rec) {
                    if (rec.target !== sel) { return true; }
                    if (rec.type !== 'attributes') { return true; }
                    var attr = rec.attributeName;
                    return attr !== 'class' && attr !== 'tabindex' && attr !== 'aria-hidden';
                });
                if (needRebuild) { rebuild(); }
            });
            observer.observe(sel, { childList: true, characterData: true, subtree: true, attributes: true,
                attributeFilter: ['disabled', 'hidden', 'selected', 'label', 'value', 'class', 'tabindex', 'aria-hidden'] });
        }

        sync();
        var api: WBSelectInstance = {
            root: root, trigger: trigger, open: open, close: close, sync: sync,
            get value() { return sel.value; },
            set value(v: string) { sel.value = v == null ? '' : String(v); sync(); },
            destroy: function () {
                if (instances.get(sel) !== api) { return; }
                close();
                cancelRemote();
                if (observer) { observer.disconnect(); }
                trigger.removeEventListener('click', triggerClick);
                trigger.removeEventListener('keydown', triggerKeydown);
                menu.removeEventListener('click', menuClick);
                searchInput.removeEventListener('input', searchOnInput);
                searchInput.removeEventListener('compositionstart', searchOnCompositionStart);
                searchInput.removeEventListener('compositionend', searchOnCompositionEnd);
                searchInput.removeEventListener('click', searchOnClick);
                searchInput.removeEventListener('keydown', searchOnKeydown);
                sel.removeEventListener('click', preventNativePicker);
                sel.removeEventListener('focus', focusTrigger);
                sel.removeEventListener('change', sync);
                instances.delete(sel);
            }
        };
        instances.set(sel, api);
        return api;
    }

    WBUI.select = {
        create: function (choices, current, opts) {
            var o = opts || {};
            var mount = document.createElement('div');
            var sel = document.createElement('select');
            sel.className = 'form-select';
            if (o.label) { sel.setAttribute('aria-label', o.label); }
            if (o.key) { sel.dataset.uiKey = String(o.key); }
            if (o.searchable === true || o.searchable === 'always') { sel.dataset.wbSearch = '1'; }
            else if (o.searchable === false || o.searchable === 'none') { sel.dataset.wbSearch = '0'; }
            else if (o.searchable === 'auto') { sel.dataset.wbSearch = 'auto'; }
            if (typeof o.searchThreshold === 'number' && !isNaN(o.searchThreshold) && o.searchThreshold > 0) {
                sel.dataset.wbSearchThreshold = String(o.searchThreshold);
            }
            choices.forEach(function (choice) {
                var opt = document.createElement('option');
                opt.value = String(choice[0]);
                opt.textContent = choice[1];
                sel.appendChild(opt);
            });
            sel.value = current == null ? '' : String(current);
            // 用 const 保存可选回调：回调体里的收窄不随后续赋值失效。
            const onChange = o.onChange;
            if (onChange) { sel.addEventListener('change', function () { onChange(sel.value); }); }
            mount.appendChild(sel);
            return enhance(sel);
        },
        setValue: selectValue,
        closeAll: function () { closeAll(null); },
        sync: function (target) {
            if (!target) { return; }
            if (typeof HTMLSelectElement !== 'undefined' && target instanceof HTMLSelectElement) {
                var one = instances.get(target);
                if (one) { one.sync(); }
                return;
            }
            WBUI.each(target.querySelectorAll<HTMLSelectElement>('select'), function (sel) {
                var api = instances.get(sel);
                if (api) { api.sync(); }
            });
        },
        openKeys: function (scope) {
            return Array.from(scope.querySelectorAll<HTMLSelectElement>('.wbs.is-open select[data-ui-key]'))
                .map(function (sel) { return sel.dataset.uiKey; });
        },
        restoreOpen: function (scope, keys) {
            if (!keys || !keys.length) { return; }
            WBUI.each(scope.querySelectorAll<HTMLSelectElement>('select[data-ui-key]'), function (sel) {
                var api = instances.get(sel);
                if (api && keys.indexOf(sel.dataset.uiKey) >= 0) { api.open(); }
            });
        }
    };

    // ── 多选搜索下拉（[data-ui-multiselect]，例如文章多分类选择器）────────────
    var openMultiRoot: HTMLElement | null = null;
    var multiInstances = new WeakMap<Element, { close(): void; sync(): void; destroy(): void }>();
    var preservedMultiByHost = new WeakMap<Element, string[]>();

    function closeMultiAll(except: HTMLElement | null) {
        if (openMultiRoot && openMultiRoot !== except) {
            var prev = multiInstances.get(openMultiRoot);
            if (prev) { prev.close(); }
            openMultiRoot = null;
        }
    }

    function enhanceMulti(root: HTMLElement) {
        var existing = multiInstances.get(root);
        if (existing) { existing.sync(); return; }
        var trigger = root.querySelector<HTMLButtonElement>('.wbms-trigger');
        var chipsEl = root.querySelector<HTMLElement>('[data-wbms-chips]');
        var panel = root.querySelector<HTMLElement>('[data-wbms-panel]');
        var searchEl = root.querySelector<HTMLInputElement>('[data-wbms-search]');
        var emptyEl = root.querySelector<HTMLElement>('[data-wbms-empty]');
        if (!trigger || !chipsEl || !panel) { return; }

        var options = Array.prototype.slice.call(root.querySelectorAll<HTMLElement>('[data-wbms-option]')) as HTMLElement[];
        var boxes = Array.prototype.slice.call(root.querySelectorAll<HTMLInputElement>('input[type="checkbox"]')) as HTMLInputElement[];
        var searchWrap = searchEl ? searchEl.closest<HTMLElement>('.wbs-search-wrap') : null;
        var placeholder = root.getAttribute('data-placeholder') || uiText(root, 'data-wbs-none', '未选择');
        var removeLabelPrefix = uiText(root, 'data-wbs-remove', '移除');
        var isFilterMode = root.classList.contains('wbms--filter');

        function syncSearchVisibility() {
            if (!searchWrap) { return; }
            searchWrap.hidden = !resolveSearchable(root, options.length);
        }

        function snapshot(): string {
            var vals: string[] = [];
            boxes.forEach(function (box) {
                if (box.checked) { vals.push(box.value); }
            });
            vals.sort();
            return vals.join('\x00');
        }

        // 若刚刚经历了局部替换（例如就地新建分类后刷新列表），合并保留用户已勾选项。
        var host = root.parentElement;
        if (host && preservedMultiByHost.has(host)) {
            var keep = preservedMultiByHost.get(host) || [];
            preservedMultiByHost.delete(host);
            boxes.forEach(function (box) {
                if (keep.indexOf(box.value) >= 0) { box.checked = true; }
            });
        }
        var committedSnap = snapshot();

        function emitCommit(reason: 'close' | 'remove') {
            root.dispatchEvent(new CustomEvent('wb:multiselect:commit', { bubbles: true, detail: { reason: reason } }));
        }

        function emitChange(reason: 'toggle' | 'remove') {
            root.dispatchEvent(new CustomEvent('wb:multiselect:change', {
                bubbles: true,
                detail: {
                    open: root.classList.contains(OPEN_CLASS),
                    changed: snapshot() !== committedSnap,
                    reason: reason
                }
            }));
        }

        function sync() {
            chipsEl!.innerHTML = '';
            var count = 0;
            boxes.forEach(function (box) {
                if (!box.checked) { return; }
                count++;
                if (isFilterMode && count > 1) { return; }
                var row = box.closest('[data-wbms-option]');
                var labelText = (row?.querySelector('.wbms-option-label')?.textContent || box.value || '').trim();
                var chip = document.createElement('span');
                chip.className = 'wbms-chip';
                var txt = document.createElement('span');
                txt.className = 'wbms-chip-text';
                txt.textContent = labelText;
                var rm = document.createElement('span');
                rm.className = 'wbms-chip-remove';
                rm.setAttribute('role', 'button');
                rm.setAttribute('tabindex', '0');
                rm.setAttribute('aria-label', removeLabelPrefix + ' ' + labelText);
                rm.textContent = '×';
                rm.dataset.wbmsValue = box.value;
                chip.appendChild(txt);
                chip.appendChild(rm);
                chipsEl!.appendChild(chip);
            });
            if (isFilterMode && count > 1) {
                var badge = document.createElement('span');
                badge.className = 'wbms-count';
                badge.textContent = '+' + (count - 1);
                chipsEl!.appendChild(badge);
            }
            if (count === 0) {
                var ph = document.createElement('span');
                ph.className = 'wbms-placeholder';
                ph.textContent = placeholder;
                chipsEl!.appendChild(ph);
            }
        }

        function applyFilter() {
            var q = searchEl ? (searchEl.value || '').trim().toLowerCase() : '';
            var visible = 0;
            options.forEach(function (opt) {
                var hit = !q || (opt.textContent || '').toLowerCase().indexOf(q) >= 0;
                opt.hidden = !hit;
                if (hit) { visible++; }
            });
            if (emptyEl) { emptyEl.hidden = visible > 0; }
        }

        var multiLayerId = 'wbms-' + (++nextId);

        function open() {
            closeAll(null);
            closeMultiAll(root);
            syncSearchVisibility();
            openMenu(trigger!, panel!, close);
            root.classList.add(OPEN_CLASS);
            root.setAttribute('data-state', 'open');
            trigger!.setAttribute('aria-expanded', 'true');
            openMultiRoot = root;
            if (WBUI.layer) {
                WBUI.layer.push(multiLayerId, {
                    element: panel,
                    trigger: trigger,
                    onDismiss: function () { close(); }
                });
            }
            if (searchEl && (!searchWrap || !searchWrap.hidden)) {
                searchEl.value = '';
                applyFilter();
                searchEl.focus();
            } else {
                if (searchEl) { searchEl.value = ''; }
                applyFilter();
            }
        }

        function close() {
            if (!root.classList.contains(OPEN_CLASS) && panel!.hidden) { return; }
            if (WBUI.layer) { WBUI.layer.pop(multiLayerId); }
            closeMenu(panel!);
            root.classList.remove(OPEN_CLASS);
            root.setAttribute('data-state', 'closed');
            trigger!.setAttribute('aria-expanded', 'false');
            if (openMultiRoot === root) { openMultiRoot = null; }
            var nextSnap = snapshot();
            if (nextSnap !== committedSnap) {
                committedSnap = nextSnap;
                emitCommit('close');
            }
        }

        function removeValue(val: string) {
            boxes.forEach(function (box) {
                if (box.value === val) { box.checked = false; }
            });
            sync();
            emitChange('remove');
        }

        function onTriggerClick(e: Event) {
            var t = e.target as Element | null;
            var rm = t && t.closest ? t.closest<HTMLElement>('.wbms-chip-remove') : null;
            if (rm) {
                e.preventDefault();
                e.stopPropagation();
                removeValue(rm.dataset.wbmsValue || '');
                return;
            }
            if (root.classList.contains(OPEN_CLASS)) { close(); }
            else { open(); }
        }

        function onBoxChange() {
            sync();
            emitChange('toggle');
        }
        function onSynced() { committedSnap = snapshot(); }
        var multiComposing = false;
        function onSearchInput() {
            if (multiComposing) { return; }
            applyFilter();
        }
        function onSearchCompositionStart() { multiComposing = true; }
        function onSearchCompositionEnd() {
            multiComposing = false;
            applyFilter();
        }
        function onSearchKeydown(e: KeyboardEvent) {
            if (multiComposing || e.isComposing) { return; }
            if (e.key === 'Escape') {
                e.preventDefault();
                e.stopPropagation();
                close();
                trigger!.focus();
            }
        }
        function onTriggerKeydown(e: KeyboardEvent) {
            if (e.key !== 'Enter' && e.key !== ' ') { return; }
            var t = e.target as Element | null;
            var rm = t && t.closest ? t.closest<HTMLElement>('.wbms-chip-remove') : null;
            if (!rm) { return; }
            e.preventDefault();
            e.stopPropagation();
            removeValue(rm.dataset.wbmsValue || '');
        }

        trigger.addEventListener('click', onTriggerClick);
        trigger.addEventListener('keydown', onTriggerKeydown);
        boxes.forEach(function (box) { box.addEventListener('change', onBoxChange); });
        root.addEventListener('wb:multiselect:synced', onSynced);
        if (searchEl) {
            searchEl.addEventListener('input', onSearchInput);
            searchEl.addEventListener('compositionstart', onSearchCompositionStart);
            searchEl.addEventListener('compositionend', onSearchCompositionEnd);
            searchEl.addEventListener('keydown', onSearchKeydown);
        }

        sync();
        syncSearchVisibility();
        applyFilter();
        multiInstances.set(root, {
            close: close,
            sync: sync,
            destroy: function () {
                close();
                trigger!.removeEventListener('click', onTriggerClick);
                trigger!.removeEventListener('keydown', onTriggerKeydown);
                boxes.forEach(function (box) { box.removeEventListener('change', onBoxChange); });
                root.removeEventListener('wb:multiselect:synced', onSynced);
                if (searchEl) {
                    searchEl.removeEventListener('input', onSearchInput);
                    searchEl.removeEventListener('compositionstart', onSearchCompositionStart);
                    searchEl.removeEventListener('compositionend', onSearchCompositionEnd);
                    searchEl.removeEventListener('keydown', onSearchKeydown);
                }
                multiInstances.delete(root);
            }
        });
    }

    function eachSelect(scope: ParentNode, fn: (sel: HTMLSelectElement) => void) {
        if (scope instanceof Element && scope.matches('select')) { fn(scope as HTMLSelectElement); }
        WBUI.each(WBUI.$$<HTMLSelectElement>('select', scope), fn);
    }

    function eachMultiSelect(scope: ParentNode, fn: (el: HTMLElement) => void) {
        if (scope instanceof Element && scope.matches('[data-ui-multiselect]')) { fn(scope as HTMLElement); }
        WBUI.each(WBUI.$$<HTMLElement>('[data-ui-multiselect]', scope), fn);
    }

    // 扫描和销毁都包含子树根；直接插入或移除 select 与整个表单采用同一生命周期。
    WBUI.register(function (scope) {
        eachSelect(scope, enhance);
        eachMultiSelect(scope, enhanceMulti);
    }, function (scope) {
        eachSelect(scope, function (sel) {
            var api = instances.get(sel);
            if (api) { api.destroy(); }
        });
        eachMultiSelect(scope, function (el) {
            var api = multiInstances.get(el);
            if (api) { api.destroy(); }
        });
    });

    document.addEventListener('wb:before-swap', function (e) {
        var target = e.target instanceof Element ? e.target : null;
        if (!target || !target.querySelector) { return; }
        var cur = target.querySelector('[data-ui-multiselect]');
        if (!cur) { return; }
        var vals: string[] = [];
        cur.querySelectorAll<HTMLInputElement>('input[type="checkbox"]:checked').forEach(function (box) {
            if (box.value) { vals.push(box.value); }
        });
        preservedMultiByHost.set(target, vals);
    });

    document.addEventListener('click', function (e) {
        if (WBUI.layer) { return; }
        var t = e.target instanceof Node ? e.target : null;
        if (openRoot && !openRoot.contains(t)) { closeAll(null); }
        if (openMultiRoot && !openMultiRoot.contains(t)) { closeMultiAll(null); }
    });
    document.addEventListener('keydown', function (e) {
        if (WBUI.layer) { return; }
        if (e.key === 'Escape' && (openRoot || openMultiRoot)) {
            e.preventDefault();
            e.stopPropagation();
            closeAll(null);
            closeMultiAll(null);
        }
    });
    if (typeof global.addEventListener === 'function') {
        global.addEventListener('resize', function () {
            if (openRoot) { closeAll(null); }
            if (openMultiRoot) { closeMultiAll(null); }
        }, { passive: true });
        global.addEventListener('scroll', function (e: Event) {
            if (!openRoot && !openMultiRoot) { return; }
            var t = e.target instanceof Node ? e.target : null;
            if (openPanel?.contains(t)) { return; }
            if (openRoot && t && openRoot.contains(t)) { return; }
            if (openMultiRoot && t && openMultiRoot.contains(t)) { return; }
            closeAll(null);
            closeMultiAll(null);
        }, { passive: true, capture: true });
    }
    document.addEventListener('reset', function (e) {
        var form = e.target instanceof HTMLFormElement ? e.target : null;
        setTimeout(function () {
            if (e.defaultPrevented || !form) { return; }
            WBUI.each(form.elements, function (el) {
                if (!(el instanceof HTMLSelectElement)) { return; }
                var api = instances.get(el);
                if (api) { api.sync(); }
            });
        }, 0);
    });
})(window as WBUIGlobalHost);
