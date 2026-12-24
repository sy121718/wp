/**
 * 商品编辑页的变体清单采用预览后整批保存。
 *
 * 三条规则决定这段脚本的形态：
 * 1. 事件用 document 级委托 —— 抽屉内容是从 <template> 克隆进 DOM 的，逐个绑监听会在
 *    抽屉关闭时失效；委托对克隆前后的元素一视同仁。
 * 2. 「生成」是一次**不落库**的取数：POST 到 /api/product/variant/preview，把返回的行
 *    按清单行的同一种结构（<template data-variant-row-tpl>）追加进 DOM。
 * 3. 「保存」交给写基座（ui/write-base.js）：清单行不是具名控件，基座收不到它们，
 *    因此这里注册一个 data-write-builder —— 把清单如实组装成 rows；组合合法性与唯一性
 *    一律由服务端重算（前端提交的形状不作数）。
 *
 * 文案一律从 data-msg-* / data-write-* / 面板里的 aria-label 取（服务端按当前语言渲染），
 * 脚本里不写死文案。清单全页唯一（一页只编辑一个商品），查询都用 document 作用域。
 */

type SaveVariantListReq = import('./application-json.generated.d.ts').SaveVariantListReq;
type VariantWriteRowReq = NonNullable<SaveVariantListReq['rows']>[number];
// 清单没有相应控件时不提交修改指令，保留原值。显式的 0、false 和清空对比价仍须提交。
type VariantPatchKeys = 'price' | 'comparePrice' | 'clearCompare' | 'enabled';
type VariantRowPayload = Omit<VariantWriteRowReq, VariantPatchKeys> & Partial<Pick<VariantWriteRowReq, VariantPatchKeys>>;
type VariantPreviewRow = import('./browser-contracts.generated.d.ts').VariantPreviewResp;

/** 预览接口的 JSON 回执（只读取本表消费的字段）。 */
type VariantPreviewBody = WPHTTP<import('./browser-contracts.generated.d.ts').PreviewVariantResp>;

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

    // 清单里每行的 option_values（规范化 JSON 文本）：原样回传给预览接口做去重判据。
    function variantListOptionValues(): string[] {
        var out: string[] = [];
        variantRowEls().forEach(function (tr) {
            var raw = tr.getAttribute('data-option-values');
            if (raw) { out.push(raw); }
        });
        return out;
    }

    // 清单顺序即提交顺序。已有行携带变体 ID，新行携带生成的规格值。
    function variantRows(): VariantRowPayload[] {
        var rows: VariantRowPayload[] = [];
        variantRowEls().forEach(function (tr) {
            var sku = tr.querySelector<HTMLInputElement>('[data-variant-sku]');
            var priceEl = tr.querySelector<HTMLInputElement>('[data-variant-price]');
            var compareEl = tr.querySelector<HTMLInputElement>('[data-variant-compare]');
            var enabledEl = tr.querySelector<HTMLSelectElement>('[data-variant-enabled]');
            var opts: Record<string, unknown> = {};
            try { opts = JSON.parse(tr.getAttribute('data-option-values') || '{}') || {}; } catch (err) { opts = {}; }
            var row: VariantRowPayload = {
                variantId: tr.getAttribute('data-variant-id') || '',
                skuCode: sku ? sku.value : '',
                optionValues: opts
            };
            if (priceEl && priceEl.value.trim() !== '') {
                var pv = Number(priceEl.value);
                if (Number.isFinite(pv) && pv >= 0) row.price = pv;
            }
            if (compareEl) {
                var rawCmp = compareEl.value.trim();
                if (rawCmp === '') {
                    row.clearCompare = true;
                } else {
                    var cv = Number(rawCmp);
                    if (Number.isFinite(cv) && cv >= 0) row.comparePrice = cv;
                }
            }
            if (enabledEl) {
                row.enabled = enabledEl.value === '1';
            }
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

    function optionKeyOf(raw: unknown): string {
        var obj: Record<string, unknown> = {};
        if (typeof raw === 'string') {
            try { obj = JSON.parse(raw || '{}') || {}; } catch (err) { obj = {}; }
        } else if (raw && typeof raw === 'object') {
            obj = raw as Record<string, unknown>;
        }
        return Object.keys(obj).sort().map(function (k) { return k + '=' + String(obj[k]); }).join('|');
    }

    function setGenerateStatus(text: string, tone?: 'success' | 'info' | 'error'): void {
        global.document.querySelectorAll<HTMLElement>('[data-generate-status]').forEach(function (box) {
            box.textContent = text || '';
        });
        if (text && ui && typeof ui.toast === 'function') {
            ui.toast(text, { type: tone || 'info' });
        }
    }

    type GenMode = 'append' | 'sync' | 'reset';

    function runGenerate(box: HTMLElement, mode: GenMode, generateAll: boolean): void {
        if (box.dataset.genBusy === '1') { return; }
        box.dataset.genBusy = '1';
        var genBtns = box.querySelectorAll<HTMLButtonElement>('[data-generate-selected], [data-generate-all]');
        genBtns.forEach(function (b) { b.disabled = true; });
        var fd = new FormData();
        fd.append('projectId', box.getAttribute('data-project') || '');
        fd.append('productId', box.getAttribute('data-product') || '');
        var warehouse = box.querySelector<HTMLInputElement>('[data-generate-warehouse]');
        fd.append('warehouseId', warehouse ? warehouse.value : '');
        if (!generateAll) {
            // 优先收集页面内已勾选属性组的具体选项值；兼容旧抽屉 name="attr:<id>"。
            var picked = 0;
            box.querySelectorAll<HTMLInputElement>('input[type=checkbox][data-attr-val]:checked').forEach(function (cb) {
                var attrID = cb.getAttribute('data-attr-val') || '';
                if (!attrID) { return; }
                var groupBox = box.querySelector<HTMLInputElement>('input[type=checkbox][name="attributeIds"][value="' + attrID + '"]');
                if (groupBox && !groupBox.checked) { return; }
                fd.append('attr:' + attrID, cb.value);
                picked++;
            });
            if (!picked) {
                box.querySelectorAll<HTMLInputElement>('input[type=checkbox][name^="attr:"]:checked').forEach(function (cb) {
                    fd.append(cb.name, cb.value);
                });
            }
        }
        if (mode === 'append') {
            variantListOptionValues().forEach(function (raw) { fd.append('optionValues', raw); });
        } else {
            fd.append('ignoreExisting', '1');
        }
        setGenerateStatus('');
        fetch(box.getAttribute('data-preview-url') || '', {
            method: 'POST',
            redirect: 'error',
            headers: { Accept: 'application/json', 'X-CSRF-Token': box.getAttribute('data-csrf') || '' },
            body: fd
        }).then(function (res): Promise<{ ok: boolean; raw: unknown }> {
            var ct = (res.headers && typeof res.headers.get === 'function' ? res.headers.get('content-type') : '') || '';
            if (ct !== '' && ct.toLowerCase().indexOf('application/json') === -1) {
                return Promise.resolve({ ok: false, raw: null });
            }
            return res.json()
                .then(function (raw: unknown) { return { ok: res.ok, raw: raw }; })
                .catch(function () { return { ok: false, raw: null }; });
        }).then(function (result) {
            var env = result.raw && typeof result.raw === 'object' && !Array.isArray(result.raw)
                ? (result.raw as Record<string, unknown>)
                : null;
            var payload = env && env['data'] && typeof env['data'] === 'object' && !Array.isArray(env['data'])
                ? (env['data'] as Record<string, unknown>)
                : null;
            if (!result.ok || !env || env['code'] !== 200 || !payload || (payload['rows'] !== null && payload['rows'] !== undefined && !Array.isArray(payload['rows']))) {
                var reason = env && typeof env['message'] === 'string' ? env['message'] : '';
                setGenerateStatus((box.getAttribute('data-msg-failed') || '') + reason, 'error');
                return;
            }
            var rows = Array.isArray(payload['rows']) ? (payload['rows'] as VariantPreviewRow[]) : [];
            if (mode === 'reset') {
                variantRowEls().forEach(function (tr) { tr.remove(); });
                appendVariantRows(rows);
                hideVariantEmptyRow();
                setGenerateStatus((box.getAttribute('data-msg-reset') || '已清空并重新生成 %d 行（未保存）').replace('%d', String(rows.length)), 'success');
                return;
            }
            if (mode === 'sync') {
                var validKeys = new Set<string>();
                rows.forEach(function (r) { if (r) { validKeys.add(optionKeyOf(r.optionValues)); } });
                var removed = 0;
                var keptKeys = new Set<string>();
                variantRowEls().forEach(function (tr) {
                    var k = optionKeyOf(tr.getAttribute('data-option-values') || '{}');
                    if (!validKeys.has(k)) {
                        tr.remove();
                        removed++;
                    } else {
                        keptKeys.add(k);
                    }
                });
                var missing = rows.filter(function (r) { return !!r && !keptKeys.has(optionKeyOf(r.optionValues)); });
                appendVariantRows(missing);
                hideVariantEmptyRow();
                if (missing.length || removed) {
                    var msg = (box.getAttribute('data-msg-synced') || '已补全 %d 行、移除 %d 行（未保存）')
                        .replace('%d', String(missing.length))
                        .replace('%d', String(removed));
                    setGenerateStatus(msg, 'success');
                } else {
                    setGenerateStatus(box.getAttribute('data-msg-none') || '', 'info');
                }
                return;
            }
            appendVariantRows(rows);
            if (rows.length) {
                setGenerateStatus((box.getAttribute('data-msg-added') || '').replace('%d', String(rows.length)), 'success');
            } else {
                setGenerateStatus(box.getAttribute('data-msg-none') || '', 'info');
            }
        }).catch(function () {
            setGenerateStatus(box.getAttribute('data-msg-failed') || '', 'error');
        }).finally(function () {
            delete box.dataset.genBusy;
            genBtns.forEach(function (b) { b.disabled = false; });
        });
    }

    var pendingGenBox: HTMLElement | null = null;
    var pendingGenAll = false;

    global.document.addEventListener('click', function (e) {
        var target = e.target;
        if (!(target instanceof Element)) { return; }
        var modeBtn = target.closest<HTMLElement>('[data-gen-mode]');
        if (modeBtn) {
            var dlg = modeBtn.closest<HTMLDialogElement>('[data-variant-gen-dialog]');
            if (dlg && dlg.open) { dlg.close(); }
            var mode = modeBtn.getAttribute('data-gen-mode');
            var pbox = pendingGenBox;
            var pall = pendingGenAll;
            pendingGenBox = null;
            pendingGenAll = false;
            if (pbox && (mode === 'append' || mode === 'sync' || mode === 'reset')) {
                runGenerate(pbox, mode, pall);
            }
            return;
        }
        // 点 .wb-modal 遮罩区（target 是 dialog 本身而非 .wb-modal-inner）直接关闭。
        if (target instanceof HTMLDialogElement && target.matches('[data-variant-gen-dialog]') && target.open) {
            target.close();
            pendingGenBox = null;
            pendingGenAll = false;
            return;
        }
        var remove = target.closest<HTMLElement>('[data-variant-remove]');
        if (remove) {
            var tr = remove.closest('[data-variant-row]');
            if (tr) { tr.remove(); }
            hideVariantEmptyRow();
            return;
        }
        var trigger = target.closest<HTMLElement>('[data-generate-selected], [data-generate-all]');
        if (!trigger) { return; }
        const box = trigger.closest<HTMLElement>('[data-variant-generate]');
        if (!box) { return; }
        var isAll = trigger.hasAttribute('data-generate-all');
        var genDlg = global.document.querySelector<HTMLDialogElement>('[data-variant-gen-dialog]');
        if (variantRowEls().length > 0 && genDlg && typeof genDlg.showModal === 'function') {
            pendingGenBox = box;
            pendingGenAll = isAll;
            genDlg.showModal();
            return;
        }
        runGenerate(box, 'append', isAll);
    });

    // 宿主提供商品与工程，变体行由清单 DOM 组装，发送交给写基座。
    ui?.writeBase?.registerPayloadBuilder('product-variant-rows', function (form: HTMLFormElement) {
        var fields = new FormData(form);
        return {
            projectId: String(fields.get('projectId') || ''),
            productId: String(fields.get('productId') || ''),
            rows: variantRows()
        } satisfies Pick<SaveVariantListReq, 'projectId' | 'productId'> & { rows: VariantRowPayload[] };
    });
})(window as WBUITemplatesHost);
