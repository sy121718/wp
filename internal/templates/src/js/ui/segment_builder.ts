/* ui/segment_builder.js — 分群条件可视化构建器。
 *
 * 服务端的条件树白名单在 mail_segment_query.go（and/or/not 组合 + 叶子条件），
 * 这里只把同一份白名单变成点得出的控件：字段 → 允许的操作符 → 值控件。
 * 提交载体始终是 hidden 域 condition_json；「原始 JSON」折叠区可以直接写，
 * 改它即重建界面，界面改动也立即回写它 —— 两边不会各说一套。
 *
 * 不做的事：不校验业务（服务端仍是唯一裁判）、不拼 HTML 选项（字段/操作符表是
 * 前者由本控件维护的结构事实，不是界面文案，文案走 data-label 由 Jet 提供）。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = global.WBUI as WBUIRuntime | undefined;
    if (!WBUI) { return; }

    interface CmpSpec { value: string; label: string; kind: string; }

    interface FieldSpec {
        value: string;
        label: string;
        attr?: boolean;
        cmps: CmpSpec[];
    }

    var TEXT = 'text';
    var NUMBER = 'number';
    var DATE_DAYS = 'days';

    var FIELDS: FieldSpec[] = [
        {
            value: 'status', label: '',
            cmps: [
                { value: 'eq', label: '=', kind: TEXT },
                { value: 'ne', label: '≠', kind: TEXT },
                { value: 'in', label: 'in', kind: TEXT },
                { value: 'not_in', label: 'not in', kind: TEXT }
            ]
        },
        {
            value: 'source', label: '',
            cmps: [
                { value: 'eq', label: '=', kind: TEXT },
                { value: 'ne', label: '≠', kind: TEXT },
                { value: 'in', label: 'in', kind: TEXT },
                { value: 'not_in', label: 'not in', kind: TEXT }
            ]
        },
        {
            value: 'tags', label: '',
            cmps: [
                { value: 'contains', label: 'contains', kind: TEXT },
                { value: 'not_contains', label: 'not contains', kind: TEXT }
            ]
        },
        {
            value: 'list', label: '',
            cmps: [
                { value: 'in', label: 'in', kind: TEXT },
                { value: 'not_in', label: 'not in', kind: TEXT }
            ]
        },
        {
            value: 'subscribed_at', label: '',
            cmps: [
                { value: 'within_days', label: 'within days', kind: DATE_DAYS },
                { value: 'before_days', label: 'before days', kind: DATE_DAYS },
                { value: 'is_set', label: 'is set', kind: '' },
                { value: 'is_not_set', label: 'is not set', kind: '' }
            ]
        },
        {
            value: 'last_activity_at', label: '',
            cmps: [
                { value: 'within_days', label: 'within days', kind: DATE_DAYS },
                { value: 'before_days', label: 'before days', kind: DATE_DAYS },
                { value: 'is_set', label: 'is set', kind: '' },
                { value: 'is_not_set', label: 'is not set', kind: '' }
            ]
        },
        {
            value: 'attr.', label: '', attr: true,
            cmps: [
                { value: 'eq', label: '=', kind: TEXT },
                { value: 'ne', label: '≠', kind: TEXT },
                { value: 'in', label: 'in', kind: TEXT },
                { value: 'not_in', label: 'not in', kind: TEXT },
                { value: 'contains', label: 'contains', kind: TEXT },
                { value: 'gt', label: '>', kind: NUMBER },
                { value: 'gte', label: '≥', kind: NUMBER },
                { value: 'lt', label: '<', kind: NUMBER },
                { value: 'lte', label: '≤', kind: NUMBER }
            ]
        },
        {
            value: 'event.sent', label: '', cmps: [{ value: 'within_days_count', label: 'within days, count', kind: NUMBER }]
        },
        {
            value: 'event.delivered', label: '', cmps: [{ value: 'within_days_count', label: 'within days, count', kind: NUMBER }]
        },
        {
            value: 'event.open', label: '', cmps: [{ value: 'within_days_count', label: 'within days, count', kind: NUMBER }]
        },
        {
            value: 'event.click', label: '', cmps: [{ value: 'within_days_count', label: 'within days, count', kind: NUMBER }]
        },
        {
            value: 'event.bounce', label: '', cmps: [{ value: 'within_days_count', label: 'within days, count', kind: NUMBER }]
        },
        {
            value: 'event.unsubscribe', label: '', cmps: [{ value: 'within_days_count', label: 'within days, count', kind: NUMBER }]
        }
    ];

    var OPS = [
        { value: 'and', label: '' },
        { value: 'or', label: '' },
        { value: 'not', label: '' }
    ];

    function fieldSpec(field: string): FieldSpec | null {
        for (var i = 0; i < FIELDS.length; i++) {
            var spec = FIELDS[i];
            if (spec.attr) {
                if (field.indexOf('attr.') === 0) { return spec; }
                continue;
            }
            if (spec.value === field) { return spec; }
        }
        return null;
    }

    function cmpSpec(spec: FieldSpec | null, cmp: string): CmpSpec | null {
        if (!spec) { return null; }
        for (var i = 0; i < spec.cmps.length; i++) {
            if (spec.cmps[i].value === cmp) { return spec.cmps[i]; }
        }
        return null;
    }

    function localText(key: string, fallback: string): string {
        var host = document.querySelector('[data-seg-labels]') as HTMLElement | null;
        var text = host ? (host.getAttribute('data-' + key) || '') : '';
        return text || fallback;
    }

    function el<K extends HTMLElement>(tag: string, cls?: string): K {
        var node = document.createElement(tag) as unknown as K;
        if (cls) { node.className = cls; }
        return node;
    }

    function select(options: Array<{ value: string; label: string }>, value: string): HTMLSelectElement {
        var s = el<HTMLSelectElement>('select', 'form-select');
        for (var i = 0; i < options.length; i++) {
            var o = document.createElement('option');
            o.value = options[i].value;
            o.textContent = options[i].label;
            if (options[i].value === value) { o.selected = true; }
            s.appendChild(o);
        }
        return s;
    }

    function fieldOptions(): Array<{ value: string; label: string }> {
        var out: Array<{ value: string; label: string }> = [];
        for (var i = 0; i < FIELDS.length; i++) {
            var spec = FIELDS[i];
            out.push({ value: spec.value, label: localText('field-' + spec.value.replace(/\./g, '-'), spec.value) });
        }
        return out;
    }

    /* ---------- 模型读写 ---------- */

    interface Leaf { field: string; attrKey: string; cmp: string; value: string; }

    function parseLeaf(raw: unknown): Leaf | null {
        if (!raw || typeof raw !== 'object') { return null; }
        var obj = raw as Record<string, unknown>;
        var field = typeof obj.field === 'string' ? obj.field : '';
        if (!field) { return null; }
        var attrKey = '';
        if (field.indexOf('attr.') === 0) {
            attrKey = field.slice(5);
            field = 'attr.';
        }
        var cmp = typeof obj.cmp === 'string' ? obj.cmp : '';
        var value = obj.value === undefined || obj.value === null ? '' : String(obj.value);
        if (Array.isArray(obj.value)) { value = (obj.value as unknown[]).map(String).join(','); }
        return { field: field, attrKey: attrKey, cmp: cmp, value: value };
    }

    function leafJSON(leaf: Leaf): Record<string, unknown> | null {
        if (!leaf.field || !leaf.cmp) { return null; }
        var field = leaf.field === 'attr.' ? 'attr.' + leaf.attrKey.trim() : leaf.field;
        if (field === 'attr.' || field === 'attr..') { return null; }
        var value: unknown = leaf.value;
        var spec = cmpSpec(fieldSpec(field), leaf.cmp);
        if (spec && (spec.kind === NUMBER || spec.kind === DATE_DAYS)) {
            var num = parseInt(leaf.value, 10);
            if (isNaN(num)) { return null; }
            value = num;
        } else if (leaf.cmp === 'in' || leaf.cmp === 'not_in') {
            value = leaf.value.split(',').map(function (v) { return v.trim(); }).filter(function (v) { return v !== ''; });
        } else if (leaf.cmp === 'is_set' || leaf.cmp === 'is_not_set') {
            return { field: field, cmp: leaf.cmp };
        }
        return { field: field, cmp: leaf.cmp, value: value };
    }

    /* ---------- 渲染 ---------- */

    function renderLeaf(row: HTMLElement, leaf: Leaf, onChange: () => void): void {
        row.textContent = '';
        row.className = 'action-row';

        var fieldWrap = el<HTMLDivElement>('div');
        var fieldSel = select(fieldOptions(), leaf.field);
        fieldSel.addEventListener('change', function () {
            leaf.field = fieldSel.value;
            var spec = fieldSpec(leaf.field);
            leaf.cmp = spec && spec.cmps.length ? spec.cmps[0].value : '';
            onChange();
        });
        fieldWrap.appendChild(fieldSel);
        row.appendChild(fieldWrap);

        if (leaf.field === 'attr.') {
            var keyInput = el<HTMLInputElement>('input', 'form-input');
            keyInput.type = 'text';
            keyInput.value = leaf.attrKey;
            keyInput.placeholder = localText('hint-attrkey', '属性键名');
            keyInput.addEventListener('input', function () { leaf.attrKey = keyInput.value; onChange(); });
            row.appendChild(keyInput);
        }

        var spec = fieldSpec(leaf.field);
        var cmpSel = select(spec ? spec.cmps.map(function (c) { return { value: c.value, label: localText('cmp-' + c.value, c.label) }; }) : [], leaf.cmp);
        cmpSel.addEventListener('change', function () { leaf.cmp = cmpSel.value; onChange(); });
        row.appendChild(cmpSel);

        var chosen = cmpSpec(spec, leaf.cmp);
        if (chosen && chosen.kind !== '') {
            var valueInput = el<HTMLInputElement>('input', 'form-input');
            valueInput.type = chosen.kind === TEXT ? 'text' : 'number';
            if (chosen.kind === NUMBER || chosen.kind === DATE_DAYS) { valueInput.min = '0'; }
            valueInput.value = leaf.value;
            valueInput.placeholder = chosen.kind === TEXT
                ? localText('hint-value', '值（in / not_in 用逗号分隔）')
                : localText('hint-num', '数值');
            valueInput.addEventListener('input', function () { leaf.value = valueInput.value; onChange(); });
            row.appendChild(valueInput);
        }

        var rm = el<HTMLButtonElement>('button', 'btn btn-sm btn-ghost');
        rm.type = 'button';
        rm.textContent = localText('label-remove', '删除');
        rm.addEventListener('click', function () {
            var parent = row.parentElement;
            row.remove();
            if (parent) { afterRemove(parent); }
            onChange();
        });
        row.appendChild(rm);
    }

    function afterRemove(parent: HTMLElement): void {
        var hook = parent as HTMLElement & { __segRefresh?: () => void };
        if (typeof hook.__segRefresh === 'function') { hook.__segRefresh(); }
    }

    interface GroupModel { op: string; children: unknown[]; }

    function renderGroup(host: HTMLElement, group: GroupModel, onChange: () => void): void {
        host.textContent = '';
        host.className = 'stack';
        host.setAttribute('data-seg-group', group.op);

        var head = el<HTMLDivElement>('div', 'action-row');
        head.appendChild(select(OPS.map(function (op) { return { value: op.value, label: localText('op-' + op.value, op.value) }; }), group.op));
        var opSel = head.querySelector('select') as HTMLSelectElement;
        opSel.addEventListener('change', function () { group.op = opSel.value; onChange(); });

        var body = el<HTMLDivElement>('div', 'stack');
        head.appendChild(body);
        host.appendChild(head);

        var addLeaf = el<HTMLButtonElement>('button', 'btn btn-sm');
        addLeaf.type = 'button';
        addLeaf.textContent = localText('label-addcond', '＋ 加一个条件');
        addLeaf.addEventListener('click', function () {
            group.children.push({ field: 'status', cmp: 'eq', value: '' });
            renderChildren(body, group, onChange);
            onChange();
        });

        var addGroup = el<HTMLButtonElement>('button', 'btn btn-sm btn-ghost');
        addGroup.type = 'button';
        addGroup.textContent = localText('label-addgroup', '＋ 加一组');
        addGroup.addEventListener('click', function () {
            group.children.push({ op: 'and', children: [] });
            renderChildren(body, group, onChange);
            onChange();
        });

        var actions = el<HTMLDivElement>('div', 'action-row');
        actions.appendChild(addLeaf);
        actions.appendChild(addGroup);
        head.appendChild(actions);

        renderChildren(body, group, onChange);
    }

    function renderChildren(host: HTMLElement, group: GroupModel, onChange: () => void): void {
        host.textContent = '';
        for (var i = 0; i < group.children.length; i++) {
            var child = group.children[i];
            if (child && typeof child === 'object' && typeof (child as Record<string, unknown>).op === 'string') {
                var inner = el<HTMLDivElement>('div', 'card card-body');
                host.appendChild(inner);
                var sub = child as GroupModel;
                if (!Array.isArray(sub.children)) { sub.children = []; }
                renderGroup(inner, sub, onChange);
                continue;
            }
            var leaf = parseLeaf(child);
            if (!leaf) { continue; }
            var row = el<HTMLDivElement>('div', 'action-row');
            host.appendChild(row);
            renderLeaf(row, leaf, onChange);
        }
    }

    WBUI.register(function (scope) {
        WBUI!.$$('[data-seg-builder]', scope).forEach(function (node) {
            var root = node as HTMLElement;
            if (!WBUI!.markOnce(root, 'SegmentBuilder')) { return; }
            var treeNode = root.querySelector('[data-seg-tree]');
            var jsonNode = root.querySelector('[data-seg-json]');
            var submitNode = root.querySelector('[data-seg-submit]');
            if (!treeNode || !jsonNode || !submitNode) { return; }
            var treeHost = treeNode as HTMLElement;
            var jsonBox = jsonNode as HTMLTextAreaElement;
            var submit = submitNode as HTMLInputElement;

            var model: GroupModel = { op: 'and', children: [] };

            function sync(): void {
                var payload = model.children.length ? model : null;
                var text = payload ? JSON.stringify(payload) : '';
                jsonBox.value = text;
                submit.value = text;
            }

            function load(raw: string): void {
                model = { op: 'and', children: [] };
                var text = (raw || '').trim();
                if (text) {
                    try {
                        var parsed = JSON.parse(text);
                        if (parsed && typeof parsed === 'object' && typeof parsed.op === 'string') {
                            model = parsed as GroupModel;
                            if (!Array.isArray(model.children)) { model.children = []; }
                        } else if (parsed) {
                            model.children.push(parsed);
                        }
                    } catch (err) {
                        /* 原文保留在文本域里：让用户自己改，界面显示空组而不是吞掉输入。 */
                        window.setTimeout(function () { jsonBox.value = text; submit.value = text; }, 0);
                    }
                }
            }

            load(jsonBox.value);
            renderGroup(treeHost, model, sync);
            sync();

            jsonBox.addEventListener('input', function () {
                load(jsonBox.value);
                renderGroup(treeHost, model, sync);
                submit.value = jsonBox.value;
            });

            root.addEventListener('click', function (e) {
                var target = e.target as HTMLElement | null;
                if (!target) { return; }
                if (!target.closest('[data-seg-add-leaf]') && !target.closest('[data-seg-add-group]')) { return; }
                e.preventDefault();
                var asGroup = !!target.closest('[data-seg-add-group]');
                model.children.push(asGroup ? { op: 'and', children: [] } : { field: 'status', cmp: 'eq', value: '' });
                renderGroup(treeHost, model, sync);
                sync();
            });
        });
    });
})(window as WBUIGlobalHost);
