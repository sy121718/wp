/* ui/transfer_lines.js — 调拨建单的明细行控件（选源仓 → 拉该仓可售的货 → 逐行填件数 / 按商品分组批量选品）。

 * 控件按行编号，inventory_transfer.ts 在提交前将各行组装为 JSON 明细。
 * 候选来自 /api/inventory/transfer/stock-options?warehouseId=…（只回可售 > 0 的行）：
 * 摆一条可售为 0 的货，选中之后必然报「库存不足」—— 那不是信息更全，是把失败推迟到点击之后。
 *
 * 换源仓时清空已选行：留着上一仓的 stockId 会让提交时报「这条货不在源仓」，
 * 而人看上去什么都没做错（他只是换了仓）。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    const WBUI = global.WBUI as WBUIRuntime;

    // rowTemplate 一行明细的骨架。data-index 由 ensureIndex 填，不在这里写死 ——
    // 删行之后下标要重排，写死会让两行撞同一个 index（服务端收成一行）。
    var ROW_HTML = [
        '<div class="transfer-line" data-transfer-line>',
        '  <select class="form-select" data-line-stock></select>',
        '  <input class="form-input" type="number" min="1" step="1" inputmode="numeric" data-line-qty>',
        '  <button type="button" class="btn btn-sm btn-ghost" data-line-remove aria-label="remove">×</button>',
        '</div>'
    ].join('');

    // 源仓可选的货品行（接口原样返回的字段 + 分组元数据）。
    type Endpoint = WPBrowserEndpoints['GET /api/inventory/transfer/stock-options'];
    type StockOption = Pick<NonNullable<NonNullable<Endpoint['data']>[number]>, 'stockId' | 'name' | 'skuCode' | 'availableQuantity'> & {
        productId?: string;
        productName?: string;
        variantLabel?: string;
    };
    function validOptions(v: unknown): v is StockOption[] {
        return Array.isArray(v) && v.every(row => row && typeof row.stockId === 'string' &&
            typeof row.name === 'string' && typeof row.skuCode === 'string' && Number.isSafeInteger(row.availableQuantity) &&
            (row.productId === undefined || typeof row.productId === 'string') &&
            (row.productName === undefined || typeof row.productName === 'string') &&
            (row.variantLabel === undefined || typeof row.variantLabel === 'string'));
    }

    interface ProductGroup {
        key: string;
        title: string;
        items: StockOption[];
    }

    // 控件根：候选缓存在根节点上，删行重绘与批量选品直接复用；_loadSeq 防止快切源仓时旧响应覆写。
    type TransferRoot = HTMLElement & {
        _options?: StockOption[];
        _loadSeq?: number;
        _batchSelected?: Map<string, number>;
        _renderBatch?: () => void;
    };

    // elementOf 事件目标收窄：只有 Element 才有 closest。
    function elementOf(target: EventTarget | null): Element | null {
        return target instanceof Element ? target : null;
    }

    function lineEls(root: Element): Element[] {
        var body = root.querySelector('[data-transfer-lines-body]');
        return body ? (Array.prototype.slice.call(body.querySelectorAll('[data-transfer-line]')) as Element[]) : [];
    }

    // ensureIndex 按当前顺序重排 name（lines[0].stockId / lines[0].quantity …）。
    //
    // 每次都全量重排而不是只补新的：删掉中间一行后，若只重排被删行之后的部分，
    // 前面的下标还停在旧值 —— 两行撞号时服务端把第二行当成「重复 StockID」拒掉。
    function ensureIndex(root: Element) {
        var name = root.getAttribute('data-transfer-lines-name') || 'lines';
        lineEls(root).forEach(function (line, i) {
            var sel = line.querySelector<HTMLSelectElement>('[data-line-stock]');
            var qty = line.querySelector<HTMLInputElement>('[data-line-qty]');
            if (sel) { sel.name = name + '[' + i + '].stockId'; }
            if (qty) { qty.name = name + '[' + i + '].quantity'; }
        });
    }

    function renderOptions(line: Element, options: StockOption[]) {
        const select = line.querySelector<HTMLSelectElement>('[data-line-stock]');
        if (!select) return;
        const keep = select.value;
        select.replaceChildren(new Option('选择货品', ''));
        for (const item of options) {
            const label = (item.name ? item.name + ' · ' : '') + item.skuCode + '（可售 ' + item.availableQuantity + '）';
            select.add(new Option(label, item.stockId, false, item.stockId === keep));
        }
        WBUI.select?.sync(select);
    }

    function fillOptions(root: TransferRoot, options: StockOption[]) {
        root._options = options;
        lineEls(root).forEach(line => renderOptions(line, options));
        root._renderBatch?.();
    }

    function loadOptions(root: TransferRoot, warehouseId: string, signal: AbortSignal) {
        var seq = (root._loadSeq = (root._loadSeq || 0) + 1);
        if (!warehouseId) {
            fillOptions(root, []);
            return;
        }
        var url = root.getAttribute('data-transfer-options-url');
        if (!url) { return; }
        // 工程范围必须随请求带过去：后端按 projectId 解析，缺省会退到默认工程，
        // 在多工程部署下表现为「当前仓的可用库存全是空的」。
        var form = root.closest('form');
        var projectInput = form ? form.querySelector<HTMLInputElement>('input[name="projectId"]') : null;
        var projectID = projectInput ? projectInput.value : '';
        var sep = url.indexOf('?') >= 0 ? '&' : '?';
        const params: Endpoint['input'] = { warehouseId };
        if (projectID) params.projectId = projectID;
        fetch(url + sep + new URLSearchParams(params), { credentials: 'same-origin', redirect: 'error', signal })
            .then(WBUI.writeBase!.readJSON)
            .then(function (j) {
                if (signal.aborted || seq !== root._loadSeq) { return; }
                const data = j.data === null ? [] : j.data;
                if (j.code !== 200 || !validOptions(data)) throw new Error();
                fillOptions(root, data);
                if (!data.length) {
                    var empty = root.querySelector<HTMLElement>('[data-transfer-lines-empty]');
                    if (empty) { empty.hidden = false; }
                }
            })
            .catch(function () {
                if (signal.aborted || seq !== root._loadSeq) { return; }
                // 载入失败不静默：空下拉会让人以为「这个仓没货」，而那与事实相反。
                fillOptions(root, []);
                var empty = root.querySelector<HTMLElement>('[data-transfer-lines-empty]');
                if (empty) {
                    empty.hidden = false;
                    empty.textContent = '可调货品载入失败，请刷新页面重试';
                }
            });
    }

    function addLine(root: TransferRoot, stockId?: string, quantity?: number): Element | null {
        var body = root.querySelector('[data-transfer-lines-body]');
        if (!body) { return null; }
        var wrap = document.createElement('div');
        wrap.innerHTML = ROW_HTML;
        var line = wrap.firstElementChild as Element;
        body.appendChild(line);
        renderOptions(line, root._options || []);
        if (stockId) {
            const sel = line.querySelector<HTMLSelectElement>('[data-line-stock]');
            if (sel) {
                sel.value = stockId;
                WBUI.select?.sync(sel);
            }
        }
        if (quantity && quantity > 0) {
            const qty = line.querySelector<HTMLInputElement>('[data-line-qty]');
            if (qty) qty.value = String(quantity);
        }
        ensureIndex(root);
        return line;
    }

    function groupOptions(options: StockOption[], keyword: string): ProductGroup[] {
        const q = keyword.trim().toLowerCase();
        const groups: ProductGroup[] = [];
        const byKey = new Map<string, ProductGroup>();
        for (const opt of options) {
            const productName = (opt.productName || opt.name || opt.skuCode).trim();
            const variantLabel = (opt.variantLabel || opt.skuCode).trim();
            if (q) {
                const hay = (productName + ' ' + variantLabel + ' ' + opt.name + ' ' + opt.skuCode).toLowerCase();
                if (!hay.includes(q)) continue;
            }
            const key = opt.productId ? 'pid:' + opt.productId : 'name:' + productName.toLowerCase();
            let grp = byKey.get(key);
            if (!grp) {
                grp = { key, title: productName || opt.skuCode, items: [] };
                byKey.set(key, grp);
                groups.push(grp);
            }
            grp.items.push(opt);
        }
        return groups;
    }

    function setupBatchPicker(root: TransferRoot, from: HTMLSelectElement | null, signal: AbortSignal) {
        const panel = root.querySelector<HTMLElement>('[data-transfer-batch-panel]');
        const groupsBox = root.querySelector<HTMLElement>('[data-transfer-batch-groups]');
        const hint = root.querySelector<HTMLElement>('[data-transfer-batch-hint]');
        const search = root.querySelector<HTMLInputElement>('[data-transfer-batch-search]');
        const countEl = root.querySelector<HTMLElement>('[data-transfer-batch-count]');
        const confirmBtn = root.querySelector<HTMLButtonElement>('[data-transfer-batch-confirm]');
        if (!panel || !groupsBox) return;

        const selected = (root._batchSelected = new Map<string, number>());
        const needWhText = root.getAttribute('data-batch-need-wh') || '请先选择源仓';
        const emptyText = root.getAttribute('data-batch-empty') || '没有符合条件的可调货品';
        const qtyPh = root.getAttribute('data-batch-qty-ph') || '调拨数';
        const selectedTpl = root.getAttribute('data-batch-selected-tpl') || '已勾选 {n} 项';

        const syncCount = () => {
            if (countEl) countEl.textContent = selectedTpl.replace('{n}', String(selected.size));
            if (confirmBtn) confirmBtn.disabled = selected.size === 0;
        };

        const render = () => {
            groupsBox.replaceChildren();
            if (!from || !from.value) {
                if (hint) {
                    hint.textContent = needWhText;
                    hint.hidden = false;
                }
                syncCount();
                return;
            }
            const options = root._options || [];
            const groups = groupOptions(options, search ? search.value : '');
            if (!groups.length) {
                if (hint) {
                    hint.textContent = emptyText;
                    hint.hidden = false;
                }
                syncCount();
                return;
            }
            if (hint) hint.hidden = true;

            for (const grp of groups) {
                const details = document.createElement('details');
                details.className = 'card';
                details.open = true;
                details.setAttribute('data-batch-group', '');

                const summary = document.createElement('summary');
                summary.className = 'card-header';
                const title = document.createElement('strong');
                title.textContent = grp.title;
                const badge = document.createElement('span');
                badge.className = 'badge badge-info';
                badge.textContent = String(grp.items.length);
                summary.append(title, ' ', badge);
                details.appendChild(summary);

                const body = document.createElement('div');
                body.className = 'card-body stack';

                for (const item of grp.items) {
                    const row = document.createElement('div');
                    row.className = 'action-row';
                    row.setAttribute('data-batch-item', item.stockId);

                    const label = document.createElement('label');
                    label.className = 'checkbox';
                    const cb = document.createElement('input');
                    cb.type = 'checkbox';
                    cb.value = item.stockId;
                    cb.checked = selected.has(item.stockId);
                    cb.setAttribute('data-batch-check', '');
                    const variantText = document.createElement('span');
                    variantText.textContent = item.variantLabel || item.name || item.skuCode;
                    const code = document.createElement('code');
                    code.textContent = item.skuCode;
                    const avail = document.createElement('span');
                    avail.className = 'badge badge-mute';
                    avail.textContent = String(item.availableQuantity);
                    label.append(cb, ' ', variantText, ' ', code, ' ', avail);

                    const qty = document.createElement('input');
                    qty.type = 'number';
                    qty.className = 'form-input';
                    qty.min = '1';
                    qty.max = String(item.availableQuantity);
                    qty.step = '1';
                    qty.inputMode = 'numeric';
                    qty.placeholder = qtyPh;
                    qty.value = String(selected.get(item.stockId) || 1);
                    qty.setAttribute('data-batch-qty', '');

                    cb.addEventListener('change', () => {
                        if (cb.checked) {
                            const n = Math.min(Math.max(parseInt(qty.value, 10) || 1, 1), item.availableQuantity);
                            qty.value = String(n);
                            selected.set(item.stockId, n);
                        } else {
                            selected.delete(item.stockId);
                        }
                        syncCount();
                    });

                    qty.addEventListener('input', () => {
                        const raw = parseInt(qty.value, 10);
                        if (Number.isFinite(raw) && raw > 0) {
                            const clamped = Math.min(raw, item.availableQuantity);
                            cb.checked = true;
                            selected.set(item.stockId, clamped);
                        } else {
                            cb.checked = false;
                            selected.delete(item.stockId);
                        }
                        syncCount();
                    });

                    row.append(label, qty);
                    body.appendChild(row);
                }

                details.appendChild(body);
                groupsBox.appendChild(details);
            }
            syncCount();
        };

        root._renderBatch = render;

        search?.addEventListener('input', render, { signal });

        root.addEventListener('click', ev => {
            const target = elementOf(ev.target);
            if (!target) return;
            if (target.closest('[data-transfer-batch-toggle]')) {
                panel.hidden = !panel.hidden;
                if (!panel.hidden) {
                    render();
                    search?.focus();
                }
                return;
            }
            if (target.closest('[data-transfer-batch-close]')) {
                panel.hidden = true;
                return;
            }
            if (target.closest('[data-transfer-batch-expand]')) {
                groupsBox.querySelectorAll<HTMLDetailsElement>('details[data-batch-group]').forEach(d => { d.open = true; });
                return;
            }
            if (target.closest('[data-transfer-batch-collapse]')) {
                groupsBox.querySelectorAll<HTMLDetailsElement>('details[data-batch-group]').forEach(d => { d.open = false; });
                return;
            }
            if (target.closest('[data-transfer-batch-confirm]')) {
                if (!selected.size) return;
                const existingByStock = new Map<string, Element>();
                const emptyLines: Element[] = [];
                for (const line of lineEls(root)) {
                    const sel = line.querySelector<HTMLSelectElement>('[data-line-stock]');
                    const val = sel ? sel.value.trim() : '';
                    if (val) existingByStock.set(val, line);
                    else emptyLines.push(line);
                }
                for (const [stockId, qty] of selected.entries()) {
                    const existing = existingByStock.get(stockId);
                    if (existing) {
                        const qtyEl = existing.querySelector<HTMLInputElement>('[data-line-qty]');
                        if (qtyEl) qtyEl.value = String(qty);
                        continue;
                    }
                    const reuse = emptyLines.shift();
                    if (reuse) {
                        const sel = reuse.querySelector<HTMLSelectElement>('[data-line-stock]');
                        const qtyEl = reuse.querySelector<HTMLInputElement>('[data-line-qty]');
                        if (sel) {
                            sel.value = stockId;
                            WBUI.select?.sync(sel);
                        }
                        if (qtyEl) qtyEl.value = String(qty);
                        existingByStock.set(stockId, reuse);
                        continue;
                    }
                    const created = addLine(root, stockId, qty);
                    if (created) existingByStock.set(stockId, created);
                }
                ensureIndex(root);
                selected.clear();
                panel.hidden = true;
                syncCount();
            }
        }, { signal });
    }

    WBUI.registerControl<TransferRoot>('[data-transfer-lines]', 'TransferLines', (root, signal) => {
        const from = root.closest('form')?.querySelector<HTMLSelectElement>('[data-transfer-from]') || null;
        const empty = root.querySelector<HTMLElement>('[data-transfer-lines-empty]');
        const emptyMessage = empty?.textContent || '';
        setupBatchPicker(root, from, signal);

        root.addEventListener('click', e => {
            const target = elementOf(e.target);
            if (target?.closest('[data-transfer-line-add]')) {
                addLine(root);
                return;
            }
            const line = target?.closest('[data-line-remove]')?.closest('[data-transfer-line]');
            if (!line) return;
            line.remove();
            if (lineEls(root).length) ensureIndex(root);
            else addLine(root);
        }, { signal });
        from?.addEventListener('change', () => {
            // 换仓后立即清空旧候选与批量选品状态，避免请求返回前新行仍能选择上一个仓的商品。
            root._options = [];
            root._batchSelected?.clear();
            const search = root.querySelector<HTMLInputElement>('[data-transfer-batch-search]');
            if (search) search.value = '';
            root.querySelector('[data-transfer-lines-body]')?.replaceChildren();
            if (empty) {
                empty.hidden = true;
                empty.textContent = emptyMessage;
            }
            addLine(root);
            root._renderBatch?.();
            loadOptions(root, from.value, signal);
        }, { signal });
        ensureIndex(root);
    });
})(window as WBUIGlobalHost);
