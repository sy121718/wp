/**
 * 商品编辑页的变体清单与每行仓库明细，采用预览后整批保存。
 *
 * 四条规则决定这段脚本的形态：
 * 1. 事件用 document 级委托 —— 抽屉内容是从 <template> 克隆进 DOM 的，逐个绑监听会在
 *    抽屉关闭时失效；委托对克隆前后的元素一视同仁。
 * 2. 「生成」是一次**不落库**的取数：POST 到 /api/product/variant/preview，把返回的行
 *    按清单行的同一种结构（<template data-variant-row-tpl>）追加进 DOM。
 * 3. 「保存」交给写基座（ui/write-base.js）：清单行不是具名控件，基座收不到它们，
 *    因此这里注册一个 data-write-builder —— 把清单如实组装成 rows；组合合法性与唯一性
 *    一律由服务端重算（前端提交的形状不作数）。
 * 4. 仓库明细（B8）**跟着变体行走**：每个变体行后面跟一个隐藏的明细行，
 *    打开时把该变体的货行渲染进面板。提交时每个变体的 stocks 由面板 DOM 组装 ——
 *    嵌套数组没有表单语法，只能走 builder（同第 3 条）。
 *
 * 文案一律从 data-msg-* / data-write-* / 面板里的 aria-label 取（服务端按当前语言渲染），
 * 脚本里不写死文案。清单全页唯一（一页只编辑一个商品），查询都用 document 作用域。
 */

type VariantStockRow = Pick<import('./application-json.generated.js').VariantStockRowResp, 'stockId' | 'warehouseId' | 'skuCode' | 'quantity'>;
type VariantWriteRow = Omit<import('./application-json.generated.js').VariantListResp, 'stocks'> & { stocks?: VariantStockRow[] };
type VariantPreviewRow = import('./browser-contracts.generated.js').VariantPreviewResp;

/** 明细行上由服务端按语言渲染的提示文案。 */
interface VariantStockI18n {
    qtyLabel: string;
    untracked: string;
    unlimited: string;
    remove: string;
    duplicate: string;
}

/** 预览接口的 JSON 回执（只读取本表消费的字段）。 */
type VariantPreviewBody = WPHTTP<import('./browser-contracts.generated.js').PreviewVariantResp>;

(function (global: WBUITemplatesHost) {
    'use strict';

    // 本脚本用到基座的控件登记与轻提示，收窄到公共控件树的完整形状。
    var ui = global.WBUI as WBUIRuntime | undefined;

    function variantListBody(): Element | null {
        return global.document.querySelector('[data-variant-list]');
    }

    function variantRowEls(): HTMLElement[] {
        return Array.from(global.document.querySelectorAll<HTMLElement>('[data-variant-row]'));
    }

    // stocksRowOf 取某个变体行后面那一行仓库明细（结构见 product_edit.html 的 data-variant-stocks-row）。
    function stocksRowOf(tr: Element | null): HTMLElement | null {
        var next = tr ? tr.nextElementSibling : null;
        return next instanceof HTMLElement && next.hasAttribute('data-variant-stocks-row') ? next : null;
    }

    // 清单里每行的 option_values（规范化 JSON 文本）：原样回传给预览接口做去重判据。
    function variantListOptionValues(): string[] {
        var out: string[] = [];
        variantRowEls().forEach(function (tr) {
            var raw = tr.getAttribute('data-option-values');
            if (raw) { out.push(raw); }
        });
        return out;
    }

    // —— 仓库明细：候选货 → 每行的下拉 ——

    // catalogOptions 把整页一份的候选（<template data-stock-catalog>）复制成新节点。
    // 按 template 取而不是各页内联候选：一个 200 变体的商品按行渲候选会渲出几万个 <option>。
    function catalogOptions(): Element[] {
        var tpl = global.document.querySelector<HTMLTemplateElement>('[data-stock-catalog]');
        if (!tpl || !tpl.content) { return []; }
        return Array.from(tpl.content.querySelectorAll('optgroup'));
    }

    function fillStockSelect(panel: Element): void {
        var sel = panel.querySelector<HTMLSelectElement>('[data-stock-add-select]');
        if (!sel || sel.getAttribute('data-filled') === '1') { return; }
        var groups = catalogOptions();
        if (!groups.length) { return; }
        groups.forEach(function (g) { sel!.appendChild(g.cloneNode(true)); });
        sel.setAttribute('data-filled', '1');
    }

    // stockPanelOf 取「某个变体行」的明细面板（不存在则返回 null）。
    function stockPanelOf(tr: Element | null): Element | null {
        var row = stocksRowOf(tr);
        return row ? row.querySelector('[data-stock-panel]') : null;
    }

    // stockRowHTML 一条明细行的骨架。下标由 ensureStockIndex 全量重排，不在这里写死 ——
    // 删掉中间一行之后，写死的下标会让两行撞号（服务端按重复拒掉）。
    function stockRowHTML(opt: HTMLOptionElement, i18n: VariantStockI18n): HTMLElement {
        // 不跟踪（无限）的行数量框留空 + 提示「无限」：填数字等于把它改成跟踪并校准到该数，
        // 留空 = 一动不动。表单里「空」与「0」必须是两件事（0 = 这批货卖光了）。
        var tracked = opt.getAttribute('data-track') === '1';
        var qty = tracked ? (opt.getAttribute('data-quantity') || '0') : '';
        var name = opt.getAttribute('data-name') || opt.getAttribute('data-sku-code') || '';
        var image = opt.getAttribute('data-image') || '';
        var row = global.document.createElement('div');
        row.className = 'stock-row';
        row.setAttribute('data-stock-row', '');
        row.setAttribute('data-stock-id', opt.getAttribute('data-stock-id') || '');
        row.setAttribute('data-warehouse-id', opt.getAttribute('data-warehouse-id') || '');
        row.setAttribute('data-sku-code', opt.getAttribute('data-sku-code') || '');
        if (image) {
            var thumbnail = global.document.createElement('img');
            thumbnail.className = 'stock-thumb'; thumbnail.src = image; thumbnail.alt = ''; thumbnail.loading = 'lazy';
            row.appendChild(thumbnail);
        }
        var nameNode = global.document.createElement('span');
        nameNode.className = 'stock-name'; nameNode.textContent = name;
        row.appendChild(nameNode);
        var code = global.document.createElement('span');
        code.className = 'stock-code'; code.textContent = opt.getAttribute('data-sku-code') || '';
        row.appendChild(code);
        var quantity = global.document.createElement('input');
        quantity.type = 'number'; quantity.className = 'form-input stock-qty'; quantity.min = '0'; quantity.step = '1';
        quantity.setAttribute('inputmode', 'numeric'); quantity.setAttribute('data-stock-qty', ''); quantity.value = qty;
        quantity.setAttribute('aria-label', i18n.qtyLabel || '');
        if (!tracked) { quantity.placeholder = i18n.unlimited || ''; quantity.title = i18n.untracked || ''; }
        row.appendChild(quantity);
        var remove = global.document.createElement('button');
        remove.type = 'button'; remove.className = 'btn btn-sm btn-ghost'; remove.textContent = '×';
        remove.setAttribute('data-stock-remove', ''); remove.setAttribute('aria-label', i18n.remove || '');
        row.appendChild(remove);
        return row;
    }

    function ensureStockGroup(panel: Element, opt: HTMLOptionElement): Element | null {
        var groups = panel.querySelector('[data-stock-groups]');
        if (!groups) { return null; }
        var warehouseID = opt.getAttribute('data-warehouse-id') || '';
        var found = groups.querySelector('[data-stock-group][data-warehouse-id="' + warehouseID + '"]');
        if (found) { return found; }
        var group = global.document.createElement('div');
        group.className = 'stock-group';
        group.setAttribute('data-stock-group', '');
        group.setAttribute('data-warehouse-id', warehouseID);
        group.setAttribute('data-warehouse-code', opt.getAttribute('data-warehouse-code') || '');
        var head = global.document.createElement('div');
        head.className = 'stock-group-head';
        // 组头的仓名从 optgroup 的 label 取（服务端已按「仓名（仓码）」拼好）。
        var label = '';
        var og = opt.closest('optgroup');
        if (og && og.getAttribute('label')) { label = og.getAttribute('label') || ''; }
        var name = global.document.createElement('span');
        name.className = 'stock-group-name'; name.textContent = label || warehouseID;
        head.appendChild(name);
        var rows = global.document.createElement('div');
        rows.className = 'stock-rows';
        rows.setAttribute('data-stock-rows', '');
        group.appendChild(head);
        group.appendChild(rows);
        groups.appendChild(group);
        return group;
    }

    function toggleStockEmpty(panel: Element): void {
        var empty = panel.querySelector<HTMLElement>('[data-stock-empty]');
        if (!empty) { return; }
        empty.hidden = !!panel.querySelector('[data-stock-row]');
    }

    function stocksI18n(panel: Element): VariantStockI18n {
        return {
            qtyLabel: panel.getAttribute('data-i18n-qty') || '',
            untracked: panel.getAttribute('data-i18n-untracked') || '',
            unlimited: panel.getAttribute('data-i18n-unlimited') || '',
            remove: panel.getAttribute('data-i18n-remove') || '',
            duplicate: panel.getAttribute('data-i18n-duplicate') || ''
        };
    }

    function addStockRow(panel: Element, opt: HTMLOptionElement): void {
        var group = ensureStockGroup(panel, opt);
        if (!group) { return; }
        var rows = group.querySelector('[data-stock-rows]');
        var warehouseID = opt.getAttribute('data-warehouse-id') || '';
        var sku = opt.getAttribute('data-sku-code') || '';
        var duplicated = Array.from(panel.querySelectorAll('[data-stock-row]')).some(function (el) {
            return el.getAttribute('data-warehouse-id') === warehouseID && el.getAttribute('data-sku-code') === sku;
        });
        if (duplicated) {
            // 同一个仓同一个 SKU 在库里只有一行：重复添加在服务端会被拒（ErrVariantStockDuplicated），
            // 在客户端就把它挡住，并说清怎么办 —— 改数量即可，不用再加一行。
            var tip = stocksI18n(panel).duplicate;
            if (tip && ui && ui.toast) { ui.toast(tip, { type: 'error' }); }
            return;
        }
        if (rows) { rows.appendChild(stockRowHTML(opt, stocksI18n(panel))); }
        toggleStockEmpty(panel);
    }

    // —— 清单构造 ——

    // stocksOf 读一个变体行后面的明细行，组装该变体的 stocks。
    //
    // 面板 data-stocks-known=0 时**不提交** stocks（返回 null）：那表示服务端这次没读到明细，
    // 提交一个空数组等于告诉服务端「把它的关联全删掉」—— 一次读故障就把用户的数据裁没了。
    //
    // 折叠状态也照提交：面板内容就是服务端渲染的那份真相，没编辑过时提交等于原样回传
    //（服务端按目标值比较，数量没变就不写库）。若只在展开时提交，「删了一条又收起」
    // 的改动就会静默丢失。
    function stocksOf(tr: Element | null): VariantStockRow[] | null {
        var row = stocksRowOf(tr);
        if (!row) { return null; }
        var panel = row.querySelector('[data-stock-panel]');
        if (!panel || panel.getAttribute('data-stocks-known') !== '1') { return null; }
        var out: VariantStockRow[] = [];
        Array.from(panel.querySelectorAll('[data-stock-row]')).forEach(function (el) {
            var qty = el.querySelector<HTMLInputElement>('[data-stock-qty]');
            var raw = qty ? String(qty.value).trim() : '';
            // 空 = 不动（服务端按目标值比较，不跟踪行当前值恒 0，于是这一行整行跳过）。
            // 只有真的写了数字才提交该数字 —— 空与 0 在作数上不同。
            out.push({
                stockId: el.getAttribute('data-stock-id') || '',
                warehouseId: el.getAttribute('data-warehouse-id') || '',
                skuCode: el.getAttribute('data-sku-code') || '',
                quantity: raw === '' ? 0 : (parseInt(raw, 10) || 0)
            });
        });
        return out;
    }

    // variantRows 把清单 DOM 组装成服务端的 rows（顺序即期望顺序）：
    // variantId 为空 = 新增行；skuCode 是用户可编辑的那一格；optionValues 原样回传；
    // stocks 只在明细行被打开过（或已渲染出内容）时带上 —— 见 stocksOf。
    function variantRows(): VariantWriteRow[] {
        var rows: VariantWriteRow[] = [];
        variantRowEls().forEach(function (tr) {
            var sku = tr.querySelector<HTMLInputElement>('[data-variant-sku]');
            var opts: Record<string, unknown> = {};
            try { opts = JSON.parse(tr.getAttribute('data-option-values') || '{}') || {}; } catch (err) { opts = {}; }
            var row: VariantWriteRow = {
                variantId: tr.getAttribute('data-variant-id') || '',
                skuCode: sku ? sku.value : '',
                optionValues: opts
            };
            var stocks = stocksOf(tr);
            if (stocks) { row.stocks = stocks; }
            rows.push(row);
        });
        return rows;
    }

    function appendVariantRows(rows: Array<VariantPreviewRow | null>): void {
        // const 声明让判空收窄在回调里继续成立（var 不会跨闭包保留收窄）。
        const body = variantListBody();
        const tpl = global.document.querySelector<HTMLTemplateElement>('[data-variant-row-tpl]');
        if (!body || !tpl) { return; }
        rows.forEach(function (row) {
            if (!row) return;
            var frag = tpl.content.cloneNode(true) as DocumentFragment;
            var tr = frag.querySelector('tr');
            if (!tr) { return; }
            var options = row.optionValues;
            var values = options && typeof options === 'object' ? Object.fromEntries(Object.entries(options).filter((pair): pair is [string, string] => typeof pair[1] === 'string')) : {};
            tr.setAttribute('data-option-values', JSON.stringify(values));
            var spec = tr.querySelector('[data-cell-spec]');
            var display = global.WBProductDisplay;
            if (spec && display) { spec.textContent = display.formatSpec(values, display.attributes); }
            var sku = tr.querySelector<HTMLInputElement>('[data-variant-sku]');
            if (sku) { sku.value = row.skuCode || ''; }
            body.appendChild(frag);
            var added = body.lastElementChild;
            if (added) { enhanceStocksRow(added); }
        });
        hideVariantEmptyRow();
    }

    // 空态行：有行时隐藏。hidden 之外再给一次行内 display —— 页面样式里若给行设过
    // display，UA 的 [hidden] 规则会被盖掉（.btn 与 [hidden] 的同一个坑）。
    function hideVariantEmptyRow(): void {
        var body = variantListBody();
        if (!body) { return; }
        var empty = body.querySelector<HTMLElement>('[data-variant-empty]');
        if (!empty) { return; }
        var hasRow = !!body.querySelector('[data-variant-row]');
        if (hasRow) {
            empty.hidden = true;
            empty.style.display = 'none';
        } else {
            empty.hidden = false;
            empty.style.display = '';
        }
    }

    function setGenerateStatus(text: string): void {
        global.document.querySelectorAll<HTMLElement>('[data-generate-status]').forEach(function (box) {
            box.textContent = text || '';
        });
    }

    global.document.addEventListener('click', function (e) {
        var target = e.target;
        if (!(target instanceof Element)) { return; }
        var remove = target.closest<HTMLElement>('[data-variant-remove]');
        if (remove) {
            var tr = remove.closest('[data-variant-row]');
            if (tr) {
                var stocksRow = stocksRowOf(tr);
                if (stocksRow) { stocksRow.remove(); }
                tr.remove();
            }
            hideVariantEmptyRow();
            return;
        }
        var toggle = target.closest<HTMLElement>('[data-variant-stocks-toggle]');
        if (toggle) {
            var owner = toggle.closest('[data-variant-row]');
            var row = stocksRowOf(owner);
            if (!row) { return; }
            row.hidden = !row.hidden;
            toggle.setAttribute('aria-expanded', row.hidden ? 'false' : 'true');
            if (!row.hidden) {
                var panel = row.querySelector('[data-stock-panel]');
                if (panel) {
                    fillStockSelect(panel);
                    toggleStockEmpty(panel);
                }
            }
            return;
        }
        var addStock = target.closest<HTMLElement>('[data-stock-add]');
        if (addStock) {
            var stockPanel = addStock.closest('[data-stock-panel]');
            var sel = stockPanel ? stockPanel.querySelector<HTMLSelectElement>('[data-stock-add-select]') : null;
            var opt = sel && sel.selectedIndex >= 0 ? sel.options[sel.selectedIndex] : null;
            if (!opt || !opt.value) { return; }
            if (stockPanel) { addStockRow(stockPanel, opt); }
            sel!.selectedIndex = 0;
            return;
        }
        var removeStock = target.closest<HTMLElement>('[data-stock-remove]');
        if (removeStock) {
            var el = removeStock.closest('[data-stock-row]');
            var group = el ? el.closest('[data-stock-group]') : null;
            if (el) { el.remove(); }
            // 组内空了就连组一起去掉：留一个只有仓名的空分组，读起来像「这个仓有东西」。
            if (group && !group.querySelector('[data-stock-row]')) { group.remove(); }
            var ownerPanel = removeStock.closest('[data-stock-panel]');
            if (ownerPanel) { toggleStockEmpty(ownerPanel); }
            return;
        }
        var trigger = target.closest<HTMLElement>('[data-generate-selected], [data-generate-all]');
        if (!trigger) { return; }
        const box = trigger.closest<HTMLElement>('[data-variant-generate]');
        if (!box) { return; }
        var fd = new FormData();
        fd.append('projectId', box.getAttribute('data-project') || '');
        fd.append('productId', box.getAttribute('data-product') || '');
        var warehouse = box.querySelector<HTMLInputElement>('[data-generate-warehouse]');
        fd.append('warehouseId', warehouse ? warehouse.value : '');
        if (!trigger.hasAttribute('data-generate-all')) {
            box.querySelectorAll<HTMLInputElement>('input[type=checkbox][name^="attr:"]:checked').forEach(function (cb) {
                fd.append(cb.name, cb.value);
            });
        }
        variantListOptionValues().forEach(function (raw) { fd.append('optionValues', raw); });
        setGenerateStatus('');
        fetch(box.getAttribute('data-preview-url') || '', {
            method: 'POST',
            headers: { 'X-CSRF-Token': box.getAttribute('data-csrf') || '' },
            body: fd
        }).then(function (res) {
            return res.json().catch(function () { return null; }) as Promise<VariantPreviewBody | null>;
        }).then(function (data) {
            if (!data || data.code !== 200) {
                var reason = data && data.message ? data.message : '';
                setGenerateStatus((box.getAttribute('data-msg-failed') || '') + reason);
                return;
            }
            var rows = data.data && data.data.rows || [];
            appendVariantRows(rows);
            if (rows.length) {
                setGenerateStatus((box.getAttribute('data-msg-added') || '').replace('%d', String(rows.length)));
            } else {
                setGenerateStatus(box.getAttribute('data-msg-none') || '');
            }
        }).catch(function () {
            setGenerateStatus(box.getAttribute('data-msg-failed') || '');
        });
    });

    // 克隆进 DOM 的明细行：候选下拉要在打开时才填（见 fillStockSelect），
    // 这里只做一次性标记，避免 WBUI.scan 重扫时重复处理。
    function enhanceStocksRow(tr: Element): void {
        var row = stocksRowOf(tr);
        if (!row) { return; }
        var panel = row.querySelector('[data-stock-panel]');
        if (panel) { toggleStockEmpty(panel); }
    }

    // WBUI 控件登记：整页扫描与 htmx 局部替换后都会跑一遍（详见 ui/_util.js 的 scan）。
    const runtime = ui as WBUIRuntime | undefined;
    if (runtime && runtime.register) {
        runtime.register(function (scope) {
            (scope || global.document).querySelectorAll<HTMLElement>('[data-variant-row]').forEach(function (tr) {
                if (!runtime.markOnce(tr, 'VariantStocks')) { return; }
                enhanceStocksRow(tr);
            });
        });
    }

    // rows 由清单 DOM 组装（不是表单控件），基座收不到 —— 用它的 builder 逃生舱补上。
    // 通过唯一写基座登记清单组装器。
    //
    // 注意：基座当前按 builder(form, submitter) 调用，未传 payload；第三个参数是
    // 行为测试约定的入参。这里如实保留旧函数形状，不自行补一个空对象（那会改变运行行为）。
    function variantRowsBuilder(_form: HTMLFormElement, _submitter?: Element | null, payload?: Record<string, unknown>): Record<string, unknown> {
        payload!.rows = variantRows();
        return payload!;
    }

    ui!.writeBase!.registerPayloadBuilder('product-variant-rows', variantRowsBuilder);
})(window as WBUITemplatesHost);
