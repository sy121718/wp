/* ui/order_list_prefs.ts — 按当前工程与列表路径记住订单列表非空筛选条件。
 *
 * 规则：
 * - 携带 reset=1 时清除当前工程记忆并停止恢复，彻底避免重定向死循环；
 * - 携带明确筛选 query（status/from/to/preset/allDates/keyword/createdVia/sourceSiteId/paymentMethod）时
 *   保存非空条件到 localStorage；
 * - 裸访问列表页（无上述筛选 query、无 productId/orderId/page/offset、无 reset=1）且存在记忆时，
 *   使用 location.replace 自动恢复并跳转，落地后展示预设提示条 [data-order-prefs-badge]；
 * - 点击重置筛选按钮（a[x-filter-reset] / [data-order-filter-reset]）时同步清除 localStorage。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    const WBUI = global.WBUI as WBUIRuntime | undefined;
    if (!WBUI || typeof WBUI.registerControl !== 'function') { return; }

    const STORAGE_PREFIX = 'gowp:order-list-prefs:v1:';
    const RESTORED_PREFIX = 'gowp:order-list-prefs-restored:v1:';
    const FILTER_KEYS = [
        'status',
        'from',
        'to',
        'preset',
        'allDates',
        'keyword',
        'createdVia',
        'sourceSiteId',
        'paymentMethod'
    ] as const;

    type FilterKey = (typeof FILTER_KEYS)[number];
    type SavedPrefs = Partial<Record<FilterKey, string>>;

    function safeGet(storage: Storage | undefined, key: string): string | null {
        try { return storage ? storage.getItem(key) : null; } catch { return null; }
    }

    function safeSet(storage: Storage | undefined, key: string, value: string): void {
        try { storage?.setItem(key, value); } catch { /* 隐私模式或禁用存储时静默降级 */ }
    }

    function safeRemove(storage: Storage | undefined, key: string): void {
        try { storage?.removeItem(key); } catch { /* 忽略 */ }
    }

    function parseSavedPrefs(raw: string | null): SavedPrefs | null {
        if (!raw) { return null; }
        let parsed: unknown;
        try { parsed = JSON.parse(raw); } catch { return null; }
        if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) { return null; }
        const obj = parsed as Record<string, unknown>;
        const clean: SavedPrefs = {};
        let count = 0;
        for (const key of FILTER_KEYS) {
            const val = obj[key];
            if (typeof val === 'string') {
                const trimmed = val.trim();
                if (trimmed !== '') {
                    clean[key] = trimmed;
                    count++;
                }
            }
        }
        return count > 0 ? clean : null;
    }

    function collectFromParams(params: URLSearchParams): { prefs: SavedPrefs; count: number } {
        const prefs: SavedPrefs = {};
        let count = 0;
        for (const key of FILTER_KEYS) {
            const val = (params.get(key) || '').trim();
            if (val !== '') {
                prefs[key] = val;
                count++;
            }
        }
        return { prefs, count };
    }

    function storageKeyOf(listPath: string, projectId: string): string {
        return STORAGE_PREFIX + encodeURIComponent(listPath) + ':' + encodeURIComponent(projectId);
    }

    function restoredKeyOf(storageKey: string): string {
        return RESTORED_PREFIX + storageKey;
    }

    WBUI.registerControl<HTMLElement>('[data-order-list-prefs]', 'OrderListPrefs', (root, signal) => {
        const projectId = (root.getAttribute('data-project') || '').trim();
        const listPath = (root.getAttribute('data-list-path') || window.location.pathname).trim();
        if (!projectId || !listPath) { return; }

        const storageKey = storageKeyOf(listPath, projectId);
        const restoredKey = restoredKeyOf(storageKey);
        const params = new URLSearchParams(window.location.search);

        // 点击任意重置筛选入口时先清掉本地记忆（链接本身也携带 reset=1 双重防死循环）。
        root.addEventListener('click', (event) => {
            const target = event.target as Element | null;
            if (!target) { return; }
            if (target.closest('a[x-filter-reset], [data-order-filter-reset], a[href*="reset=1"]')) {
                safeRemove(window.localStorage, storageKey);
                safeRemove(window.sessionStorage, restoredKey);
            }
        }, { signal });

        if (params.get('reset') === '1') {
            safeRemove(window.localStorage, storageKey);
            safeRemove(window.sessionStorage, restoredKey);
            return;
        }

        // 外部专题跳转（商品概览带 productId 或旧链接带 orderId）不覆盖日常记忆，也不自动跳走。
        if ((params.get('productId') || '').trim() !== '' || (params.get('orderId') || '').trim() !== '') {
            return;
        }

        const current = collectFromParams(params);
        if (current.count > 0) {
            safeSet(window.localStorage, storageKey, JSON.stringify(current.prefs));
            if (safeGet(window.sessionStorage, restoredKey) === '1') {
                safeRemove(window.sessionStorage, restoredKey);
                const badge = root.querySelector<HTMLElement>('[data-order-prefs-badge]');
                if (badge) { badge.hidden = false; }
            }
            return;
        }

        // 裸访问列表页（无筛选参数、无翻页偏移）时检查并自动恢复上次记忆。
        if ((params.get('page') || '').trim() !== '' || (params.get('offset') || '').trim() !== '') {
            return;
        }
        const saved = parseSavedPrefs(safeGet(window.localStorage, storageKey));
        if (!saved) { return; }

        const targetURL = new URL(listPath, window.location.origin);
        targetURL.searchParams.set('project', projectId);
        const limit = (params.get('limit') || '').trim();
        if (limit !== '') { targetURL.searchParams.set('limit', limit); }
        for (const key of FILTER_KEYS) {
            const val = saved[key];
            if (val) { targetURL.searchParams.set(key, val); }
        }
        const nextHref = targetURL.pathname + targetURL.search;
        const curHref = window.location.pathname + window.location.search;
        if (nextHref === curHref) { return; }

        safeSet(window.sessionStorage, restoredKey, '1');
        window.location.replace(nextHref);
    });
})(window as WBUIGlobalHost);
