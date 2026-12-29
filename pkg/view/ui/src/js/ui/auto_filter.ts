/* ui/auto_filter.js — 筛选栏「选中即筛选」与独立搜索框防抖增强。
 *
 * 职责：
 *   - 接管 form[data-auto-filter]：下拉、分段单选、日期区间选满/快捷/清除、多选关弹层或点 ×
 *     时自动提交筛选；提交前剔除空参数和未选日期的 preset=custom，保持 URL 干净；
 *   - 接管 [data-wb-search]：同步框内清除按钮 × 显隐、处理中文输入法组字期间不误触发的防抖
 *     局部刷新（保留聚焦中的输入框）、回车或点清除/查询按钮立即提交。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = (global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime);
    global.WBUI = WBUI;
    WBUI.controls = WBUI.controls || [];

    var DEFAULT_DEBOUNCE_MS = 800;
    var pendingControllers = new WeakMap<HTMLFormElement, AbortController>();
    var refreshSeq = new WeakMap<HTMLFormElement, number>();
    var lastCommittedUrls = new WeakMap<HTMLFormElement, string>();

    // 移动端会把筛选栏移入抽屉，保留原卡片以定位对应列表。
    const filterCards = new WeakMap<HTMLFormElement, HTMLElement>();

    function emptyPresetNames(form: HTMLFormElement): Set<string> {
        var skip = new Set<string>();
        var ranges = form.querySelectorAll<HTMLElement>('[data-wb-daterange]');
        for (var i = 0; i < ranges.length; i++) {
            var r = ranges[i];
            var dates = r.querySelectorAll<HTMLInputElement>('input[type="date"]');
            var preset = r.querySelector<HTMLInputElement>('[data-wb-preset-value]');
            if (!preset || !preset.name) { continue; }
            var hasDate = false;
            for (var j = 0; j < dates.length; j++) {
                if (dates[j].value && dates[j].value.trim() !== '') {
                    hasDate = true;
                    break;
                }
            }
            if (!hasDate) { skip.add(preset.name); }
        }
        return skip;
    }

    function buildFilterURL(form: HTMLFormElement, submitter?: HTMLElement | null): string {
        var action = form.getAttribute('action') || (global.location ? global.location.pathname : '');
        var params = new URLSearchParams();
        var skipPresets = emptyPresetNames(form);
        var fd = new FormData(form);
        fd.forEach(function (val, key) {
            if (typeof val !== 'string') { return; }
            var trimmed = val.trim();
            if (trimmed === '') { return; }
            if (skipPresets.has(key)) { return; }
            params.append(key, trimmed);
        });
        if (submitter && 'name' in submitter && 'value' in submitter) {
            var sName = ((submitter as HTMLButtonElement | HTMLInputElement).name || '').trim();
            if (sName !== '') {
                params.delete(sName);
                var sVal = ((submitter as HTMLButtonElement | HTMLInputElement).value || '').trim();
                if (sVal !== '') { params.append(sName, sVal); }
            }
        }
        var qs = params.toString();
        var sep = action.indexOf('?') >= 0 ? '&' : '?';
        return qs ? (action + sep + qs) : action;
    }

    WBUI.filterURL = buildFilterURL;

    function navigate(form: HTMLFormElement, submitter?: HTMLElement | null): void {
        if (form.dataset.filterDraft) return;
        var url = buildFilterURL(form, submitter);
        if (!form.reportValidity()) return;
        refreshSeq.set(form, (refreshSeq.get(form) || 0) + 1);
        pendingControllers.get(form)?.abort();
        if (global.location) { global.location.assign(url); }
    }

    function liveRefresh(form: HTMLFormElement): void {
        if (form.dataset.filterDraft || !form.isConnected || !form.reportValidity()) return;
        var url = buildFilterURL(form);
        if (typeof fetch !== 'function' || typeof DOMParser !== 'function') {
            navigate(form);
            return;
        }
        var seq = (refreshSeq.get(form) || 0) + 1;
        refreshSeq.set(form, seq);
        var prev = pendingControllers.get(form);
        if (prev) { prev.abort(); }
        var ctrl = typeof AbortController === 'function' ? new AbortController() : null;
        if (ctrl) { pendingControllers.set(form, ctrl); }

        fetch(url, {
            credentials: 'same-origin',
            redirect: 'error',
            signal: ctrl ? ctrl.signal : undefined
        }).then(function (resp) {
            if (!resp.ok) { throw new Error('HTTP ' + resp.status); }
            return resp.text();
        }).then(function (html) {
            // 旧响应晚到时（即便运行时未中止 fetch）也不得覆盖最新筛选结果。
            if (!form.isConnected || refreshSeq.get(form) !== seq) { return; }
            var doc = new DOMParser().parseFromString(html, 'text/html');
            var curMain = document.getElementById('adminMainContent');
            var nextMain = doc.getElementById('adminMainContent');
            const curFilterCard = filterCards.get(form) || form.closest<HTMLElement>('.filter-card');
            const cards = Array.from(curMain?.querySelectorAll('.filter-card') || []);
            const index = curFilterCard ? cards.indexOf(curFilterCard) : -1;
            const nextCards = nextMain?.querySelectorAll<HTMLElement>('.filter-card');
            const nextFilterCard = nextCards?.[index];
            const curStack = curFilterCard?.parentElement;
            const nextStack = nextFilterCard?.parentElement;
            // 只交换当前筛选卡的直接兄弟。嵌套面板或响应结构不匹配时交给整页导航。
            if (!curFilterCard || !nextFilterCard || cards.length !== nextCards?.length ||
                !curStack?.matches('.stack') || !nextStack?.matches('.stack') ||
                curStack.querySelectorAll(':scope > .filter-card').length !== 1 ||
                nextStack.querySelectorAll(':scope > .filter-card').length !== 1) {
                navigate(form);
                return;
            }

            // 保留当前 .filter-card 以维持搜索框聚焦与中文输入状态，替换其前后所有兄弟节点。
            var curChildren = Array.prototype.slice.call(curStack.children) as Element[];
            curChildren.forEach(function (el) {
                if (el !== curFilterCard) { el.remove(); }
            });
            var after = false;
            var nextChildren = Array.prototype.slice.call(nextStack.children) as Element[];
            nextChildren.forEach(function (el) {
                if (el === nextFilterCard) {
                    after = true;
                    return;
                }
                var imported = document.importNode(el, true);
                if (after) {
                    curStack!.appendChild(imported);
                } else {
                    curStack!.insertBefore(imported, curFilterCard);
                }
            });

            // 手机价格排序链接与输入表单属于同一筛选卡，局部刷新后同步新条件。
            const price = curFilterCard.querySelector<HTMLAnchorElement>('a[data-price-toggle]');
            const nextPrice = nextFilterCard.querySelector<HTMLAnchorElement>('a[data-price-toggle]');
            if (price && nextPrice) {
                price.setAttribute('href', nextPrice.getAttribute('href') || url);
                price.textContent = nextPrice.textContent;
            }
            const total = nextFilterCard.querySelector<HTMLFormElement>('form[data-filter-total]')?.dataset.filterTotal;
            if (total !== undefined) form.dataset.filterTotal = total;
            var curReset = form.querySelector<HTMLElement>('[data-filter-reset]');
            var nextReset = nextFilterCard.querySelector<HTMLElement>('[data-filter-reset]');
            if (curReset && nextReset) {
                curReset.hidden = nextReset.hidden;
                var href = nextReset.getAttribute('href');
                if (href !== null) { curReset.setAttribute('href', href); }
            }

            if (global.history && typeof global.history.replaceState === 'function') {
                global.history.replaceState(null, '', url);
            }
            document.dispatchEvent(new CustomEvent('wb:rescan', { detail: { el: form } }));
        }).catch(function (err: unknown) {
            if (!form.isConnected || refreshSeq.get(form) !== seq) { return; }
            if (err && (err as { name?: string }).name === 'AbortError') { return; }
            navigate(form);
        });
    }

    function setupSearch(wrap: HTMLElement): void {
        if (!WBUI.markOnce(wrap, 'SearchField')) { return; }
        var input = wrap.querySelector<HTMLInputElement>('input[type="search"], input[type="text"]');
        var clearBtn = wrap.querySelector<HTMLButtonElement>('[data-wb-search-clear]');
        var form = wrap.closest('form') as HTMLFormElement | null;
        if (!input) { return; }

        var rawDebounce = wrap.getAttribute('data-debounce');
        var debounceMs = rawDebounce === null ? DEFAULT_DEBOUNCE_MS : Number(rawDebounce);
        if (isNaN(debounceMs)) { debounceMs = DEFAULT_DEBOUNCE_MS; }

        var timer: number | undefined;
        var composing = false;
        var lastCommitted = input.value.trim();

        function syncClear() {
            if (clearBtn) { clearBtn.hidden = input!.value === ''; }
        }

        function clearTimer() {
            if (timer !== undefined) {
                global.clearTimeout(timer);
                timer = undefined;
            }
        }

        form?.addEventListener('wb:filter-draft', clearTimer);

        function commitNow(useLive: boolean) {
            if (form?.dataset.filterDraft) {
                syncClear();
                input!.dispatchEvent(new Event('input', { bubbles: true }));
                return;
            }
            clearTimer();
            var next = input!.value.trim();
            lastCommitted = next;
            if (!form) { return; }
            if (useLive) {
                lastCommittedUrls.set(form, buildFilterURL(form));
                liveRefresh(form);
            } else {
                navigate(form);
            }
        }

        function scheduleDebounce() {
            clearTimer();
            if (!form || form.dataset.filterDraft || debounceMs <= 0 || composing) { return; }
            timer = global.setTimeout(function () {
                timer = undefined;
                if (composing) { return; }
                var next = input!.value.trim();
                if (next === lastCommitted) { return; }
                lastCommitted = next;
                lastCommittedUrls.set(form!, buildFilterURL(form!));
                liveRefresh(form!);
            }, debounceMs);
        }

        input.addEventListener('compositionstart', function () {
            composing = true;
            clearTimer();
        });
        input.addEventListener('compositionend', function () {
            composing = false;
            syncClear();
            scheduleDebounce();
        });
        input.addEventListener('input', function () {
            syncClear();
            scheduleDebounce();
        });
        input.addEventListener('keydown', function (e: KeyboardEvent) {
            if (e.key === 'Enter' && !composing && !e.isComposing) {
                e.preventDefault();
                commitNow(false);
            }
        });

        if (clearBtn) {
            clearBtn.addEventListener('click', function (e) {
                e.preventDefault();
                input!.value = '';
                syncClear();
                input!.focus();
                commitNow(true);
            });
        }

        syncClear();
    }

    function syncMultiselectSnapshots(form: HTMLFormElement): void {
        var roots = form.querySelectorAll<HTMLElement>('[data-ui-multiselect]');
        for (var i = 0; i < roots.length; i++) {
            roots[i].dispatchEvent(new CustomEvent('wb:multiselect:synced'));
        }
    }

    function setupAutoFilter(form: HTMLFormElement): void {
        if (!WBUI.markOnce(form, 'AutoFilter')) { return; }
        const card = form.closest<HTMLElement>('.filter-card');
        if (card) filterCards.set(form, card);
        const scope = form.dataset.filterScope;
        const dependent = form.dataset.filterDependent;
        if (scope && dependent) {
            const initial = new FormData(form).get(scope);
            form.addEventListener('formdata', ({ formData }) => {
                if (formData.get(scope) === initial) return;
                for (const name of dependent.split(/\s+/)) formData.delete(name);
            });
        }
        lastCommittedUrls.set(form, buildFilterURL(form));

        var msTimer: number | undefined;
        function clearMsTimer() {
            if (msTimer !== undefined) {
                global.clearTimeout(msTimer);
                msTimer = undefined;
            }
        }

        form.addEventListener('wb:filter-draft', () => {
            clearMsTimer();
            refreshSeq.set(form, (refreshSeq.get(form) || 0) + 1);
            pendingControllers.get(form)?.abort();
            syncMultiselectSnapshots(form);
        });

        function commitMultiselectNow(useLive: boolean) {
            if (form.dataset.filterDraft) return;
            clearMsTimer();
            var nextUrl = buildFilterURL(form);
            if (nextUrl === lastCommittedUrls.get(form)) {
                syncMultiselectSnapshots(form);
                return;
            }
            lastCommittedUrls.set(form, nextUrl);
            syncMultiselectSnapshots(form);
            if (useLive) { liveRefresh(form); }
            else { navigate(form); }
        }

        form.addEventListener('change', function (e) {
            if (form.dataset.filterDraft) return;
            var target = e.target as Element | null;
            if (!target) { return; }
            if (target.closest('[data-ui-multiselect]') ||
                target.closest('[data-wb-daterange]') ||
                target.closest('[data-wb-search]:not(select)') ||
                target.closest('[data-customer-pick]')) {
                return;
            }
            clearMsTimer();
            // 同一 GET 表单保留完整导航。显式关联本表单的局部筛选仅在交换成功后更新地址。
            var source = target.closest<HTMLElement>('[data-read-src][data-read-target][data-read-include]');
            if (source && form.id && source.dataset.readInclude === '#' + form.id && WBUI.readFilter && WBUI.writeBase) {
                var url = buildFilterURL(form);
                WBUI.readFilter(source, function () {
                    if (form.isConnected && url === buildFilterURL(form)) {
                        global.history.replaceState(global.history.state, '', url);
                        lastCommittedUrls.set(form, url);
                    }
                });
                return;
            }
            navigate(form);
        });

        form.addEventListener('wb:multiselect:change', function (e) {
            if (form.dataset.filterDraft) return;
            clearMsTimer();
            var target = e.target as Element | null;
            var msRoot = target && target.closest ? target.closest<HTMLElement>('[data-ui-multiselect]') : null;
            var raw = msRoot ? msRoot.getAttribute('data-debounce') : null;
            var ms = raw === null ? DEFAULT_DEBOUNCE_MS : Number(raw);
            if (isNaN(ms)) { ms = DEFAULT_DEBOUNCE_MS; }
            if (ms <= 0) { return; }
            msTimer = global.setTimeout(function () {
                msTimer = undefined;
                commitMultiselectNow(true);
            }, ms);
        });

        form.addEventListener('wb:multiselect:commit', function () {
            commitMultiselectNow(false);
        });
        form.addEventListener('wb:daterange:commit', function () {
            clearMsTimer();
            navigate(form);
        });
        form.addEventListener('wb:customer-picked', function () {
            clearMsTimer();
            navigate(form);
        });
        form.addEventListener('submit', function (e: SubmitEvent) {
            e.preventDefault();
            clearMsTimer();
            navigate(form, e.submitter as HTMLElement | null);
        });
    }

    function eachInScope<T extends Element>(scope: ParentNode, sel: string, fn: (el: T) => void) {
        if (scope instanceof Element && scope.matches(sel)) { fn(scope as unknown as T); }
        WBUI.each(WBUI.$$<HTMLElement>(sel, scope) as unknown as ArrayLike<T>, fn);
    }

    WBUI.register(function (scope) {
        eachInScope<HTMLFormElement>(scope, 'form[data-auto-filter]', setupAutoFilter);
        eachInScope<HTMLElement>(scope, '[data-wb-search]:not(select):not([data-ui-multiselect])', setupSearch);
    });
})(window as WBUIGlobalHost);
