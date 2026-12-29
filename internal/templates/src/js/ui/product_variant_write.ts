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
type PreviewResponse = import('./browser-contracts.generated.d.ts').PreviewVariantResp;
type PreviewPlan = PreviewResponse & {rows: VariantPreviewRow[]; removeIndices: number[]};

(function (global: WBUITemplatesHost) {
    'use strict';

    // 本脚本用到基座的控件登记与轻提示，收窄到公共控件树的完整形状。
    var ui = global.WBUI as WBUIRuntime | undefined;

    function variantListBody(): Element | null {
        return global.document.querySelector('[data-variant-list] > tbody');
    }

    function variantRowEls(): HTMLElement[] {
        return Array.from(global.document.querySelectorAll<HTMLElement>('[data-variant-row]'));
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

    // 整批行准备成功后再修改清单。保留行直接复用原节点，未保存的价格和 SKU 不会被重置。
    function applyPreview(body: Element, current: HTMLElement[], plan: PreviewPlan): boolean {
        const staged = global.document.createDocumentFragment();
        const tpl = global.document.querySelector<HTMLTemplateElement>('[data-variant-row-tpl]');
        for (const row of plan.rows) {
            if (!tpl) return false;
            const frag = tpl.content.cloneNode(true) as DocumentFragment;
            const tr = frag.querySelector('tr');
            const sku = tr?.querySelector<HTMLInputElement>('[data-variant-sku]');
            const spec = tr?.querySelector('[data-cell-spec]');
            if (!tr || !sku || !spec) return false;
            const values = row.optionValues as Record<string, string>;
            tr.setAttribute('data-variant-id', row.variantId);
            tr.setAttribute('data-option-values', JSON.stringify(values));
            const display = global.WBProductDisplay;
            if (display) spec.textContent = display.formatSpec(values, display.attributes);
            sku.value = row.skuCode;
            staged.appendChild(frag);
        }
        body.appendChild(staged);
        for (const i of plan.removeIndices) current[i]!.remove();
        hideVariantEmptyRow();
        if (plan.rows.length || plan.removeIndices.length) body.dispatchEvent(new Event('input', { bubbles: true }));
        return true;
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

    // 只核验回执的形状、范围与完整性。哪些组合匹配、哪些行要删除均由预览服务决定。
    function validPlan(raw: unknown, mode: GenMode, product: string, count: number): raw is PreviewPlan {
        if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return false;
        const plan = raw as PreviewResponse;
        const {rows, removeIndices, total, skipped} = plan;
        if (plan.productId !== product || plan.mode !== mode || !Array.isArray(rows) || !Array.isArray(removeIndices)
            || !Number.isSafeInteger(total) || total <= 0 || !Number.isSafeInteger(skipped) || skipped < 0
            || rows.length + skipped !== total) return false;
        let previous = -1;
        for (const index of removeIndices) {
            if (!Number.isSafeInteger(index) || index <= previous || index >= count) return false;
            previous = index;
        }
        if (mode === 'append' && removeIndices.length !== 0) return false;
        if (mode === 'reset' && (removeIndices.length !== count || skipped !== 0)) return false;
        if (mode === 'sync' && count - removeIndices.length !== skipped) return false;
        return rows.every(row => {
            if (!row || typeof row.variantId !== 'string' || typeof row.skuCode !== 'string' || !row.skuCode.trim()) return false;
            const options = row.optionValues;
            if (!options || typeof options !== 'object' || Array.isArray(options)) return false;
            const entries = Object.entries(options);
            return entries.length > 0 && entries.every(([key, value]) => !!key.trim() && typeof value === 'string' && !!value.trim());
        });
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

    let revision = 0;

    function previewRequest(box: HTMLElement, mode: GenMode, all: boolean, rows: HTMLElement[]) {
        const fd = new FormData();
        fd.append('projectId', box.getAttribute('data-project') || '');
        fd.append('productId', box.getAttribute('data-product') || '');
        fd.append('mode', mode);
        if (!all) {
            global.document.querySelectorAll<HTMLInputElement>('#pd-groups input[type=checkbox][data-attr-val]:checked').forEach(cb => {
                const id = cb.getAttribute('data-attr-val');
                if (!id) return;
                const group = cb.closest('details')?.querySelector<HTMLInputElement>('input[type=checkbox][name="attributeIds"]');
                if (!group || group.checked) fd.append('attr:' + id, cb.value);
            });
        }
        const fields = rows.map(tr => {
            fd.append('optionValues', tr.getAttribute('data-option-values') || '');
            fd.append('skuCode', tr.querySelector<HTMLInputElement>('[data-variant-sku]')?.value || '');
            return Array.from(tr.querySelectorAll<HTMLInputElement | HTMLSelectElement>('input,select'), el => el.value);
        });
        const snapshot = JSON.stringify([revision, Array.from(fd.entries()), fields]);
        return {fd, snapshot};
    }

    function runGenerate(box: HTMLElement, mode: GenMode, generateAll: boolean): void {
        const body = variantListBody();
        const product = box.getAttribute('data-product');
        const endpoint = box.getAttribute('data-preview-url');
        if (!body || !product || !endpoint || box.dataset.genBusy === '1') return;
        const current = variantRowEls();
        const {fd, snapshot} = previewRequest(box, mode, generateAll, current);
        const unchanged = () => {
            if (!box.isConnected || variantListBody() !== body) return false;
            const now = variantRowEls();
            return now.length === current.length && now.every((row, i) => row === current[i])
                && snapshot === previewRequest(box, mode, generateAll, now).snapshot;
        };
        box.dataset.genBusy = '1';
        const genBtns = box.querySelectorAll<HTMLButtonElement>('[data-generate-selected], [data-generate-all]');
        genBtns.forEach(b => { b.disabled = true; });
        setGenerateStatus('');
        fetch(endpoint, {
            method: 'POST',
            redirect: 'error',
            headers: { Accept: 'application/json', 'X-CSRF-Token': (window.WBUI && typeof window.WBUI.pageToken === 'function' ? window.WBUI.pageToken() : '') || box.getAttribute('data-csrf') || '' },
            body: fd
        }).then(function (res) {
            var reader = window.WBUI && window.WBUI.writeBase;
            if (!reader) return Promise.resolve({ ok: false, env: null });
            return reader.readJSON(res)
                .then(function (env) { return { ok: res.ok && res.status === 200, env: env }; })
                .catch(function () { return { ok: false, env: null }; });
        }).then(function (result) {
            if (!unchanged()) return;
            const plan: unknown = result.env?.data;
            if (!result.ok || result.env?.code !== 200 || !validPlan(plan, mode, product, current.length)
                || !applyPreview(body, current, plan)) {
                setGenerateStatus((box.getAttribute('data-msg-failed') || '') + (result.env?.code === 200 ? '' : result.env?.message || ''), 'error');
                return;
            }
            if (!plan.rows.length && !plan.removeIndices.length) {
                setGenerateStatus(box.getAttribute('data-msg-none') || '', 'info');
                return;
            }
            const key = mode === 'reset' ? 'reset' : mode === 'sync' ? 'synced' : 'added';
            setGenerateStatus((box.getAttribute('data-msg-' + key) || '')
                .replace('%d', String(plan.rows.length)).replace('%d', String(plan.removeIndices.length)), 'success');
        }).catch(function () {
            if (unchanged()) setGenerateStatus(box.getAttribute('data-msg-failed') || '', 'error');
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
            const form = tr?.closest('form');
            if (tr) tr.remove();
            hideVariantEmptyRow();
            form?.dispatchEvent(new Event('input', { bubbles: true }));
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
        revision++; // 保存已取走清单快照，较早发起的预览不能再改行。
        var fields = new FormData(form);
        return {
            projectId: String(fields.get('projectId') || ''),
            productId: String(fields.get('productId') || ''),
            rows: variantRows()
        } satisfies Pick<SaveVariantListReq, 'projectId' | 'productId'> & { rows: VariantRowPayload[] };
    });
})(window as WBUITemplatesHost);
