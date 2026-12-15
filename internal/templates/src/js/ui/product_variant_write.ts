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

type VariantWriteRowReq = import('./application-json.generated.d.ts').VariantWriteRowReq;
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
    function variantRows(): VariantWriteRowReq[] {
        var rows: VariantWriteRowReq[] = [];
        variantRowEls().forEach(function (tr) {
            var sku = tr.querySelector<HTMLInputElement>('[data-variant-sku]');
            var opts: Record<string, unknown> = {};
            try { opts = JSON.parse(tr.getAttribute('data-option-values') || '{}') || {}; } catch (err) { opts = {}; }
            var row: VariantWriteRowReq = {
                variantId: tr.getAttribute('data-variant-id') || '',
                skuCode: sku ? sku.value : '',
                optionValues: opts
            };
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
            if (tr) { tr.remove(); }
            hideVariantEmptyRow();
            return;
        }
        var trigger = target.closest<HTMLElement>('[data-generate-selected], [data-generate-all]');
        if (!trigger) { return; }
        const box = trigger.closest<HTMLElement>('[data-variant-generate]');
        if (!box || box.dataset.genBusy === '1') { return; }
        box.dataset.genBusy = '1';
        var genBtns = box.querySelectorAll<HTMLButtonElement>('[data-generate-selected], [data-generate-all]');
        genBtns.forEach(function (b) { b.disabled = true; });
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
        }).finally(function () {
            delete box.dataset.genBusy;
            genBtns.forEach(function (b) { b.disabled = false; });
        });
    });

    // 宿主提供商品与工程，变体行由清单 DOM 组装，发送交给写基座。
    ui?.writeBase?.registerPayloadBuilder('product-variant-rows', function (form: HTMLFormElement) {
        var fields = new FormData(form);
        return {
            projectId: String(fields.get('projectId') || ''),
            productId: String(fields.get('productId') || ''),
            rows: variantRows()
        } satisfies Pick<import('./application-json.generated.d.ts').SaveVariantListReq, 'projectId' | 'productId' | 'rows'>;
    });
})(window as WBUITemplatesHost);
