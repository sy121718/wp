/* 列表视图：后台所有列表页共用的一条显示层行为。
 *
 * 三个入口都在列表卡的标题行（partials/list_shell.html 或脚本就地补齐）：
 *   · 视图切换：同一张表在「列表 / 卡片」间换形态，不改 DOM、不请求第二份数据；
 *     桌面默认列表，手机默认卡片；用户显式切换过的偏好优先并持久化。
 *   · 字段显示：隐藏次要列。只记在本地，表头与单元格按列序一起隐藏。
 *   · 刷新：重载当前列表（保留筛选与页码）。
 *
 * 手机卡片态启用无限加载：滚到 80% 时取分页条的「下一页」，追加行与行内表单，
 * 再把新节点交给控件/传输层重扫；翻完就停。切回列表或桌面时恢复原样。
 *
 * 不另做卡片模板/接口：列表页已经有服务端分页与行操作，视图切换与无限加载只属于
 * 显示层，换形态不该产生第二份业务数据。
 */
(function initListView() {
    'use strict';

    interface ListViewState {
        card: HTMLElement;
        table: HTMLTableElement;
        initialNext: string | null;
        next: string | null;
        request?: AbortController;
        active: boolean;
        finished: boolean;
        appendedRows: HTMLTableRowElement[];
        formHost: HTMLElement | null;
        loader: HTMLElement;
    }

    var root = document.documentElement;
    var cardsClass = 'admin-list-view-cards';
    var listClass = 'admin-list-view-list';
    var storageKey = 'admin_list_view';
    var columnsKey = 'admin_list_columns_v2';
    var widthsKey = 'admin_list_widths_v1';
    var densityKey = 'admin_list_density_v1';
    var pinsKey = 'admin_list_pins';
    var COL_MIN_WIDTH = 72;
    var COL_MAX_WIDTH = 640;
    var COL_STEP_PX = 12;
    var COL_STEP_FAST_PX = 32;
    // 存储不可用（隐私模式、配额满或被浏览器禁用）时退回本页内存偏好，保证当前页操作不中断。
    var memPrefs: Record<string, string> = Object.create(null);
    // 未提供稳定 data-col-key 的旧表仅在当前页面会话内记录隐藏态，不落盘且不把旧位置索引误套给新列。
    var ephemeralHidden = new WeakMap<HTMLTableElement, string[]>();
    var mobileQuery = window.matchMedia('(max-width: 720px)');
    var supportsScrollState = typeof window !== 'undefined' &&
        typeof (window as unknown as { CSS?: { supports?: (p: string, v: string) => boolean } }).CSS !== 'undefined' &&
        typeof (window as unknown as { CSS: { supports?: (p: string, v: string) => boolean } }).CSS.supports === 'function' &&
        (window as unknown as { CSS: { supports: (p: string, v: string) => boolean } }).CSS.supports('container-type', 'scroll-state');
    var labels = {
        list: document.body.getAttribute('data-list-view-list') || '列表',
        cards: document.body.getAttribute('data-list-view-cards') || '卡片',
        toggle: document.body.getAttribute('data-list-view-toggle-label') || '切换视图',
        loading: document.body.getAttribute('data-list-view-loading') || '加载中',
        pinGroup: document.body.getAttribute('data-list-pin-group') || '固定列',
        pinCheck: document.body.getAttribute('data-list-pin-check') || '悬浮左侧多选',
        pinActions: document.body.getAttribute('data-list-pin-actions') || '悬浮右侧操作',
        colGroup: document.body.getAttribute('data-list-col-group') || '显示列',
        densityGroup: document.body.getAttribute('data-list-density-group') || '表格密度',
        densityComfort: document.body.getAttribute('data-list-density-comfort') || '舒适',
        densityCompact: document.body.getAttribute('data-list-density-compact') || '紧凑',
        colReset: document.body.getAttribute('data-list-col-reset') || '重置列设置',
        colResize: document.body.getAttribute('data-list-col-resize') || '调整列宽',
        filterSummary: document.body.getAttribute('data-list-filter-summary') || '已选条件',
        filterClearAll: document.body.getAttribute('data-list-filter-clear-all') || '清空筛选',
        filterRemove: document.body.getAttribute('data-list-filter-remove') || '移除',
        filterApply: document.body.getAttribute('data-list-filter-apply') || '应用',
        filterResults: document.body.getAttribute('data-list-filter-results') || '查看 {n} 个结果',
        filterReset: document.body.getAttribute('data-list-filter-reset') || '重置',
        filter: document.body.getAttribute('data-list-filter-label') || '筛选',
        close: document.body.getAttribute('data-list-close-label') || '关闭',
        columns: document.body.getAttribute('data-list-columns-label') || '字段显示',
        refresh: document.body.getAttribute('data-list-refresh-label') || '刷新'
    };
    var states: ListViewState[] = [];
    // 后台外壳固定为视口高度，卡片续载必须监听并测量实际滚动的内容区。
    var scrollRoot = document.getElementById('adminMainContent');
    var scrollBound = false;

    function isCardMode(): boolean {
        return root.classList.contains(cardsClass);
    }

    function storedMode(): string | null {
        const saved = readPref(storageKey);
        return saved === 'cards' || saved === 'list' ? saved : null;
    }

    function syncToggles() {
        var text = isCardMode() ? labels.list : labels.cards;
        Array.prototype.forEach.call(document.querySelectorAll<HTMLElement>('[data-list-view-toggle]'), function (btn: HTMLElement) {
            var label = btn.querySelector('.list-tool-label');
            if (label) {
                label.textContent = text;
            } else {
                btn.textContent = text;
            }
            btn.setAttribute('aria-label', labels.toggle);
            btn.setAttribute('title', labels.toggle);
        });
    }

    function setMode(next: 'cards' | 'list', persist: boolean) {
        root.classList.toggle(cardsClass, next === 'cards');
        root.classList.toggle(listClass, next === 'list');
        if (persist) {
            writePref(storageKey, next);
        }
        syncToggles();
        states.forEach(updateInfiniteState);
        if (next === 'cards') { scheduleScrollCheck(); }
        else { fitAllActionColumns(); syncAllWraps(); }
        scheduleViewportFit();
    }

    function tableRows(table: HTMLTableElement): HTMLTableRowElement[] {
        var body = table.tBodies && table.tBodies[0];
        if (!body) { return []; }
        return Array.prototype.slice.call(body.rows) as HTMLTableRowElement[];
    }

    function dataRows(table: HTMLTableElement): HTMLTableRowElement[] {
        return tableRows(table).filter(function (row) {
            return !row.querySelector('td[colspan]');
        });
    }

    function headerCells(table: HTMLTableElement): HTMLTableCellElement[] {
        var head = table.tHead && table.tHead.rows[0];
        if (!head) { return []; }
        return Array.prototype.slice.call(head.cells) as HTMLTableCellElement[];
    }

    /* ── 字段显示 / 列宽 / 密度：统一使用稳定的非文案列标识 data-col-key ── */
    function readPref(key: string): string | null {
        try {
            var v = localStorage.getItem(key);
            if (v !== null) { return v; }
        } catch (e) { /* 存储不可用时回退本页内存 */ }
        return Object.prototype.hasOwnProperty.call(memPrefs, key) ? memPrefs[key] : null;
    }

    function writePref(key: string, value: string) {
        memPrefs[key] = value;
        try { localStorage.setItem(key, value); } catch (e) { /* 存储不可用时仍保留内存态 */ }
    }

    function removePref(key: string) {
        delete memPrefs[key];
        try {
            if (typeof localStorage.removeItem === 'function') { localStorage.removeItem(key); }
        } catch (e) { /* 忽略 */ }
    }

    function tableKey(table: HTMLTableElement): string {
        return location.pathname + '|' + (table.getAttribute('data-list-key') || 'default');
    }

    function isComplexTable(table: HTMLTableElement): boolean {
        if (typeof table.hasAttribute === 'function' && table.hasAttribute('data-matrix-table')) { return true; }
        var rows = table.tHead && table.tHead.rows;
        if (!rows || rows.length !== 1) { return true; }
        var cells = headerCells(table);
        for (var i = 0; i < cells.length; i++) {
            var cs = Number(cells[i].colSpan) || 1;
            var rs = Number(cells[i].rowSpan) || 1;
            if (cs > 1 || rs > 1) { return true; }
        }
        return false;
    }

    function isControlCol(cell: Element): boolean {
        return !!(cell.classList && (cell.classList.contains('col-check') || cell.classList.contains('col-actions')));
    }

    function colKeyOf(cell: Element): string {
        if (typeof cell.getAttribute !== 'function') { return ''; }
        return (cell.getAttribute('data-col-key') || '').trim();
    }

    function hasStableColKeys(table: HTMLTableElement): boolean {
        var heads = headerCells(table);
        for (var i = 0; i < heads.length; i++) {
            if (!isControlCol(heads[i]) && colKeyOf(heads[i])) { return true; }
        }
        return false;
    }

    function storedColumns(table: HTMLTableElement): string[] {
        if (!hasStableColKeys(table)) {
            return ephemeralHidden.get(table) || [];
        }
        try {
            var saved = readPref(columnsKey + ':' + tableKey(table));
            if (!saved) { return []; }
            var parsed = JSON.parse(saved);
            if (!Array.isArray(parsed)) { return []; }
            // 严格只接受非空字符串列标识，绝不把旧版位置索引套到新列上。
            return parsed.filter(function (v): v is string {
                return typeof v === 'string' && v.trim() !== '';
            });
        } catch (e) {
            return [];
        }
    }

    function saveColumns(table: HTMLTableElement, hidden: string[]) {
        if (!hasStableColKeys(table)) {
            ephemeralHidden.set(table, hidden.slice());
            return;
        }
        writePref(columnsKey + ':' + tableKey(table), JSON.stringify(hidden));
    }

    function applyHidden(table: HTMLTableElement, hidden: string[]) {
        if (isComplexTable(table)) { return; }
        var heads = headerCells(table);
        var stable = hasStableColKeys(table);
        var hiddenIdx: number[] = [];
        heads.forEach(function (cell, index) {
            if (isControlCol(cell)) {
                cell.hidden = false;
                if (cell.classList) { cell.classList.remove('is-col-hidden'); }
                return;
            }
            var id = stable ? colKeyOf(cell) : String(index);
            var off = !!(id && hidden.indexOf(id) >= 0);
            if (off) { hiddenIdx.push(index); }
            cell.hidden = off;
            if (cell.classList) { cell.classList.toggle('is-col-hidden', off); }
        });
        tableRows(table).forEach(function (row) {
            // 跨列空态行不逐格隐藏。
            if (row.cells.length !== heads.length) { return; }
            Array.prototype.forEach.call(row.cells, function (cell: HTMLTableCellElement, index: number) {
                if (isControlCol(cell)) { return; }
                var off = hiddenIdx.indexOf(index) >= 0;
                cell.hidden = off;
                if (cell.classList) { cell.classList.toggle('is-col-hidden', off); }
            });
        });
    }

    interface HideableCol {
        key: string;
        index: number;
        label: string;
    }

    function hideableColumns(table: HTMLTableElement): HideableCol[] {
        if (isComplexTable(table)) { return []; }
        var stable = hasStableColKeys(table);
        var out: HideableCol[] = [];
        headerCells(table).forEach(function (cell, index) {
            if (isControlCol(cell)) { return; }
            var label = (cell.textContent || '').trim();
            if (!label) { return; }
            var key = stable ? colKeyOf(cell) : String(index);
            if (!key) { return; }
            out.push({ key: key, index: index, label: label });
        });
        return out;
    }

    function clampWidth(px: number): number {
        if (!isFinite(px)) { return COL_MIN_WIDTH; }
        return Math.max(COL_MIN_WIDTH, Math.min(COL_MAX_WIDTH, Math.round(px)));
    }

    function storedWidths(table: HTMLTableElement): Record<string, number> {
        var out: Record<string, number> = Object.create(null);
        if (!hasStableColKeys(table)) { return out; }
        try {
            var saved = readPref(widthsKey + ':' + tableKey(table));
            if (!saved) { return out; }
            var parsed = JSON.parse(saved) as Record<string, unknown> | null;
            if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) { return out; }
            const map = parsed;
            Object.keys(map).forEach(function (k) {
                var val = map[k];
                if (typeof val === 'number' && isFinite(val) && val > 0) {
                    out[k] = clampWidth(val);
                }
            });
        } catch (e) { /* 忽略 */ }
        return out;
    }

    function saveWidths(table: HTMLTableElement, widths: Record<string, number>) {
        if (!hasStableColKeys(table)) { return; }
        if (Object.keys(widths).length === 0) {
            removePref(widthsKey + ':' + tableKey(table));
            return;
        }
        writePref(widthsKey + ':' + tableKey(table), JSON.stringify(widths));
    }

    function applyColumnWidthToHead(cell: HTMLTableCellElement, px: number | undefined) {
        if (!cell.style) { return; }
        if (px && px > 0) {
            var clamped = clampWidth(px);
            cell.style.width = clamped + 'px';
            cell.style.minWidth = clamped + 'px';
            var h = typeof cell.querySelector === 'function' ? cell.querySelector<HTMLElement>('.col-resize-handle') : null;
            if (h) { h.setAttribute('aria-valuenow', String(clamped)); }
        } else {
            if (typeof cell.style.removeProperty === 'function') {
                cell.style.removeProperty('width');
                cell.style.removeProperty('min-width');
            } else {
                cell.style.width = '';
                cell.style.minWidth = '';
            }
            var hr = typeof cell.querySelector === 'function' ? cell.querySelector<HTMLElement>('.col-resize-handle') : null;
            if (hr) { hr.removeAttribute('aria-valuenow'); }
        }
    }

    function applyWidths(table: HTMLTableElement) {
        if (isComplexTable(table)) { return; }
        var widths = storedWidths(table);
        headerCells(table).forEach(function (cell) {
            if (isControlCol(cell)) { return; }
            var key = colKeyOf(cell);
            if (!key) { return; }
            applyColumnWidthToHead(cell, widths[key]);
        });
    }

    function setColumnWidth(table: HTMLTableElement, cell: HTMLTableCellElement, key: string, px: number | undefined) {
        var widths = storedWidths(table);
        if (px && px > 0) {
            widths[key] = clampWidth(px);
            applyColumnWidthToHead(cell, widths[key]);
        } else {
            delete widths[key];
            applyColumnWidthToHead(cell, undefined);
        }
        saveWidths(table, widths);
        syncWrapScroll(table);
    }

    function bindColumnResizers(table: HTMLTableElement) {
        if (isComplexTable(table) || !hasStableColKeys(table)) { return; }
        if (typeof document.createElement !== 'function') { return; }
        headerCells(table).forEach(function (cell) {
            if (isControlCol(cell)) { return; }
            var key = colKeyOf(cell);
            if (!key) { return; }
            if (typeof cell.hasAttribute === 'function' && cell.hasAttribute('data-col-resize-ready')) { return; }
            if (typeof cell.setAttribute === 'function') { cell.setAttribute('data-col-resize-ready', '1'); }
            if (cell.classList) { cell.classList.add('is-resizable-col'); }
            var labelText = (cell.textContent || '').trim();
            var handle = document.createElement('button');
            handle.type = 'button';
            handle.className = 'col-resize-handle';
            handle.setAttribute('data-col-resize', key);
            handle.setAttribute('role', 'separator');
            handle.setAttribute('aria-orientation', 'vertical');
            handle.setAttribute('aria-valuemin', String(COL_MIN_WIDTH));
            handle.setAttribute('aria-valuemax', String(COL_MAX_WIDTH));
            handle.setAttribute('aria-label', labels.colResize + (labelText ? '：' + labelText : ''));
            handle.setAttribute('title', labels.colResize);

            var currentWidth = function (): number {
                var w = storedWidths(table)[key];
                if (w) { return w; }
                if (typeof cell.getBoundingClientRect === 'function') {
                    return clampWidth(cell.getBoundingClientRect().width);
                }
                return 160;
            };

            if (storedWidths(table)[key]) {
                handle.setAttribute('aria-valuenow', String(storedWidths(table)[key]));
            }

            if (typeof handle.addEventListener !== 'function') { return; }

            handle.addEventListener('dblclick', function (ev) {
                ev.preventDefault();
                ev.stopPropagation();
                setColumnWidth(table, cell, key, undefined);
            });

            handle.addEventListener('keydown', function (ev: KeyboardEvent) {
                var step = ev.shiftKey ? COL_STEP_FAST_PX : COL_STEP_PX;
                if (ev.key === 'ArrowRight') {
                    ev.preventDefault();
                    ev.stopPropagation();
                    setColumnWidth(table, cell, key, currentWidth() + step);
                } else if (ev.key === 'ArrowLeft') {
                    ev.preventDefault();
                    ev.stopPropagation();
                    setColumnWidth(table, cell, key, currentWidth() - step);
                } else if (ev.key === 'Home' || ev.key === 'Enter') {
                    ev.preventDefault();
                    ev.stopPropagation();
                    setColumnWidth(table, cell, key, undefined);
                }
            });

            var dragState: { pointerId: number; startX: number; startW: number; hadSaved: boolean; prevW: number | undefined } | null = null;

            var finishDrag = function (commit: boolean) {
                if (!dragState) { return; }
                var st = dragState;
                dragState = null;
                handle.classList.remove('is-dragging');
                document.removeEventListener('keydown', onDragEsc, true);
                if (!commit) {
                    applyColumnWidthToHead(cell, st.hadSaved ? st.prevW : undefined);
                    syncWrapScroll(table);
                    return;
                }
                var finalW = storedWidths(table)[key];
                var styleW = parseFloat(cell.style.width || '');
                if (isFinite(styleW) && styleW > 0) {
                    setColumnWidth(table, cell, key, styleW);
                } else if (finalW) {
                    setColumnWidth(table, cell, key, finalW);
                }
            };

            var onDragEsc = function (ev: KeyboardEvent) {
                if (ev.key !== 'Escape') { return; }
                ev.preventDefault();
                ev.stopPropagation();
                finishDrag(false);
            };

            handle.addEventListener('pointerdown', function (ev: PointerEvent) {
                if (ev.button !== 0) { return; }
                ev.preventDefault();
                ev.stopPropagation();
                var saved = storedWidths(table);
                dragState = {
                    pointerId: ev.pointerId,
                    startX: ev.clientX,
                    startW: currentWidth(),
                    hadSaved: Object.prototype.hasOwnProperty.call(saved, key),
                    prevW: saved[key]
                };
                handle.classList.add('is-dragging');
                if (typeof handle.setPointerCapture === 'function') {
                    try { handle.setPointerCapture(ev.pointerId); } catch (_) { /* 忽略不支持的指针 */ }
                }
                document.addEventListener('keydown', onDragEsc, true);
            });

            handle.addEventListener('pointermove', function (ev: PointerEvent) {
                if (!dragState || ev.pointerId !== dragState.pointerId) { return; }
                var nextW = clampWidth(dragState.startW + (ev.clientX - dragState.startX));
                applyColumnWidthToHead(cell, nextW);
            });

            handle.addEventListener('pointerup', function (ev: PointerEvent) {
                if (!dragState || ev.pointerId !== dragState.pointerId) { return; }
                finishDrag(true);
            });

            handle.addEventListener('pointercancel', function (ev: PointerEvent) {
                if (!dragState || ev.pointerId !== dragState.pointerId) { return; }
                finishDrag(false);
            });

            handle.addEventListener('lostpointercapture', function (ev: PointerEvent) {
                if (!dragState || ev.pointerId !== dragState.pointerId) { return; }
                finishDrag(false);
            });

            cell.appendChild(handle);
        });
    }

    type TableDensity = 'comfortable' | 'compact';

    function storedDensity(table: HTMLTableElement): TableDensity {
        var raw = readPref(densityKey + ':' + tableKey(table));
        return raw === 'compact' ? 'compact' : 'comfortable';
    }

    function saveDensity(table: HTMLTableElement, density: TableDensity) {
        if (density === 'comfortable') {
            removePref(densityKey + ':' + tableKey(table));
        } else {
            writePref(densityKey + ':' + tableKey(table), 'compact');
        }
    }

    function applyDensity(table: HTMLTableElement) {
        if (typeof table.setAttribute !== 'function') { return; }
        var d = storedDensity(table);
        if (d === 'compact') {
            table.setAttribute('data-table-density', 'compact');
        } else if (typeof table.removeAttribute === 'function') {
            table.removeAttribute('data-table-density');
        }
    }

    interface PinPrefs {
        check: boolean;
        actions: boolean;
    }

    function hasPinCheckCol(table: HTMLTableElement): boolean {
        return typeof table.querySelector === 'function' && !!table.querySelector('thead th.col-check');
    }

    function hasPinActionsCol(table: HTMLTableElement): boolean {
        return typeof table.querySelector === 'function' && !!table.querySelector('thead th.col-actions');
    }

    function defaultPinPrefs(table: HTMLTableElement): PinPrefs {
        return {
            check: typeof table.getAttribute !== 'function' || table.getAttribute('data-pin-check') !== 'false',
            actions: typeof table.getAttribute !== 'function' || table.getAttribute('data-pin-actions') !== 'false'
        };
    }

    function storedPins(table: HTMLTableElement): PinPrefs {
        var defs = defaultPinPrefs(table);
        try {
            var saved = readPref(pinsKey + ':' + tableKey(table));
            if (!saved) { return defs; }
            var parsed = JSON.parse(saved) as { check?: unknown; actions?: unknown } | null;
            if (!parsed || typeof parsed !== 'object') { return defs; }
            return {
                check: typeof parsed.check === 'boolean' ? parsed.check : defs.check,
                actions: typeof parsed.actions === 'boolean' ? parsed.actions : defs.actions
            };
        } catch (e) {
            return defs;
        }
    }

    function savePins(table: HTMLTableElement, pins: PinPrefs) {
        writePref(pinsKey + ':' + tableKey(table), JSON.stringify(pins));
    }

    function applyPins(table: HTMLTableElement) {
        if (!table.classList) { return; }
        var pins = storedPins(table);
        table.classList.toggle('is-pin-check', hasPinCheckCol(table) && pins.check);
        table.classList.toggle('is-unpin-actions', hasPinActionsCol(table) && !pins.actions);
    }

    function wrapOf(target: HTMLElement | null): HTMLElement | null {
        if (!target) { return null; }
        if (target.classList && target.classList.contains('table-wrap')) { return target; }
        if (typeof target.closest === 'function') { return target.closest<HTMLElement>('.table-wrap'); }
        return null;
    }

    function syncWrapScroll(target: HTMLElement | null) {
        if (supportsScrollState) { return; }
        var wrap = wrapOf(target);
        if (!wrap || !wrap.classList || typeof wrap.scrollLeft !== 'number') { return; }
        var maxScroll = (wrap.scrollWidth || 0) - (wrap.clientWidth || 0);
        wrap.classList.toggle('is-scroll-left', maxScroll > 1 && wrap.scrollLeft > 1);
        wrap.classList.toggle('is-scroll-right', maxScroll > 1 && wrap.scrollLeft < maxScroll - 1);
    }

    function syncAllWraps() {
        if (supportsScrollState || typeof document.querySelectorAll !== 'function') { return; }
        Array.prototype.forEach.call(document.querySelectorAll<HTMLElement>('.table-wrap'), function (wrap: HTMLElement) {
            syncWrapScroll(wrap);
        });
    }

    function bindTableWrap(table: HTMLTableElement) {
        if (supportsScrollState) { return; }
        var wrap = wrapOf(table);
        if (!wrap) { return; }
        syncWrapScroll(wrap);
        if (typeof wrap.hasAttribute === 'function' && wrap.hasAttribute('data-scroll-hint-bound')) { return; }
        if (typeof wrap.setAttribute === 'function') { wrap.setAttribute('data-scroll-hint-bound', '1'); }
        if (typeof wrap.addEventListener === 'function') {
            var rafPending = false;
            wrap.addEventListener('scroll', function () {
                if (typeof window !== 'undefined' && typeof window.requestAnimationFrame === 'function') {
                    if (rafPending) { return; }
                    rafPending = true;
                    window.requestAnimationFrame(function () {
                        rafPending = false;
                        syncWrapScroll(wrap);
                    });
                } else {
                    syncWrapScroll(wrap);
                }
            }, { passive: true });
        }
        if (typeof ResizeObserver === 'function') {
            var ro = new ResizeObserver(function () { syncWrapScroll(wrap); });
            ro.observe(wrap);
            ro.observe(table);
        }
    }

    function columnPanel(table: HTMLTableElement, anchor: HTMLElement) {
        var existing = document.querySelector<HTMLElement>('[data-list-columns-panel]');
        if (existing) { existing.remove(); }
        var hidden = storedColumns(table);
        var pins = storedPins(table);
        var density = storedDensity(table);
        var canPinCheck = hasPinCheckCol(table);
        var canPinActions = hasPinActionsCol(table);
        var cols = hideableColumns(table);
        var panel = document.createElement('div');
        panel.className = 'list-columns-pop';
        panel.setAttribute('data-list-columns-panel', '');
        panel.setAttribute('role', 'dialog');
        panel.setAttribute('aria-label', labels.toggle);

        function addPinOption(kind: 'check' | 'actions', labelText: string, checked: boolean) {
            var label = document.createElement('label');
            label.className = 'checkbox list-columns-item';
            var box = document.createElement('input');
            box.type = 'checkbox';
            box.checked = checked;
            box.setAttribute('data-col-pin', kind);
            box.addEventListener('change', function () {
                var next = storedPins(table);
                next[kind] = box.checked;
                savePins(table, next);
                applyPins(table);
                if (kind === 'actions') { fitActionColumn(table); }
                syncWrapScroll(table);
            });
            var text = document.createElement('span');
            text.textContent = labelText;
            label.appendChild(box);
            label.appendChild(text);
            panel.appendChild(label);
        }

        if (canPinCheck || canPinActions) {
            var pinGroup = document.createElement('div');
            pinGroup.className = 'list-columns-group';
            pinGroup.textContent = labels.pinGroup;
            panel.appendChild(pinGroup);
            if (canPinCheck) { addPinOption('check', labels.pinCheck, pins.check); }
            if (canPinActions) { addPinOption('actions', labels.pinActions, pins.actions); }
        }

        // 密度切换：舒适 / 紧凑
        if (typeof table.setAttribute === 'function') {
            var densitySep = document.createElement('div');
            densitySep.className = 'list-columns-sep';
            panel.appendChild(densitySep);
            var densityGroup = document.createElement('div');
            densityGroup.className = 'list-columns-group';
            densityGroup.textContent = labels.densityGroup;
            panel.appendChild(densityGroup);
            var densityRow = document.createElement('div');
            densityRow.className = 'list-columns-density';
            densityRow.setAttribute('role', 'radiogroup');
            densityRow.setAttribute('aria-label', labels.densityGroup);
            (['comfortable', 'compact'] as TableDensity[]).forEach(function (mode) {
                var btn = document.createElement('button');
                btn.type = 'button';
                btn.className = 'list-density-btn' + (density === mode ? ' is-active' : '');
                btn.setAttribute('role', 'radio');
                btn.setAttribute('data-table-density-opt', mode);
                btn.setAttribute('aria-checked', density === mode ? 'true' : 'false');
                btn.textContent = mode === 'compact' ? labels.densityCompact : labels.densityComfort;
                btn.addEventListener('click', function () {
                    saveDensity(table, mode);
                    applyDensity(table);
                    Array.prototype.forEach.call(densityRow.querySelectorAll<HTMLElement>('[data-table-density-opt]'), function (el: HTMLElement) {
                        var active = el.getAttribute('data-table-density-opt') === mode;
                        el.classList.toggle('is-active', active);
                        el.setAttribute('aria-checked', active ? 'true' : 'false');
                    });
                    syncWrapScroll(table);
                });
                densityRow.appendChild(btn);
            });
            panel.appendChild(densityRow);
        }

        if (cols.length > 0) {
            var sep = document.createElement('div');
            sep.className = 'list-columns-sep';
            panel.appendChild(sep);
            var colGroup = document.createElement('div');
            colGroup.className = 'list-columns-group';
            colGroup.textContent = labels.colGroup;
            panel.appendChild(colGroup);
        }

        cols.forEach(function (col) {
            var label = document.createElement('label');
            label.className = 'checkbox list-columns-item';
            var box = document.createElement('input');
            box.type = 'checkbox';
            box.checked = hidden.indexOf(col.key) < 0;
            box.setAttribute('data-col-vis', col.key);
            box.addEventListener('change', function () {
                var next = storedColumns(table).filter(function (k) { return k !== col.key; });
                if (!box.checked) { next.push(col.key); }
                next.sort();
                saveColumns(table, next);
                applyHidden(table, next);
                syncWrapScroll(table);
            });
            var text = document.createElement('span');
            text.textContent = col.label;
            label.appendChild(box);
            label.appendChild(text);
            panel.appendChild(label);
        });

        // 一键复位列显隐、固定列、列宽与密度
        var resetSep = document.createElement('div');
        resetSep.className = 'list-columns-sep';
        panel.appendChild(resetSep);
        var resetBtn = document.createElement('button');
        resetBtn.type = 'button';
        resetBtn.className = 'btn btn-sm btn-ghost list-columns-reset';
        resetBtn.setAttribute('data-col-reset', '');
        resetBtn.textContent = labels.colReset;
        resetBtn.addEventListener('click', function () {
            ephemeralHidden.delete(table);
            removePref(columnsKey + ':' + tableKey(table));
            removePref(widthsKey + ':' + tableKey(table));
            removePref(densityKey + ':' + tableKey(table));
            removePref(pinsKey + ':' + tableKey(table));
            applyHidden(table, []);
            applyWidths(table);
            applyDensity(table);
            applyPins(table);
            syncWrapScroll(table);
            panel.remove();
            document.removeEventListener('click', close, true);
            document.removeEventListener('keydown', onKey, true);
            anchor.focus();
        });
        panel.appendChild(resetBtn);

        var wrap = anchor.closest('.list-card-tools') || anchor;
        wrap.appendChild(panel);
        function close(e: Event) {
            var target = e.target as Element | null;
            if (panel.contains(target as Node) || anchor.contains(target as Node)) { return; }
            panel.remove();
            document.removeEventListener('click', close, true);
            document.removeEventListener('keydown', onKey, true);
        }
        function onKey(e: KeyboardEvent) {
            if (e.key === 'Escape') {
                panel.remove();
                document.removeEventListener('click', close, true);
                document.removeEventListener('keydown', onKey, true);
                anchor.focus();
            }
        }
        // 捕获阶段：同一次点击不会再把它立刻关掉。
        setTimeout(function () {
            document.addEventListener('click', close, true);
            document.addEventListener('keydown', onKey, true);
        }, 0);
    }

    function nextHref(scope: ParentNode): string | null {
        var pages = scope.querySelector('nav.pagination .pagination-pages');
        var last = pages && pages.lastElementChild;
        if (!last || last.tagName !== 'A') { return null; }
        return (last as HTMLAnchorElement).getAttribute('href');
    }

    function createState(card: HTMLElement, table: HTMLTableElement): ListViewState {
        var loader = document.createElement('div');
        loader.className = 'list-view-loader';
        loader.textContent = labels.loading;
        loader.hidden = true;
        card.appendChild(loader);
        var initialNext = nextHref(card);
        return {
            card: card, table: table,
            initialNext: initialNext, next: initialNext,
            active: false, finished: false,
            appendedRows: [], formHost: null, loader: loader
        };
    }

    function resetInfinite(st: ListViewState) {
        st.request?.abort();
        st.request = undefined;
        st.appendedRows.forEach(function (row) { row.remove(); });
        st.appendedRows = [];
        if (st.formHost) { st.formHost.remove(); st.formHost = null; }
        st.next = st.initialNext;
        st.finished = false;
        st.loader.hidden = true;
        st.card.classList.remove('is-infinite');
    }

    function updateInfiniteState(st: ListViewState) {
        var infinite = isCardMode() && mobileQuery.matches && !!st.initialNext;
        st.active = infinite;
        if (!infinite) {
            resetInfinite(st);
            return;
        }
        st.card.classList.add('is-infinite');
        if (!st.finished) { st.next = st.next || st.initialNext; }
        st.loader.hidden = !st.request;
        bindScroll();
    }

    function endInfinite(st: ListViewState) {
        st.finished = true;
        st.next = null;
        st.loader.hidden = true;
    }

    function formHost(st: ListViewState): HTMLElement {
        if (st.formHost) { return st.formHost; }
        var host = document.createElement('div');
        host.className = 'list-view-appended-forms';
        host.hidden = true;
        st.card.appendChild(host);
        st.formHost = host;
        return host;
    }

    function broadcastRescan(el: Element) {
        document.dispatchEvent(new CustomEvent('wb:rescan', { detail: { el: el } }));
    }

    function appendNextPage(st: ListViewState, doc: Document) {
        var remoteTable = doc.querySelector('table.data-table') as HTMLTableElement | null;
        if (!remoteTable) { endInfinite(st); return; }
        var rows = dataRows(remoteTable);
        if (!rows.length) { endInfinite(st); return; }

        var body = st.table.tBodies && st.table.tBodies[0];
        if (!body) { endInfinite(st); return; }

        var referenced: string[] = [];
        var appended: HTMLTableRowElement[] = [];
        rows.forEach(function (row) {
            var id = row.getAttribute('form');
            if (id) { referenced.push(id); }
            Array.prototype.forEach.call(row.querySelectorAll('[form]'), function (el: Element) {
                var formID = el.getAttribute('form');
                if (formID) { referenced.push(formID); }
            });
            var clone = document.importNode(row, true) as HTMLTableRowElement;
            clone.setAttribute('data-infinite-row', '');
            body.appendChild(clone);
            appended.push(clone);
            st.appendedRows.push(clone);
        });

        if (referenced.length) {
            var host = formHost(st);
            var unique: { [id: string]: boolean } = {};
            referenced.forEach(function (id) {
                if (unique[id] || document.getElementById(id)) { return; }
                unique[id] = true;
                var form = doc.getElementById(id);
                if (form) { host.appendChild(document.importNode(form, true)); }
            });
            broadcastRescan(host);
        }

        applyHidden(st.table, storedColumns(st.table));
        applyWidths(st.table);
        appended.forEach(broadcastRescan);
        // 追加行后通知所属选择范围重算全选框/半选态与已选数量。
        broadcastRescan(st.table);

        st.next = nextHref(doc);
        if (!st.next) { endInfinite(st); }
    }

    function loadNext(st: ListViewState) {
        if (!st.active || st.request || st.finished || !st.next) { return; }
        if (!isCardMode() || !mobileQuery.matches) { return; }
        var url = st.next;
        const request = st.request = new AbortController();
        st.loader.hidden = false;
        fetch(url, { signal: request.signal, redirect: 'error', credentials: 'same-origin', headers: { 'Accept': 'text/html' } })
            .then(function (res) {
                if (!res.ok) { throw new Error('HTTP ' + res.status); }
                return res.text();
            })
            .then(function (html) {
                if (st.request !== request || !st.active || !st.table.isConnected) return;
                appendNextPage(st, new DOMParser().parseFromString(html, 'text/html'));
            })
            .catch(function () { /* 网络失败保留 next，下次滚动重试 */ })
            .finally(function () {
                if (st.request !== request) return;
                st.request = undefined;
                st.loader.hidden = true;
            });
    }

    function checkScroll() {
        if (!isCardMode() || !mobileQuery.matches) { return; }
        var scroller = scrollRoot || document.documentElement;
        var progress = (scroller.scrollTop + scroller.clientHeight) / Math.max(scroller.scrollHeight, 1);
        if (progress < 0.8) { return; }
        states.forEach(function (st) {
            if (st.active && !st.request && !st.finished && st.next) { loadNext(st); }
        });
    }

    function scheduleScrollCheck() {
        checkScroll();
    }

    function bindScroll() {
        if (scrollBound) { return; }
        scrollBound = true;
        (scrollRoot || window).addEventListener('scroll', scheduleScrollCheck, { passive: true });
        window.addEventListener('resize', scheduleScrollCheck, { passive: true });
    }

    function hasTools(card: HTMLElement): boolean {
        return !!card.querySelector('[data-list-view-toggle]');
    }

    function buildTools(card: HTMLElement): HTMLElement {
        var tools = document.createElement('div');
        tools.className = 'list-card-tools';
        // 页面自带视图开关时（data-list-custom-view），只补字段显示与刷新，
        // 不再生成第二份「卡片 / 列表」切换。
        if (!card.querySelector('[data-list-custom-view]')) {
            var toggle = document.createElement('button');
            toggle.type = 'button';
            toggle.className = 'list-tool-btn';
            toggle.setAttribute('data-list-view-toggle', '');
            var label = document.createElement('span');
            label.className = 'list-tool-label';
            toggle.appendChild(label);
            tools.appendChild(toggle);
        }

        var cols = document.createElement('button');
        cols.type = 'button';
        cols.className = 'list-tool-btn';
        cols.setAttribute('data-list-columns-toggle', '');
        cols.setAttribute('aria-label', labels.columns);
        cols.setAttribute('title', labels.columns);
        cols.textContent = '▤';
        tools.appendChild(cols);

        var refresh = document.createElement('button');
        refresh.type = 'button';
        refresh.className = 'list-tool-btn';
        refresh.setAttribute('data-list-refresh', '');
        refresh.setAttribute('aria-label', labels.refresh);
        refresh.setAttribute('title', labels.refresh);
        refresh.textContent = '↻';
        tools.appendChild(refresh);
        ensureExportButton(card, tools);
        return tools;
    }

    function ensureExportButton(card: HTMLElement, tools: Element | null) {
        const cfg = card.querySelector('template[data-export-url]');
        if (!tools || !cfg) { return; }
        var exportURL = (cfg.getAttribute('data-export-url') || '').trim();
        if (!exportURL || tools.querySelector('[data-list-export]')) { return; }
        var btn = document.createElement('button');
        btn.type = 'button';
        btn.className = 'list-tool-btn';
        btn.setAttribute('data-list-export', '');
        var exportLabel = cfg.getAttribute('data-export-label') || '';
        btn.setAttribute('aria-label', exportLabel);
        btn.setAttribute('title', exportLabel);
        var svgNS = 'http://www.w3.org/2000/svg';
        var svg = document.createElementNS(svgNS, 'svg');
        svg.setAttribute('viewBox', '0 0 24 24');
        svg.setAttribute('fill', 'none');
        svg.setAttribute('stroke', 'currentColor');
        svg.setAttribute('stroke-width', '2');
        svg.setAttribute('stroke-linecap', 'round');
        svg.setAttribute('stroke-linejoin', 'round');
        svg.setAttribute('aria-hidden', 'true');
        ['M12 3v12', 'm7 10 5 5 5-5', 'M5 21h14'].forEach(function (d) {
            var path = document.createElementNS(svgNS, 'path');
            path.setAttribute('d', d);
            svg.appendChild(path);
        });
        btn.appendChild(svg);
        var before = tools.querySelector('[data-list-columns-toggle]') || tools.querySelector('[data-list-refresh]');
        if (before) {
            tools.insertBefore(btn, before);
        } else {
            tools.appendChild(btn);
        }
    }

    function initCard(card: HTMLElement) {
        if (card.hasAttribute('data-list-view-ready')) { return; }
        var table = card.querySelector('table.data-table') as HTMLTableElement | null;
        if (!table) { return; }
        card.setAttribute('data-list-view-ready', '1');
        table.setAttribute('data-list-view-table', '');
        applyHidden(table, storedColumns(table));

        if (!hasTools(card)) {
            // 选择器列表不按书写顺序优先：`.card-header` 会先匹配到 header 本身，
            // 已有动作区的卡片因此会多出一个动作区。先精确找动作区，再退回 header / 工具栏。
            var actions = card.querySelector<HTMLElement>(':scope > .card-header > .list-card-actions');
            if (!actions) {
                actions = card.querySelector<HTMLElement>(':scope > .card-header') ||
                          card.querySelector<HTMLElement>(':scope > .list-toolbar');
            }
            if (actions && actions.classList.contains('list-card-actions')) {
                actions.appendChild(buildTools(card));
            } else if (actions) {
                var holder = document.createElement('div');
                holder.className = 'list-card-actions';
                holder.appendChild(buildTools(card));
                actions.appendChild(holder);
            } else {
                var bar = document.createElement('div');
                bar.className = 'list-card-head';
                bar.appendChild(buildTools(card));
                var anchor: Element = table.closest('.table-wrap') || table;
                if (anchor.parentNode) { anchor.parentNode.insertBefore(bar, anchor); }
            }
        } else {
            ensureExportButton(card, card.querySelector('.list-card-tools'));
        }

        var st = createState(card, table);
        states.push(st);
        updateInfiniteState(st);
    }

    function closeActionDetails(keep: Element | null) {
        if (typeof document.querySelectorAll !== 'function') { return; }
        Array.prototype.forEach.call(document.querySelectorAll('td.col-actions > details[open]'), function (d: Element) {
            if (keep && d === keep) { return; }
            if (typeof d.removeAttribute === 'function') { d.removeAttribute('open'); }
        });
    }

    document.addEventListener('click', function (e) {
        var target = e.target as Element | null;
        if (!target) { return; }
        var inDetails = typeof target.closest === 'function' ? target.closest('td.col-actions > details') : null;
        closeActionDetails(inDetails);
        if (typeof target.closest !== 'function') { return; }
        var toggle = target.closest('[data-list-view-toggle]');
        if (toggle && toggle !== document.body) {
            e.preventDefault();
            setMode(isCardMode() ? 'list' : 'cards', true);
            return;
        }
        var columns = target.closest('[data-list-columns-toggle]');
        if (columns && columns !== document.body) {
            e.preventDefault();
            var card = columns.closest('.list-card');
            var table = card && card.querySelector('table.data-table') as HTMLTableElement | null;
            if (table) { columnPanel(table, columns as HTMLElement); }
            return;
        }
        var refresh = target.closest('[data-list-refresh]');
        if (refresh && refresh !== document.body && refresh !== document.documentElement) {
            e.preventDefault();
            location.reload();
        }
    });

    document.addEventListener('keydown', function (e) {
        if (e.key === 'Escape') { closeActionDetails(null); }
    });

    if (typeof mobileQuery.addEventListener === 'function') {
        mobileQuery.addEventListener('change', function () {
            if (storedMode() === null) { setMode(mobileQuery.matches ? 'cards' : 'list', false); }
        });
    }

    /* 手机快捷行只代理选择。原表单保留字段、联动与提交行为，展开时才移入面板。 */
    const mobileSources = '.filter-card, form.filter-fields, form[data-auto-filter], form.page-context:has(+ form.page-context)';

    function renderShortcuts(row: HTMLElement, sources: HTMLElement[]) {
        row.replaceChildren();
        const pairedScope = sources.some(source => source.querySelector('select:is([name="project"],[name="projectId"])')) &&
            sources.some(source => source.querySelector('select:is([name="site"],[name="siteId"])'));
        function shortcut(label: string, scope = false) {
            const select = document.createElement('select');
            select.className = 'form-select';
            select.setAttribute('aria-label', label);
            select.setAttribute('data-wb-native', '');
            if (pairedScope && scope) {
                const prefix = document.createElement('label');
                prefix.textContent = label;
                prefix.appendChild(select);
                row.appendChild(prefix);
            } else row.appendChild(select);
            return select;
        }
        for (const source of sources) {
            const groups = new Set<string>();
            for (const field of source.querySelectorAll<HTMLSelectElement | HTMLInputElement>(
                'select[name]:not([multiple]), .wb-seg input[type="radio"][name]:checked'
            )) {
                if (row.childElementCount >= 2) return;
                const form = field.form;
                if (!form || form.method !== 'get' || field.matches(':disabled') ||
                    field.closest('[hidden], [data-ui-multiselect], [data-wb-daterange], [data-customer-pick]')) continue;
                const label = filterFieldLabel(form, field, field.name);
                if (field instanceof HTMLSelectElement) {
                    if (!field.options.length || field.hasAttribute('data-options-from')) continue;
                    const quick = shortcut(label, field.matches('[name="project"],[name="projectId"],[name="site"],[name="siteId"]'));
                    for (const option of field.options) {
                        const item = new Option(option.label, option.value);
                        item.disabled = option.matches(':disabled');
                        item.hidden = option.hidden;
                        quick.add(item);
                    }
                    quick.selectedIndex = field.selectedIndex;
                    quick.addEventListener('change', () => {
                        field.selectedIndex = quick.selectedIndex;
                        field.dispatchEvent(new Event('change', { bubbles: true }));
                        if (!form.hasAttribute('data-auto-filter') && !field.hasAttribute('data-auto-submit')) submitFilterForm(form);
                    });
                } else {
                    if (groups.has(field.name)) continue;
                    groups.add(field.name);
                    const quick = shortcut(label);
                    const radios = Array.from(form.querySelectorAll<HTMLInputElement>('input[type="radio"]'))
                        .filter(radio => radio.name === field.name);
                    for (const radio of radios) {
                        const item = new Option(radio.labels?.[0]?.textContent?.trim() || radio.value, radio.value);
                        item.disabled = radio.matches(':disabled');
                        quick.add(item);
                    }
                    quick.value = field.value;
                    quick.addEventListener('change', () => radios[quick.selectedIndex]?.click());
                }
            }
            const links = Array.from(source.querySelectorAll<HTMLAnchorElement>(':scope > .filter-row > a[href]'));
            if (links.length && row.childElementCount < 2) {
                const quick = shortcut(source.querySelector('.filter-row > .text-mute')?.textContent?.trim() || labels.filter);
                for (const link of links) quick.add(new Option(link.textContent?.trim(), link.href, false, link.getAttribute('aria-current') === 'page'));
                quick.addEventListener('change', () => links[quick.selectedIndex]?.click());
            }
        }
    }

    // 只保存打开时的字段值。取消后同步原生控件及其增强外观，不复制表单或选项树。
    function snapshotFilters(forms: HTMLFormElement[]) {
        const fields = forms.flatMap(form => Array.from(form.querySelectorAll<HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement>(
            'input:not([type="file"]), select, textarea'
        )));
        const snapshot = fields.map(field => ({
            field, value: field.value,
            checked: field instanceof HTMLInputElement && field.checked,
            selected: field instanceof HTMLSelectElement ? Array.from(field.options, opt => opt.selected) : []
        }));
        return () => {
            const changed: HTMLElement[] = [];
            for (const { field, value, checked, selected } of snapshot) {
                if (field instanceof HTMLSelectElement) {
                    if (Array.from(field.options).every((opt, i) => opt.selected === selected[i])) continue;
                    Array.from(field.options).forEach((opt, i) => { opt.selected = selected[i]; });
                } else if (field instanceof HTMLInputElement && field.matches('[type="radio"], [type="checkbox"]')) {
                    if (field.checked === checked) continue;
                    field.checked = checked;
                } else {
                    if (field.value === value) continue;
                    field.value = value;
                }
                changed.push(field);
            }
            for (const field of changed) {
                field.dispatchEvent(new Event('input', { bubbles: true }));
                field.dispatchEvent(new Event('change', { bubbles: true }));
            }
        };
    }

    function setupFilterDraft(forms: HTMLFormElement[], host: HTMLElement, drawer: HTMLElement) {
        if (!forms.length) return;
        const footer = document.createElement('footer');
        footer.className = 'mobile-filter-footer';
        const reset = document.createElement('button');
        reset.type = 'button';
        reset.className = 'btn btn-ghost';
        reset.textContent = labels.filterReset;
        const apply = document.createElement('button');
        apply.type = 'button';
        apply.className = 'btn btn-primary';
        apply.dataset.mobileFilterApply = '';
        apply.setAttribute('aria-live', 'polite');
        footer.append(reset, apply);
        drawer.append(footer);

        let restore: (() => void) | undefined;
        let pending: AbortController | undefined;
        let timer: number | undefined;
        let current = forms[0];
        // 相邻的独立工程、站点表单不能拼接提交。工程有变时优先切换工程。
        const project = forms.length > 1 ? forms[0].querySelector<HTMLSelectElement>('select:is([name="project"],[name="projectId"])') : null;
        let initialProject = project?.value;
        let restoring = false;
        const pageTotal = (card: Element | null) => card?.nextElementSibling?.matches('.list-card')
            ? card.nextElementSibling.querySelector<HTMLElement>('nav.pagination[data-filter-total]')?.dataset.filterTotal : undefined;
        function showTotal(total?: string) {
            apply.textContent = total && /^\d+$/.test(total) ? labels.filterResults.replace('{n}', total) : labels.filterApply;
        }
        function cancelPreview() {
            window.clearTimeout(timer);
            pending?.abort();
            pending = undefined;
        }
        function preview() {
            cancelPreview();
            showTotal();
            const form = current;
            // 仅预览有明确总数来源的同源 GET，绝不以当前页行数推算结果。
            if (!form.hasAttribute('data-auto-filter') || !ui.filterURL || !form.checkValidity() ||
                (form.dataset.filterTotal === undefined && pageTotal(host) === undefined)) return;
            const url = new URL(ui.filterURL(form), location.href);
            if (url.origin !== location.origin) return;
            timer = window.setTimeout(async () => {
                const ctrl = new AbortController();
                pending = ctrl;
                try {
                    const response = await fetch(url, { credentials: 'same-origin', redirect: 'error', signal: ctrl.signal });
                    if (!response.ok) throw new Error('HTTP ' + response.status);
                    const html = await response.text();
                    if (pending !== ctrl || !form.isConnected) return;
                    const doc = new DOMParser().parseFromString(html, 'text/html');
                    const matches = Array.from(doc.querySelectorAll<HTMLFormElement>('form[data-auto-filter]')).filter(candidate =>
                        candidate.getAttribute('action') === form.getAttribute('action') && candidate.id === form.id);
                    if (matches.length !== 1) return;
                    showTotal(matches[0].dataset.filterTotal ?? pageTotal(matches[0].closest('.filter-card')));
                } catch (error) {
                    if (!ctrl.signal.aborted) console.warn('筛选结果预览失败', error);
                }
            }, 350);
        }
        function onEdit(event: Event) {
            const field = event.target;
            if (!(field instanceof HTMLElement)) return;
            const form = field.closest('form');
            if (!form || !forms.includes(form)) return;
            if (field.hasAttribute('data-auto-submit')) event.stopPropagation();
            if (!restore || restoring || event instanceof InputEvent && event.isComposing) return;
            current = project && project.value !== initialProject ? forms[0] : form;
            if (event.type === 'input') renderFilterSummary(form);
            preview();
        }
        for (const name of ['input', 'change', 'wb:multiselect:change', 'wb:daterange:commit', 'wb:customer-picked']) {
            drawer.addEventListener(name, onEdit);
        }
        drawer.addEventListener('submit', event => {
            if (event.target instanceof HTMLFormElement && event.target.dataset.filterDraft) event.preventDefault();
        });
        function revert() {
            restoring = true;
            restore?.();
            restoring = false;
            for (const form of forms) {
                form.dispatchEvent(new Event('wb:filter-draft'));
                renderFilterSummary(form);
            }
        }
        reset.addEventListener('click', () => {
            const link = current.querySelector<HTMLAnchorElement>('a[data-filter-reset][href]');
            if (link) {
                cancelPreview();
                link.click();
                return;
            }
            revert();
            cancelPreview();
            showTotal(current.dataset.filterTotal ?? pageTotal(host));
        });
        apply.addEventListener('click', () => {
            if (!restore || !current.reportValidity()) return;
            cancelPreview();
            apply.disabled = true;
            delete current.dataset.filterDraft;
            submitFilterForm(current);
        });
        return {
            open() {
                current = forms[0];
                initialProject = project?.value;
                apply.disabled = false;
                restore = snapshotFilters(forms);
                for (const form of forms) {
                    form.dataset.filterDraft = '1';
                    form.dispatchEvent(new Event('wb:filter-draft'));
                }
                showTotal(current.dataset.filterTotal ?? pageTotal(host));
            },
            cancel() {
                cancelPreview();
                revert();
                restore = undefined;
                for (const form of forms) delete form.dataset.filterDraft;
            }
        };
    }

    function setupMobileFilter(host: HTMLElement) {
        if (!mobileQuery.matches || host.closest('.mobile-filter-body, [data-mobile-filter-ready]') || host.querySelector(':scope > .mobile-filter-toolbar') ||
            host.matches('form') && host.closest('.filter-card')) return;
        const source = host instanceof HTMLFormElement ? host : host.querySelector<HTMLElement>('.filter-bar');
        if (!source || source.hidden || host.hidden || !source.querySelector('select, input:not([type="hidden"]), button, a')) return;
        // 单独日期表单只有一个区间与重置，保留在原容器内，随宿主显隐。
        if (source.matches('form:has(> [data-wb-daterange]):not(:has(> :not([data-wb-daterange], input[type="hidden"])))')) return;
        const sources = [source];
        const next = host.nextElementSibling;
        if (host instanceof HTMLFormElement && next instanceof HTMLFormElement &&
            next.matches('form.filter-fields, form.page-context, form[data-auto-filter]') && !next.hidden && host.action === next.action &&
            host.querySelector('select:is([name="project"],[name="projectId"])') &&
            next.querySelector('select:is([name="site"],[name="siteId"])')) sources.push(next);
        const toolbar = document.createElement('div');
        toolbar.className = 'mobile-filter-toolbar';
        const row = document.createElement('div');
        row.className = 'mobile-filter-shortcuts';
        const label = labels.filter;
        var btn = document.createElement('button');
        btn.type = 'button';
        btn.className = 'btn btn-sm btn-ghost list-filter-toggle';
        btn.setAttribute('data-mobile-filter-toggle', '');
        btn.setAttribute('aria-haspopup', 'dialog');
        btn.setAttribute('aria-expanded', 'false');
        btn.textContent = label;
        const count = document.createElement('span');
        count.className = 'mobile-filter-count';
        btn.append(count);
        toolbar.append(row, btn);
        const price = source.querySelector<HTMLAnchorElement>('a[data-price-toggle]');
        const priceSlot = document.createComment('price');
        if (price) {
            price.before(priceSlot);
            btn.before(price);
        }
        const forms = sources.flatMap(el => el instanceof HTMLFormElement ? [el] :
            Array.from(el.querySelectorAll<HTMLFormElement>('form'))).filter(form => form.method === 'get');
        function updateCount() {
            if (forms.some(form => form.dataset.filterDraft)) return;
            let total = 0;
            for (const form of forms) {
                for (const field of form.querySelectorAll<HTMLInputElement | HTMLSelectElement>('input[name], select[name]')) {
                    if (field.matches(':disabled') || field.name in FILTER_SCOPE_KEYS || !field.value.trim() ||
                        field.matches('input[type="hidden"]:not([data-filter-label]), input:is([type="checkbox"],[type="radio"]):not(:checked)')) continue;
                    if (field instanceof HTMLSelectElement && !field.multiple && !Array.from(field.options).some(opt => !opt.value)) continue;
                    total += field instanceof HTMLSelectElement ? field.selectedOptions.length : 1;
                }
            }
            count.textContent = total ? String(total) : '';
        }
        updateCount();
        // 多选、搜索与日期直接用原控件，表单随控件一起保留，不丢失关联和事件。
        const inline = Array.from(source.querySelectorAll<HTMLElement>(
            ':scope > form.filter-fields > .filter-field:has(> [data-ui-multiselect])'
        )).slice(0, 2);
        if (!inline.length) {
            renderShortcuts(row, sources);
            if (!row.childElementCount) {
                const form = source instanceof HTMLFormElement ? source : source.querySelector('form.filter-fields');
                const field = form?.querySelector<HTMLElement>(
                    ':scope > .filter-field:has(> [data-wb-search], > input[type="search"], > input[type="text"]), :scope > [data-wb-daterange]'
                );
                if (field) inline.push(field);
            }
        }
        const sync = () => {
            if (!drawer.hidden) return;
            updateCount();
            if (!inline.length) renderShortcuts(row, sources);
        };
        source.before(toolbar);
        // 后台顶栏在滚动容器外。吸顶主体需覆盖整个筛选卡，不能局限于自身高度。
        const sticky = host.matches('.filter-card') ? host :
            toolbar.closest<HTMLElement>('.action-row') || toolbar;
        sticky.classList.add('mobile-filter-sticky');
        if (inline.length) {
            for (const el of inline) el.classList.add('mobile-filter-inline');
            row.append(source);
        }
        for (const el of sources) {
            el.setAttribute('data-mobile-filter-ready', '');
            el.addEventListener('input', updateCount);
            el.addEventListener('change', sync);
            el.addEventListener('wb:multiselect:change', sync);
        }

        var scrim = document.createElement('div');
        scrim.className = 'mobile-filter-scrim';
        scrim.hidden = true;
        var drawer = document.createElement('aside');
        drawer.className = 'mobile-filter-drawer';
        drawer.setAttribute('role', 'dialog');
        drawer.setAttribute('aria-modal', 'true');
        drawer.setAttribute('aria-label', label);
        drawer.hidden = true;
        var head = document.createElement('header');
        head.className = 'mobile-filter-head';
        var title = document.createElement('span');
        title.textContent = label;
        var close = document.createElement('button');
        close.type = 'button';
        close.className = 'btn btn-sm btn-ghost';
        close.setAttribute('data-mobile-filter-close', '');
        close.textContent = labels.close;
        head.appendChild(title);
        head.appendChild(close);
        var body = document.createElement('div');
        body.className = 'mobile-filter-body';
        drawer.appendChild(head);
        drawer.appendChild(body);
        const draft = setupFilterDraft(forms, host, drawer);
        document.body.appendChild(scrim);
        document.body.appendChild(drawer);

        function open() {
            if (!drawer.hidden || !mobileQuery.matches) return;
            draft?.open();
            body.append(...sources);
            scrim.hidden = false;
            drawer.hidden = false;
            document.body.classList.add('mobile-filter-open');
            btn.setAttribute('aria-expanded', 'true');
            body.scrollTop = 0;
            close.focus({ preventScroll: true });
        }
        function closeDrawer() {
            if (drawer.hidden) return;
            draft?.cancel();
            if (inline.length) row.append(...sources);
            else toolbar.after(...sources);
            scrim.hidden = true;
            drawer.hidden = true;
            sync();
            document.body.classList.remove('mobile-filter-open');
            btn.setAttribute('aria-expanded', 'false');
            if (mobileQuery.matches) btn.focus({ preventScroll: true });
        }
        var onKeydown = function (e: KeyboardEvent) {
            if (!e.defaultPrevented && e.key === 'Escape' && !drawer.hidden && !document.body.classList.contains('drawer-open')) { closeDrawer(); }
        };
        btn.addEventListener('click', open);
        close.addEventListener('click', closeDrawer);
        scrim.addEventListener('click', closeDrawer);
        document.addEventListener('keydown', onKeydown);
        mobileFilterCleanups.push({
            toolbar, sources,
            cleanup() {
                closeDrawer();
                for (const el of sources) {
                    el.removeAttribute('data-mobile-filter-ready');
                    el.removeEventListener('input', updateCount);
                    el.removeEventListener('change', sync);
                    el.removeEventListener('wb:multiselect:change', sync);
                }
                if (inline.length) {
                    for (const el of inline) el.classList.remove('mobile-filter-inline');
                    toolbar.after(source);
                }
                if (price) priceSlot.replaceWith(price);
                sticky.classList.remove('mobile-filter-sticky');
                toolbar.remove();
                document.removeEventListener('keydown', onKeydown);
                scrim.remove();
                drawer.remove();
            }
        });
    }

    /* 测量表格操作列单行排列所需的最大自然宽度，写入 --col-actions-fit，
       供 ui.css 的 min(var(--col-actions-fit, 15cqi), 15cqi) 实现「不足 15% 贴合按钮，超出 15% 封顶换行」。 */
    function fitActionColumn(table: HTMLTableElement) {
        var firstCell = table.querySelector<HTMLElement>('tbody td.col-actions');
        if (!firstCell) {
            table.style.removeProperty('--col-actions-fit');
            return;
        }
        var firstStyle = window.getComputedStyle(firstCell);
        if (firstStyle.display !== 'table-cell' || firstCell.offsetParent === null) { return; }

        var maxNeed = 0;
        var th = table.querySelector<HTMLElement>('thead th.col-actions');
        if (th && typeof document.createRange === 'function') {
            var thcs = window.getComputedStyle(th);
            var range = document.createRange();
            range.selectNodeContents(th);
            var thNeed = range.getBoundingClientRect().width +
                (parseFloat(thcs.paddingLeft) || 0) + (parseFloat(thcs.paddingRight) || 0) +
                (parseFloat(thcs.borderLeftWidth) || 0) + (parseFloat(thcs.borderRightWidth) || 0) + 2;
            if (thNeed > maxNeed) { maxNeed = Math.ceil(thNeed); }
        }

        var cells = table.querySelectorAll<HTMLElement>('tbody td.col-actions');
        for (var i = 0; i < cells.length; i++) {
            var td = cells[i];
            if (td.offsetParent === null) { continue; }
            var tdcs = window.getComputedStyle(td);
            var pad = (parseFloat(tdcs.paddingLeft) || 0) + (parseFloat(tdcs.paddingRight) || 0) +
                (parseFloat(tdcs.borderLeftWidth) || 0) + (parseFloat(tdcs.borderRightWidth) || 0);
            var sum = 0;
            var count = 0;
            for (var j = 0; j < td.children.length; j++) {
                var ch = td.children[j] as HTMLElement;
                if (ch.hidden || ch.classList.contains('hidden-form')) { continue; }
                var ccs = window.getComputedStyle(ch);
                if (ccs.display === 'none') { continue; }
                var cw = ch.getBoundingClientRect().width +
                    (parseFloat(ccs.marginLeft) || 0) + (parseFloat(ccs.marginRight) || 0);
                if (cw > 0) {
                    sum += cw;
                    count++;
                }
            }
            if (count > 0) {
                var tdNeed = Math.ceil(sum + Math.max(0, count - 1) * 5 + pad + 2);
                if (tdNeed > maxNeed) { maxNeed = tdNeed; }
            }
        }
        if (maxNeed > 0) {
            table.style.setProperty('--col-actions-fit', maxNeed + 'px');
        }
    }

    function fitAllActionColumns() {
        if (isCardMode()) { return; }
        if (typeof document.querySelectorAll !== 'function' || typeof window.getComputedStyle !== 'function') { return; }
        var tables = document.querySelectorAll<HTMLTableElement>('table.data-table');
        for (var i = 0; i < tables.length; i++) {
            fitActionColumn(tables[i]);
        }
    }

    var FIT_VIEWPORT_CLASS = 'admin-list-fit-viewport';
    var fitRaf = 0;
    var fitRO: ResizeObserver | null = null;
    var fitObserved = new WeakSet<Element>();

    function visibleListCards(): HTMLElement[] {
        if (typeof document.querySelectorAll !== 'function') { return []; }
        var all = document.querySelectorAll<HTMLElement>('.list-card');
        var visible: HTMLElement[] = [];
        for (var i = 0; i < all.length; i++) {
            var card = all[i];
            if (card.hasAttribute && (card.hasAttribute('hidden') || card.hasAttribute('data-no-viewport-fit'))) { continue; }
            visible.push(card);
        }
        return visible;
    }

    function setViewportFitClass(on: boolean) {
        if (!root.classList) { return; }
        if (typeof root.classList.toggle === 'function') {
            root.classList.toggle(FIT_VIEWPORT_CLASS, on);
        } else if (on && typeof root.classList.add === 'function') {
            root.classList.add(FIT_VIEWPORT_CLASS);
        } else if (!on && typeof root.classList.remove === 'function') {
            root.classList.remove(FIT_VIEWPORT_CLASS);
        }
    }

    function clearViewportFit() {
        setViewportFitClass(false);
        if (typeof document.querySelectorAll !== 'function') { return; }
        var wraps = document.querySelectorAll<HTMLElement>('.list-card .table-wrap, .list-card .table-scroll');
        for (var i = 0; i < wraps.length; i++) {
            if (wraps[i].style && typeof wraps[i].style.removeProperty === 'function') {
                wraps[i].style.removeProperty('--list-max-h');
            }
        }
    }

    function syncListViewportHeight() {
        if (isCardMode() || mobileQuery.matches) {
            clearViewportFit();
            return;
        }
        var cards = visibleListCards();
        if (cards.length !== 1) {
            clearViewportFit();
            return;
        }
        var card = cards[0];
        // 编辑/详情页的 .stack 中与主表单或其它大卡片并存时，绝不压缩列表卡片到视口剩余高度。
        var stack = card.parentElement;
        if (stack && typeof stack.querySelector === 'function' && stack.querySelector('form.card-body, form.form-stack, section.card:not(.list-card)')) {
            clearViewportFit();
            return;
        }
        var wrap = card.querySelector('.table-wrap, .table-scroll') as HTMLElement | null;
        if (!wrap || typeof wrap.getBoundingClientRect !== 'function') {
            clearViewportFit();
            return;
        }
        setViewportFitClass(true);
        var viewportBottom = (scrollRoot && typeof scrollRoot.getBoundingClientRect === 'function')
            ? scrollRoot.getBoundingClientRect().bottom
            : (typeof window.innerHeight === 'number' ? window.innerHeight : 0);
        if (!viewportBottom) {
            clearViewportFit();
            return;
        }
        var wrapRect = wrap.getBoundingClientRect();
        var belowHeight = 2;
        var pager = card.querySelector('nav.pagination') as HTMLElement | null;
        if (pager && !pager.hidden && typeof pager.getBoundingClientRect === 'function') {
            belowHeight += pager.getBoundingClientRect().height;
        }
        var bottomGap = 20;
        var avail = Math.floor(viewportBottom - wrapRect.top - belowHeight - bottomGap);
        if (wrap.style && typeof wrap.style.setProperty === 'function') {
            wrap.style.setProperty('--list-max-h', Math.max(240, avail) + 'px');
        }
    }

    function scheduleViewportFit() {
        if (typeof window.requestAnimationFrame !== 'function') {
            syncListViewportHeight();
            return;
        }
        if (fitRaf) { return; }
        fitRaf = window.requestAnimationFrame(function () {
            fitRaf = 0;
            syncListViewportHeight();
        });
    }

    function observeViewportFit() {
        if (typeof ResizeObserver !== 'function') { return; }
        if (!fitRO) {
            fitRO = new ResizeObserver(function () { scheduleViewportFit(); });
        }
        var targets = document.querySelectorAll('.filter-card, .list-card > .list-card-head, .list-card .bulk-bar, .list-card nav.pagination');
        for (var i = 0; i < targets.length; i++) {
            if (!fitObserved.has(targets[i])) {
                fitObserved.add(targets[i]);
                fitRO.observe(targets[i]);
            }
        }
    }

    var mobileFilterCleanups: Array<{ toolbar: HTMLElement; sources: HTMLElement[]; cleanup: () => void }> = [];

    function pruneDetachedStates() {
        for (var i = states.length - 1; i >= 0; i--) {
            const state = states[i];
            if (!state.card.isConnected || !state.card.contains(state.table)) {
                resetInfinite(state);
                state.card.removeAttribute('data-list-view-ready');
                state.loader.remove();
                states.splice(i, 1);
            }
        }
        for (var j = mobileFilterCleanups.length - 1; j >= 0; j--) {
            var item = mobileFilterCleanups[j];
            if (!mobileQuery.matches || !item.toolbar.isConnected || item.sources.some(el => !el.isConnected)) {
                item.cleanup();
                mobileFilterCleanups.splice(j, 1);
            }
        }
    }

    /* ── 筛选条件摘要：已用条件标签、单项移除、清空筛选（保留工程/站点范围） ── */
    var FILTER_SCOPE_KEYS = { project: true, projectId: true, site: true, siteId: true, page: true, size: true, limit: true, csrf_token: true };

    function filterFieldLabel(form: HTMLFormElement, el: Element, fallback: string): string {
        var explicit = el.getAttribute('data-filter-label');
        if (explicit) { return explicit; }
        var id = (el as HTMLElement).id;
        if (id) {
            var lbl = form.querySelector('label[for="' + id + '"]');
            if (lbl && lbl.textContent) { return lbl.textContent.trim(); }
        }
        const aria = el.getAttribute('aria-label') || el.closest('[role="radiogroup"]')?.getAttribute('aria-label');
        if (aria) return aria;
        var box = typeof el.closest === 'function' ? el.closest('.filter-field') : null;
        if (box) {
            var lbl2 = box.querySelector('label, .filter-axis-label');
            if (lbl2 && lbl2.textContent) { return lbl2.textContent.trim(); }
        }
        return fallback;
    }

    function submitFilterForm(form: HTMLFormElement) {
        if (form.dataset.filterDraft) {
            form.dispatchEvent(new Event('change', { bubbles: true }));
            return;
        }
        if (typeof form.requestSubmit === 'function') {
            form.requestSubmit();
        } else {
            form.submit();
        }
    }

    const filterSummaries = new WeakMap<HTMLFormElement, HTMLElement>();

    function renderFilterSummary(form: HTMLFormElement) {
        if (typeof document.createElement !== 'function') { return; }
        var bar = typeof form.closest === 'function' ? form.closest('.filter-bar') : null;
        if (!bar) { return; }
        var chips: Array<{ text: string; remove: () => void }> = [];

        // 普通文本 / 搜索 / 日期输入
        Array.prototype.forEach.call(form.querySelectorAll<HTMLInputElement>('input[name]'), function (inp: HTMLInputElement) {
            var name = inp.name;
            if (inp.matches(':disabled') || !name || (FILTER_SCOPE_KEYS as Record<string, boolean>)[name]) { return; }
            var type = (inp.type || 'text').toLowerCase();
            if (type === 'hidden') {
                // 仅展示带 data-filter-label 的显式业务隐藏筛选（如 attrKey/attrValue）。
                var hLabel = inp.getAttribute('data-filter-label');
                if (hLabel && inp.value.trim()) {
                    chips.push({
                        text: hLabel + '：' + inp.value.trim(),
                        remove: function () {
                            inp.value = '';
                            var pairSel = inp.getAttribute('data-filter-clear-pair');
                            if (pairSel) {
                                Array.prototype.forEach.call(form.querySelectorAll<HTMLInputElement>(pairSel), function (p: HTMLInputElement) {
                                    p.value = '';
                                });
                            }
                            submitFilterForm(form);
                        }
                    });
                }
                return;
            }
            if (type === 'checkbox' || type === 'radio') {
                if (!inp.checked || !inp.value) { return; }
                var lblText = '';
                var wrapLbl = typeof inp.closest === 'function' ? inp.closest('label') : null;
                if (wrapLbl && wrapLbl.textContent) { lblText = wrapLbl.textContent.trim(); }
                var groupLabel = filterFieldLabel(form, inp, name);
                chips.push({
                    text: groupLabel + '：' + (lblText || inp.value),
                    remove: function () {
                        const reset = type === 'radio'
                            ? Array.from(form.querySelectorAll<HTMLInputElement>('input[type="radio"]')).find(item =>
                                item.name === name && item.value === '' && !item.disabled)
                            : undefined;
                        if (reset) reset.checked = true;
                        else inp.checked = false;
                        // change 由 data-auto-filter 提交一次，不能再提交整页覆盖局部读取。
                        (reset || inp).dispatchEvent(new Event('change', { bubbles: true }));
                        // 多选框的原生 change 只更新浮层，点摘要移除与点控件内的 × 一样立即提交。
                        inp.closest('[data-ui-multiselect]')?.dispatchEvent(new CustomEvent('wb:multiselect:commit', { bubbles: true }));
                    }
                });
                return;
            }
            var val = (inp.value || '').trim();
            if (!val) { return; }
            var label = filterFieldLabel(form, inp, name);
            chips.push({
                text: label + '：' + val,
                remove: function () {
                    inp.value = '';
                    inp.dispatchEvent(new Event('input', { bubbles: true }));
                    submitFilterForm(form);
                }
            });
        });

        // 原生 select（单选/多选）
        Array.prototype.forEach.call(form.querySelectorAll<HTMLSelectElement>('select[name]'), function (sel: HTMLSelectElement) {
            var name = sel.name;
            if (sel.matches(':disabled') || !name || (FILTER_SCOPE_KEYS as Record<string, boolean>)[name]) { return; }
            if (!sel.multiple && !Array.from(sel.options).some(option => !option.value && !option.disabled)) return;
            var label = filterFieldLabel(form, sel, name);
            Array.prototype.forEach.call(sel.selectedOptions || [], function (opt: HTMLOptionElement) {
                if (!opt.value) { return; }
                chips.push({
                    text: label + '：' + (opt.textContent || opt.value).trim(),
                    remove: function () {
                        if (sel.multiple) opt.selected = false;
                        else sel.value = '';
                        sel.dispatchEvent(new Event('change', { bubbles: true }));
                    }
                });
            });
        });

        var host = filterSummaries.get(form);
        if (chips.length === 0) {
            if (host) { host.remove(); filterSummaries.delete(form); }
            return;
        }
        if (!host) {
            host = document.createElement('div');
            host.className = 'filter-summary';
            host.setAttribute('data-filter-summary', '');
            host.setAttribute('role', 'status');
            host.setAttribute('aria-live', 'polite');
            filterSummaries.set(form, host);
            bar.appendChild(host);
        }
        host.innerHTML = '';
        var title = document.createElement('span');
        title.className = 'filter-summary-label';
        title.textContent = labels.filterSummary + '：';
        host.appendChild(title);

        chips.forEach(function (chip) {
            var el = document.createElement('span');
            el.className = 'filter-chip';
            var txt = document.createElement('span');
            txt.textContent = chip.text;
            el.appendChild(txt);
            var rm = document.createElement('button');
            rm.type = 'button';
            rm.className = 'filter-chip-remove';
            rm.setAttribute('aria-label', labels.filterRemove + ' ' + chip.text);
            rm.textContent = '×';
            rm.addEventListener('click', function () { chip.remove(); });
            el.appendChild(rm);
            host!.appendChild(el);
        });

        var resetLink = form.querySelector<HTMLAnchorElement>('a[data-filter-reset]');
        if (resetLink && resetLink.href) {
            var clearAll = document.createElement('a');
            clearAll.className = 'filter-summary-clear';
            clearAll.href = resetLink.getAttribute('href') || resetLink.href;
            clearAll.textContent = labels.filterClearAll;
            host.appendChild(clearAll);
        }
    }

    const ui = window.WBUI as WBUIRuntime;
    if (typeof mobileQuery.addEventListener === 'function') {
        mobileQuery.addEventListener('change', () => {
            pruneDetachedStates();
            if (mobileQuery.matches) ui.eachInScope(document, mobileSources, setupMobileFilter);
        });
    }
    ui.register(scope => {
        if (scope instanceof Element) {
            const selector = mobileSources + ', .list-card, table.data-table:not([data-table-labels-only] *)';
            if (!scope.matches(selector) && !scope.querySelector(selector)) return;
        }
        pruneDetachedStates();
        ui.eachInScope(scope, '.list-card', initCard);
        if (mobileQuery.matches) ui.eachInScope(scope, mobileSources, setupMobileFilter);
        ui.eachInScope<HTMLFormElement>(scope, '.filter-card form[data-auto-filter], .mobile-filter-body form[data-auto-filter]', form => {
            renderFilterSummary(form);
            if (!form.hasAttribute('data-filter-summary-bound')) {
                form.setAttribute('data-filter-summary-bound', '1');
                form.addEventListener('change', event => {
                    // 文本已在 input 时同步；失焦时重建摘要会移除用户刚刚按下的清除按钮。
                    if (form.dataset.filterDraft && event.target instanceof HTMLInputElement &&
                        event.target.matches('[type="text"],[type="search"]')) return;
                    renderFilterSummary(form);
                });
            }
        });
        ui.eachInScope<HTMLTableElement>(scope, 'table.data-table:not([data-table-labels-only] *)', table => {
            const card = table.closest<HTMLElement>('.list-card');
            if (card) initCard(card);
            applyWidths(table);
            applyDensity(table);
            bindColumnResizers(table);
            applyPins(table);
            bindTableWrap(table);
            if (!isCardMode()) fitActionColumn(table);
        });
        syncToggles();
        observeViewportFit();
        scheduleViewportFit();
    }, pruneDetachedStates);
    if (typeof window.addEventListener === 'function') {
        window.addEventListener('resize', scheduleViewportFit, { passive: true });
    }
    if (typeof document.addEventListener === 'function') {
        document.addEventListener('change', function (e) {
            var t = e.target as Element | null;
            if (t && t.closest && t.closest('[data-check-all], [data-check-item]')) {
                scheduleViewportFit();
            }
        });
    }
    if (document.fonts && document.fonts.ready && typeof document.fonts.ready.then === 'function') {
        document.fonts.ready.then(function () {
            fitAllActionColumns();
            syncListViewportHeight();
        });
    }
})();
