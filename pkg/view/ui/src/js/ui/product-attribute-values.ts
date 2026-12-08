/* 属性值行只编辑 DOM；写入由写基座按显式 JSON 对象提交，响应仍由 Jet 输出。 */
(function (global: WBUIGlobalHost) {
    'use strict';

    // elementOf 事件目标收窄：只有 Element 才有 closest。
    function elementOf(target: EventTarget | null): Element | null {
        return target instanceof Element ? target : null;
    }

    // 属性值行读出的对象：具名字段有确定类型，其余字段按名字写入。
    type AttributeValueItem = import('./application-json.generated.d.ts').AttributeValueReq;
    type SetAttributeValuesReq = import('./application-json.generated.d.ts').SetAttributeValuesReq;
    type CreateAttributeReq = import('./application-json.generated.d.ts').CreateAttributeReq;
    type UpdateAttributeReq = import('./application-json.generated.d.ts').UpdateAttributeReq;

    document.addEventListener('click', function (event) {
        var target = elementOf(event.target);
        if (!target) return;
        var add = target.closest('[data-attribute-add]');
        if (add) {
            // 标记只落在 [data-attribute-values] 卡片上。
            var host = add.closest('[data-attribute-values]') as Element;
            var fragment = (host.querySelector('[data-attribute-prototype]') as HTMLTemplateElement).content.cloneNode(true);
            var list = host.querySelector('[data-attribute-value-list]') as Element;
            list.appendChild(fragment);
            (list.lastElementChild as Element).querySelector<HTMLElement>('[data-attribute-field="label"]')!.focus();
            return;
        }
        var remove = target.closest('[data-attribute-remove]');
        if (remove) (remove.closest('[data-attribute-value-row]') as Element).remove();
    });
    var ui = global.WBUI as WBUIRuntime;
    if (!ui || !ui.writeBase) return;
    ui.writeBase.registerPayloadBuilder('product-attribute-values', function (form) {
        var fields = new FormData(form);
        var values: AttributeValueItem[] = [];
        form.querySelectorAll('[data-attribute-value-row]').forEach(function (row) {
            var item: AttributeValueItem = {id: '', key: '', label: '', sort: 0, enabled: true};
            row.querySelectorAll<HTMLElement>('[data-attribute-field]').forEach(function (node) {
                var name = node.getAttribute('data-attribute-field') as string;
                if (name === 'enabled') item.enabled = !!(node as HTMLInputElement).checked;
                else if (name === 'sort') item.sort = Number((node as HTMLInputElement).value || 0);
                else if (name === 'id' || name === 'key' || name === 'label') item[name] = (node as HTMLInputElement).value;
            });
            values.push(item);
        });
        return {projectId: String(fields.get('projectId') || ''), id: String(fields.get('id') || ''), values: values} satisfies SetAttributeValuesReq;
    });

    /* 属性组新建/编辑：同一张抽屉里既有组字段（name/key/sort/isVariation）又有值行。
       组字段走普通 name 输入，值行走 data-attribute-field 行；两者都要进对象，
       否则服务端拿到的组字段是空的（只有 values）。 */
    ui.writeBase.registerPayloadBuilder('product-attribute-group', function (form) {
        var fields = new FormData(form);
        var values: AttributeValueItem[] = [];
        form.querySelectorAll('[data-attribute-value-row]').forEach(function (row) {
            var item: AttributeValueItem = {id: '', key: '', label: '', sort: 0, enabled: true};
            row.querySelectorAll<HTMLElement>('[data-attribute-field]').forEach(function (node) {
                var name = node.getAttribute('data-attribute-field') as string;
                if (name === 'enabled') item.enabled = !!(node as HTMLInputElement).checked;
                else if (name === 'sort') item.sort = Number((node as HTMLInputElement).value || 0);
                else if (name === 'id' || name === 'key' || name === 'label') item[name] = (node as HTMLInputElement).value;
            });
            values.push(item);
        });
        // 新建抽屉的 id 与值行都是按需补上的键。
        var payload: Omit<CreateAttributeReq, 'values'> & Partial<Pick<CreateAttributeReq, 'values'> & Pick<UpdateAttributeReq, 'id'>> = {
            projectId: String(fields.get('projectId') || ''),
            key: String(fields.get('key') || ''),
            name: String(fields.get('name') || ''),
            sort: Number(fields.get('sort') || 0),
            isVariation: fields.get('isVariation') === '1'
        };
        // 新建抽屉没有 id；把空 id 也提交上去会让线上键超出 create DTO 的字段表。
        if (fields.get('id')) payload.id = String(fields.get('id'));
        // 值行只在新建抽屉里渲染：编辑时没有行就不提交 values。
        // 编辑 DTO 不含 values，带上空数组只是给服务端一个会被忽略的键。
        if (values.length > 0) payload.values = values;
        return payload;
    });
})(window as WBUIGlobalHost);
