/* 条件组只操作本地模板；白名单事实来自 schema JSON，业务校验仍在 service。 */
(function (global: WBUIGlobalHost) {
    'use strict';
    var WBUI = (global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime);

    // 编辑器根：额外保存当前 schema 请求，供切换数据域时作废旧请求。
    interface RuleRoot extends HTMLElement {
        /** 在途的 schema 请求；无请求时为 null。 */
        _schemaRequest?: AbortController | null;
    }

    // 数据域 schema 的字段事实（字段门禁与业务校验仍归 service）。
    type SchemaField = import('./browser-contracts.generated.d.ts').RuleFieldDef;
    type RuleSchema = import('./browser-contracts.generated.d.ts').RuleDomainDetail;
    type SchemaResponse = WPHTTP<RuleSchema | null>;

    /* 原型的存放位置：抽屉片段禁止 <template>（request 的 drawerFragmentOf 会把整份片段判为
       无效），所以原型是一组隐藏在 [data-datarule-prototypes] 里的普通节点。
       它们放在编辑器根之外：根内 querySelectorAll('[data-datarule-group]') 之类会把原型里的
       行与组当成真实数据。 */
    function prototypes(root: Element): DocumentFragment | null {
        var own = root.querySelector('[data-datarule-prototypes]');
        if (own) { return own as unknown as DocumentFragment; }
        var host = root.parentElement ? root.parentElement.querySelector('[data-datarule-prototypes]') : null;
        if (host) { return host as unknown as DocumentFragment; }
        return document.querySelector('[data-datarule-prototypes]') as unknown as DocumentFragment | null;
    }

    // clone 克隆命中原型的子节点（原型缺失时抛错，与原实现取 content 失败的表现一致）。
    function clone(root: ParentNode, selector: string): DocumentFragment {
        var scope = root instanceof Element && root.hasAttribute('data-datarule-editor')
            ? prototypes(root) || root
            : root;
        var host = (scope as ParentNode).querySelector(selector) as Element | null;
        if (!host) { throw new Error('datarule 原型缺失: ' + selector); }
        var fragment = document.createDocumentFragment();
        Array.prototype.slice.call(host.childNodes).forEach(function (node: Node) {
            fragment.appendChild(node.cloneNode(true));
        });
        return fragment;
    }

    // fields 当前可配置字段（每个字段是一个带 checkbox 的 label）。
    function fields(root: ParentNode): Element[] {
        return Array.from((root.querySelector('[data-datarule-fields]') as Element).children);
    }

    function option(root: ParentNode, value: string, label: string | null): HTMLOptionElement {
        var fragment = clone(root, '[data-rule-option-template]');
        var node = fragment.firstElementChild as HTMLOptionElement;
        node.value = value;
        node.textContent = label;
        return node;
    }
    function fillOperators(root: ParentNode, row: Element, selected: string): void {
        var field = (row.querySelector('[data-row-field]') as HTMLSelectElement).value;
        var target = row.querySelector('[data-row-op]') as HTMLSelectElement;
        target.replaceChildren();
        var source = fields(root).find(function (item) { return (item.querySelector('input') as HTMLInputElement).value === field; });
        if (source) {
            (source.querySelector('[data-field-operators]') as Element).querySelectorAll('option').forEach(function (op) { target.appendChild(op.cloneNode(true)); });
            if (Array.from(target.options).some(function (op) { return op.value === selected; })) target.value = selected;
        } else target.appendChild(clone(root, '[data-rule-op-placeholder]'));
    }
    function fillRow(root: ParentNode, row: Element): void {
        var field = row.querySelector('[data-row-field]') as HTMLSelectElement;
        var selected = field.getAttribute('data-initial-field') || field.value;
        var op = row.querySelector('[data-row-op]') as HTMLSelectElement;
        var selectedOp = op.getAttribute('data-initial-op') || op.value;
        field.removeAttribute('data-initial-field');
        op.removeAttribute('data-initial-op');
        field.replaceChildren(clone(root, '[data-rule-field-placeholder]'));
        fields(root).forEach(function (item) {
            field.appendChild(option(root, (item.querySelector('input') as HTMLInputElement).value, item.querySelector('[data-field-label]')!.textContent));
        });
        if (Array.from(field.options).some(function (item) { return item.value === selected; })) field.value = selected;
        fillOperators(root, row, selectedOp);
    }
    function reindex(root: ParentNode): void {
        root.querySelectorAll('[data-datarule-group]').forEach(function (group, gi) {
            (group.querySelector('[data-group-index]') as HTMLElement).textContent = String(gi);
            // 组逻辑与条件行都是**静态平行键**（groupLogic / condField / condOp /
            // condValue / condGroup）：同名控件按出现顺序保留多值，服务端按顺序配对。
            // 不再拼 groups[<gi>].conditions[<ri>] 这类动态下标 —— 字段门禁与契约
            // 才能静态对账，服务端也不需要按正则拆键。
            (group.querySelector('[data-group-logic]') as HTMLSelectElement).name = 'groupLogic';
            group.querySelectorAll('[data-datarule-row]').forEach(function (row) {
                ['field', 'op', 'value'].forEach(function (name) {
                    var node = row.querySelector('[data-row-' + name + ']') as HTMLInputElement | HTMLSelectElement | null;
                    if (node) node.name = 'cond' + name.charAt(0).toUpperCase() + name.slice(1);
                });
                var groupNode = row.querySelector('[data-cond-group]');
                if (groupNode) (groupNode as HTMLInputElement).value = String(gi);
            });
        });
        // 空态标记是可选的：模板没给就不要在初始化中途抛错（抛了整块编辑器都不接线）。
        var emptyMark = root.querySelector('[data-datarule-empty]') as HTMLElement | null;
        if (emptyMark) emptyMark.hidden = fields(root).length > 0;
    }
    function addRow(root: ParentNode, group: Element): Element {
        var fragment = clone(root, '[data-rule-row-template]');
        var row = fragment.firstElementChild as Element;
        fillRow(root, row);
        (group.querySelector('[data-group-rows]') as Element).appendChild(fragment);
        return row;
    }
    function scan(root: ParentNode): void { if (WBUI.scan) WBUI.scan(root); }
    function addGroup(root: ParentNode): Element {
        var fragment = clone(root, '[data-rule-group-template]');
        var group = fragment.firstElementChild as Element;
        addRow(root, group);
        (root.querySelector('[data-datarule-groups]') as Element).appendChild(fragment);
        return group;
    }
    function schemaAccepts(root: ParentNode, schema: RuleSchema): boolean {
        var declared = schema.fields || [];
        var omitted = fields(root).filter(function (item) { return (item.querySelector('input') as HTMLInputElement).checked; });
        if (!omitted.every(function (item) {
            return declared.some(function (field) { return field.field === (item.querySelector('input') as HTMLInputElement).value; });
        })) return false;
        return Array.from(root.querySelectorAll('[data-datarule-row]')).every(function (row) {
            var name = (row.querySelector('[data-row-field]') as HTMLInputElement).value;
            var op = (row.querySelector('[data-row-op]') as HTMLInputElement).value;
            if (!name) return true;
            return declared.some(function (field) { return field.field === name && (!op || (field.operators || []).includes(op)); });
        });
    }
    function schemaFields(root: RuleRoot, schema: RuleSchema): void {
        var checked = fields(root).filter(function (item) { return (item.querySelector('input') as HTMLInputElement).checked; }).map(function (item) { return (item.querySelector('input') as HTMLInputElement).value; });
        var fragment = document.createDocumentFragment();
        (schema.fields || []).forEach(function (field) {
            var item = clone(root, '[data-rule-field-template]').firstElementChild as Element;
            (item.querySelector('input') as HTMLInputElement).value = field.field;
            (item.querySelector('input') as HTMLInputElement).checked = checked.includes(field.field);
            var label = clone(root, '[data-rule-label-template]');
            (label.querySelector('[data-schema-label]') as HTMLElement).textContent = field.label;
            (label.querySelector('[data-schema-field]') as HTMLElement).textContent = field.field;
            item.querySelector('[data-field-label]')!.appendChild(label);
            (field.operators || []).forEach(function (op) { (item.querySelector('[data-field-operators]') as Element).appendChild(option(root, op, op)); });
            fragment.appendChild(item);
        });
        (root.querySelector('[data-datarule-fields]') as Element).replaceChildren(fragment);
        root.querySelectorAll('[data-datarule-row]').forEach(function (row) { fillRow(root, row); });
        reindex(root);
        scan(root);
    }
    function setBusy(form: HTMLFormElement, busy: boolean): void {
        var save = form.querySelector<HTMLButtonElement>('button[type="submit"]');
        if (save) save.disabled = busy;
    }
    async function changeDomain(select: HTMLSelectElement, root: RuleRoot): Promise<void> {
        var form = select.closest('form') as HTMLFormElement;
        var status = root.querySelector('[data-rule-status]') as HTMLElement;
        var previous = select.getAttribute('data-current-domain') as string | null;
        if (root._schemaRequest) root._schemaRequest.abort();
        var controller = new AbortController();
        root._schemaRequest = controller;
        root.setAttribute('aria-busy', 'true');
        status.textContent = root.getAttribute('data-loading');
        setBusy(form, true);
        try {
            var response = await fetch('/api/datarule/schema/detail?domain=' + encodeURIComponent(select.value), {
                credentials: 'same-origin',
                redirect: 'error',
                headers: { Accept: 'application/json' },
                signal: controller.signal
            });
            var payload = (WBUI.writeBase && typeof WBUI.writeBase.readJSON === 'function'
                ? await WBUI.writeBase.readJSON(response)
                : await response.json()) as SchemaResponse;
            if (root._schemaRequest !== controller) return;
            if (!response.ok || payload.code !== 200 || !payload.data) {
                select.value = previous as string;
                status.textContent = payload.message || root.getAttribute('data-load-error');
                return;
            }
            if (!schemaAccepts(root, payload.data)) {
                select.value = previous as string;
                status.textContent = root.getAttribute('data-domain-conflict');
                return;
            }
            schemaFields(root, payload.data);
            select.setAttribute('data-current-domain', select.value);
            status.textContent = '';
        } catch (error) {
            if (root._schemaRequest !== controller) return;
            select.value = previous as string;
            status.textContent = root.getAttribute('data-load-error');
        } finally {
            if (root._schemaRequest === controller) {
                root._schemaRequest = null;
                root.removeAttribute('aria-busy');
                setBusy(form, false);
            }
        }
    }
    global.addEventListener('submit', function (event) {
        // submit 的 target 是提交表单；原实现对非元素目标同样会在取 querySelector 处抛错。
        var root = (event.target as Element).querySelector('[data-datarule-editor]') as RuleRoot | null;
        if (root && root._schemaRequest) { event.preventDefault(); event.stopImmediatePropagation(); }
    }, true);
    document.addEventListener('click', function (event) {
        var button = (event.target as Element).closest('[data-rule-action]');
        if (!button) return;
        var root = button.closest('[data-datarule-editor]') as RuleRoot;
        var group = button.closest('[data-datarule-group]') as Element;
        var action = button.getAttribute('data-rule-action');
        if (action === 'add-group') (addGroup(root).querySelector('[data-group-logic]') as HTMLElement).focus();
        else if (action === 'add-row') (addRow(root, group).querySelector('[data-row-field]') as HTMLElement).focus();
        else if (action === 'del-group') { group.remove(); (root.querySelector('[data-rule-action="add-group"]') as HTMLElement).focus(); }
        else if (action === 'del-row') { (button.closest('[data-datarule-row]') as Element).remove(); (group.querySelector('[data-rule-action="add-row"]') as HTMLElement).focus(); }
        reindex(root);
        scan(root);
    });
    document.addEventListener('change', function (event) {
        var target = event.target as Element;
        if (target.matches('[data-datarule-domain]')) {
            var root = (target.closest('form') as Element).querySelector('[data-datarule-editor]') as RuleRoot | null;
            if (root) changeDomain(target as HTMLSelectElement, root);
        } else if (target.matches('[data-row-field]')) {
            var editor = target.closest('[data-datarule-editor]') as RuleRoot;
            fillOperators(editor, target.closest('[data-datarule-row]') as Element, '');
            scan(editor);
        }
    });
    function initDataruleEditor(rootEl: HTMLElement, signal?: AbortSignal) {
        var root = rootEl as RuleRoot;
        root.querySelectorAll('[data-datarule-row]').forEach(function (row) { fillRow(root, row); });
        if (!root.querySelector('[data-datarule-group]')) addGroup(root);
        var domain = (root.closest('form') as HTMLFormElement).querySelector('[data-datarule-domain]') as HTMLSelectElement;
        domain.setAttribute('data-current-domain', domain.value);
        reindex(root);
        if (signal) {
            signal.addEventListener('abort', function () {
                if (root._schemaRequest) {
                    root._schemaRequest.abort();
                    root._schemaRequest = null;
                }
            }, { once: true });
        }
    }
    if (typeof WBUI.registerControl === 'function') {
        WBUI.registerControl('[data-datarule-editor]', 'DataruleEditor', initDataruleEditor);
    } else if (WBUI.register) {
        WBUI.register(function (scope) {
            (scope || document).querySelectorAll<HTMLElement>('[data-datarule-editor]').forEach(function (rootEl) {
                if (!WBUI.markOnce(rootEl, 'DataruleEditor')) return;
                initDataruleEditor(rootEl);
            });
        });
    }
})(window as WBUIGlobalHost);
