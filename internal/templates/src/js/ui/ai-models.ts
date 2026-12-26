/* ai-models.js — 模型目录区的草稿行编辑与请求对象组装。
 *
 * 保存目录（POST /api/ai/provider/models/save）是明确的 JSON 输入：目录行是结构化对象，
 * 表单里的 modelId / modelDisplayName / modelContextWindow / modelMaxOutputTokens /
 * input_text_N / input_image_N 只是编辑草稿的载体。写基座按 data-write-builder
 * 找这里注册的组装器，在提交前把当前 DOM 转成 SaveModelsReq.models，由公共请求基座发送。
 *
 * 「加一行 / 移除一行」是**纯前端本地**动作：草稿行是用户还没保存的表单状态，
 * 改它在本地改 DOM 就够了；为它开一个接口既多一次往返，又会把「未保存」与「已保存」
 * 两种事实搅在一起。行序号与勾选状态也在这里算，服务端不再下发改好的索引。
 *
 * 行的结构由 provider_models.html 里的 <template id="tpl-ai-model-row"> 提供，
 * 文案在渲染期已按请求语言取好；本文件只克隆、填值、显隐，不持有任何句子。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var ui = global.WBUI as WBUIRuntime;
    if (!ui || !ui.writeBase || typeof ui.writeBase.registerPayloadBuilder !== 'function') { return; }
    if (ui.aiModels) { return; }

    var ROW_TPL = 'tpl-ai-model-row';
    var HOST_SEL = '[data-ai-models-host]';

    // 草稿行：模板只按字段名填值，字段本身都按「可能是什么」松散读取。
    interface ModelDraft {
        id?: unknown;
        displayName?: unknown;
        contextWindow?: unknown;
        maxOutputTokens?: unknown;
        inputTypes?: unknown;
    }

    // 提交给 SaveModelsReq.models 的一行。
    type ModelEntryDraft = import('./application-json.generated.d.ts').ModelEntry;
    type SaveModelsReq = import('./application-json.generated.d.ts').SaveModelsReq;

    function byId(id: string): HTMLElement | null { return document.getElementById(id); }
    function str(v: unknown): string { return v === undefined || v === null ? '' : String(v); }

    function setField(root: Element, name: string, value: unknown) {
        var nodes = root.querySelectorAll<HTMLElement>('[data-field="' + name + '"]');
        for (var i = 0; i < nodes.length; i++) {
            var node = nodes[i];
            if (node.tagName === 'INPUT' || node.tagName === 'SELECT' || node.tagName === 'TEXTAREA') {
                // 运行期只认这几种表单元素的 value；断言不改变取到的值。
                (node as HTMLInputElement).value = str(value);
            } else {
                node.textContent = str(value);
            }
        }
    }

    function setChecked(root: Element, name: string, on: unknown) {
        var nodes = root.querySelectorAll<HTMLInputElement>('[data-check="' + name + '"]');
        for (var i = 0; i < nodes.length; i++) { nodes[i].checked = !!on; }
    }

    function buildRow(row: ModelDraft, index: number) {
        var tpl = byId(ROW_TPL);
        if (!tpl) { return null; }
        // ROW_TPL 是 <template>：只有 HTMLTemplateElement 才有 content。
        var node = ((tpl as HTMLTemplateElement).content.cloneNode(true) as DocumentFragment).firstElementChild;
        if (!node) { return null; }

        // 索引是「表单里第几行」的锚点：提交时服务端按 index 取 input_text_N / input_image_N，
        // 所以勾选框名都要按当前重绘后的顺序重写。
        setField(node, 'id', row.id);
        setField(node, 'displayName', row.displayName);
        setField(node, 'contextWindow', row.contextWindow);
        setField(node, 'maxOutputTokens', row.maxOutputTokens);
        // 勾选状态由 InputTypes 现算：服务端只交事实，不再下发「该不该打勾」。
        var types: string[] = Array.isArray(row.inputTypes) ? (row.inputTypes as string[]) : [];
        setChecked(node, 'text', types.indexOf('text') >= 0);
        setChecked(node, 'image', types.indexOf('image') >= 0);

        reindex(node, index);
        return node;
    }

    // reindex 重写「表单里第几条」：提交时服务端按序号取 input_text_N / input_image_N，
    // 因此增删一行之后，后面所有行的字段名都要跟着改。
    function reindex(node: Element, index: number) {
        var inputs = node.querySelectorAll('[data-index-name]');
        for (var i = 0; i < inputs.length; i++) {
            var base = inputs[i].getAttribute('data-index-name');
            inputs[i].setAttribute('name', base + '_' + index);
        }
    }

    function reindexAll(rowsHost: ParentNode) {
        var rows = rowsHost.querySelectorAll(':scope > .ai-model-row');
        for (var i = 0; i < rows.length; i++) { reindex(rows[i], i); }
    }

    // syncEmpty 切空态：一行都没有时露出提示，有行时藏起来。
    function syncEmpty(host: Element) {
        var rowsHost = host.querySelector('[data-models-rows]');
        var empty = host.querySelector('[data-models-empty]');
        if (!rowsHost || !empty) { return; }
        var count = rowsHost.querySelectorAll(':scope > .ai-model-row').length;
        if (count === 0) { empty.removeAttribute('hidden'); } else { empty.setAttribute('hidden', ''); }
    }

    function addRow(host: Element) {
        var rowsHost = host.querySelector('[data-models-rows]');
        if (!rowsHost) { return false; }
        var node = buildRow({ id: '', displayName: '', contextWindow: '', maxOutputTokens: '', inputTypes: ['text'] },
            rowsHost.querySelectorAll(':scope > .ai-model-row').length);
        if (!node) { return false; }
        rowsHost.appendChild(node);
        syncEmpty(host);
        return true;
    }

    // 输入模型 ID 后，如果该行规格仍为空/0，则自动向内置官方目录查默认参数并回填。
    function maybeAutoFillModelRow(input: HTMLInputElement) {
        var fetchFn = typeof global.fetch === 'function' ? global.fetch.bind(global) : null;
        if (!fetchFn) { return; }
        var modelId = str(input.value).trim();
        if (!modelId) { return; }
        var row = input.closest ? input.closest('.ai-model-row') : null;
        var host = input.closest ? input.closest(HOST_SEL) : null;
        if (!row || !host) { return; }
        var lookupURL = host.getAttribute('data-model-lookup-url') || '';
        var providerKey = host.getAttribute('data-provider-key') || '';
        if (!lookupURL) { return; }
        var curCtx = numOf(row, '[name="modelContextWindow"]');
        var curOut = numOf(row, '[name="modelMaxOutputTokens"]');
        if (curCtx > 0 || curOut > 0) { return; }

        var sep = lookupURL.indexOf('?') >= 0 ? '&' : '?';
        var url = lookupURL + sep + 'providerKey=' + encodeURIComponent(providerKey) + '&modelId=' + encodeURIComponent(modelId);
        void fetchFn(url, { credentials: 'same-origin', redirect: 'error', headers: { Accept: 'application/json' } })
            .then(function (resp) {
                return resp && resp.ok
                    ? WBUI.writeBase!.readJSON(resp).then(function (body) { return body as { data?: { found?: boolean; model?: ModelDraft } }; }).catch(function () { return null; })
                    : null;
            })
            .then(function (payload: { data?: { found?: boolean; model?: ModelDraft } } | null) {
                var d = payload && payload.data;
                if (!d || !d.found || !d.model) { return; }
                // 异步返回前用户可能已改了 ID 或手工填了规格，二次核对防误覆盖。
                if (str(input.value).trim() !== modelId) { return; }
                if (numOf(row!, '[name="modelContextWindow"]') > 0 || numOf(row!, '[name="modelMaxOutputTokens"]') > 0) { return; }
                var m = d.model;
                var nameInput = row!.querySelector<HTMLInputElement>('[name="modelDisplayName"]');
                if (nameInput && (str(nameInput.value).trim() === '' || str(nameInput.value).trim() === modelId) && m.displayName) {
                    nameInput.value = str(m.displayName);
                }
                var ctxInput = row!.querySelector<HTMLInputElement>('[name="modelContextWindow"]');
                if (ctxInput && m.contextWindow && Number(m.contextWindow) > 0) {
                    ctxInput.value = str(m.contextWindow);
                }
                var outInput = row!.querySelector<HTMLInputElement>('[name="modelMaxOutputTokens"]');
                if (outInput && m.maxOutputTokens && Number(m.maxOutputTokens) > 0) {
                    outInput.value = str(m.maxOutputTokens);
                }
                var types = Array.isArray(m.inputTypes) ? (m.inputTypes as string[]) : [];
                if (types.length > 0) {
                    setChecked(row!, 'text', types.indexOf('text') >= 0);
                    setChecked(row!, 'image', types.indexOf('image') >= 0);
                }
            })
            .catch(function () { /* 忽略查询失败，不影响手工编辑 */ });
    }

    // removeRow 从本地摘掉一行。草稿行还没落库，删它就是删 DOM —— 不必先问服务端。
    //
    // 宿主必须在**摘掉这一行之前**取：一旦 removeChild，按钮就脱离了文档，
    // closest 再也走不到 [data-ai-models-host]。先摘后找的写法会让空态永远不刷新。
    function removeRow(button: Element) {
        var row = button && button.closest ? button.closest('.ai-model-row') : null;
        if (!row || !row.parentNode) { return false; }
        var host = button.closest(HOST_SEL);
        var rowsHost = row.parentNode;
        rowsHost.removeChild(row);
        reindexAll(rowsHost);
        if (host) { syncEmpty(host); }
        return true;
    }

    // collectModels 把当前 DOM 里的草稿行读成 SaveModelsReq.models。
    //
    // 数字字段走 Number 并在空串/非数字时落 0：ModelEntry 的这两个字段是 int64，
    // 提交成字符串会绑定失败。勾选框按「有没有勾上」决定，不靠名字里带什么类型。
    // 模型 ID 为空的草稿行整行丢弃 —— 服务端要求有 ID，空行是用户加了还没填的。
    function collectModels(form: Element): ModelEntryDraft[] {
        var rowsHost = form.querySelector('[data-models-rows]');
        if (!rowsHost) { return []; }
        var rows = rowsHost.querySelectorAll(':scope > .ai-model-row');
        var out: ModelEntryDraft[] = [];
        for (var i = 0; i < rows.length; i++) {
            var row = rows[i];
            var id = valueOf(row, '[name="modelId"]');
            if (id === '') { continue; }
            // 勾选框一律按**行内语义标记**取，不拼 name="input_text_N"：
            // 序号只影响提交用的 name，取值不再依赖重排是否到位。
            var types: string[] = [];
            if (checkedOf(row, '[data-check="text"]')) { types.push('text'); }
            if (checkedOf(row, '[data-check="image"]')) { types.push('image'); }
            out.push({
                id: id,
                displayName: valueOf(row, '[name="modelDisplayName"]'),
                contextWindow: numOf(row, '[name="modelContextWindow"]'),
                maxOutputTokens: numOf(row, '[name="modelMaxOutputTokens"]'),
                inputTypes: types
            });
        }
        return out;
    }

    function valueOf(row: Element, sel: string): string {
        // 仅表单元素有 value；选择器命中其它元素时原逻辑读到 undefined 再变空串。
        var node = row.querySelector<HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement>(sel);
        return node ? str(node.value).trim() : '';
    }

    function numOf(row: Element, sel: string): number {
        var raw = valueOf(row, sel);
        if (raw === '') { return 0; }
        var n = Number(raw);
        return isFinite(n) ? n : 0;
    }

    function checkedOf(row: Element, sel: string): boolean {
        var node = row.querySelector<HTMLInputElement>(sel);
        return !!(node && node.checked);
    }

    // 点一次本地改一次：草稿行的增删没有接口，所以不走写基座，直接委托到各自的按钮。
    // 用 document 委托而不是加载时逐个 addEventListener —— 行是克隆出来的，
    // 加载时那几个节点里根本没有它们。
    document.addEventListener('click', function (event) {
        // 只有 Element 才有 closest；文本节点等目标原本就走不到下面的分支。
        var target = event.target instanceof Element ? event.target : null;
        if (!target) { return; }
        var remove = target.closest('[data-row-remove]');
        if (remove) {
            event.preventDefault();
            removeRow(remove);
            return;
        }
        var add = target.closest('[data-row-add]');
        if (add) {
            event.preventDefault();
            var host = add.closest(HOST_SEL);
            if (host) { addRow(host); }
        }
    });

    document.addEventListener('change', function (event) {
        var target = event.target instanceof HTMLInputElement ? event.target : null;
        if (!target || target.name !== 'modelId') { return; }
        maybeAutoFillModelRow(target);
    });

    // 模型目录的 payload：模板上声明 data-write-builder="ai-provider-models" 后，
    // 写基座提交前会调这里，把草稿行转成 models[]。由公共请求基座发送。
    ui.writeBase.registerPayloadBuilder('ai-provider-models', function (form) {
        return {
            providerId: numOf(form, '[name="providerId"]'),
            version: numOf(form, '[name="version"]'),
            models: collectModels(form)
        } satisfies SaveModelsReq;
    });

    // ui 就是 global.WBUI（上面已断言非空），写回同一对象。
    ui.aiModels = {
        addRow: addRow, removeRow: removeRow, collectModels: collectModels
    };
}(window as WBUIGlobalHost));
