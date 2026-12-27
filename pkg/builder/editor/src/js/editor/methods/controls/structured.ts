// 表格和通用表单的结构化内容编辑；直接维护现有 props，不引入第二份文档形状。
import { clone } from '../../core.js';
import { wbText, wbFormat } from '../../i18n.js';
import { commit, heading } from './base.js';
import type { ControlContext } from './base.ts';
import { mountTableModalTrigger } from './table-modal.js';

/** 表格组件的 props：表头 + 行。 */
interface TableProps {
    headers?: string[];
    rows?: string[][];
}

/** 表单组件的一个字段。 */
interface FormField {
    type?: string;
    label?: string;
    name?: string;
    placeholder?: string;
    required?: boolean;
    options?: { value: string; label: string }[];
    value?: string;
    min?: string;
    max?: string;
    width?: string;
    stepper?: boolean;
    radioStyle?: string;
    showIfField?: string;
    showIfValue?: string;
}

/** 表单组件的 props。 */
interface FormProps {
    fields?: FormField[];
}

// 表头与每一行一起提交，一个结构动作对应一次撤销。
function updateProps<T extends object>(ctx: ControlContext, change: (props: T) => void): void {
    var props = clone(ctx.node.props || {}) as T;
    change(props);
    commit(ctx, 'props', props);
}

function action(parent: Element, label: string, run: () => void, disabled?: boolean): HTMLButtonElement {
    var button = document.createElement('button');
    button.type = 'button';
    button.className = 'wb-btn wb-btn-secondary wb-btn-sm';
    button.textContent = label;
    button.disabled = !!disabled;
    button.addEventListener('click', run);
    parent.appendChild(button);
    return button;
}

function tableColumns(props: TableProps): number {
    return Math.max((props.headers || []).length, ...(props.rows || []).map(function (row) { return row.length; }), 0);
}

function addTableColumn(props: TableProps): void {
    var count = tableColumns(props);
    if (props.headers && props.headers.length) props.headers.push(wbFormat(wbText('wbIns211', '列{num}'), { num: count + 1 }));
    props.rows = (props.rows || []).map(function (row) { return row.concat(''); });
    if (!count) props.headers = [wbFormat(wbText('wbIns211', '列{num}'), { num: 1 })];
}

function removeTableColumn(props: TableProps, column: number): void {
    if (props.headers) props.headers.splice(column, 1);
    (props.rows || []).forEach(function (row) { row.splice(column, 1); });
}

export function tablePanel(ctx: ControlContext): void {
    heading(ctx, wbText('wbIns213', '表格内容'));
    var modalBar = document.createElement('div');
    modalBar.className = 'wb-structured-actions';
    mountTableModalTrigger(ctx, modalBar);
    ctx.panel.appendChild(modalBar);
    var props = (ctx.node.props || {}) as TableProps;
    var columns = tableColumns(props);
    var scroller = document.createElement('div');
    scroller.className = 'wb-table-editor';
    var grid = document.createElement('table');
    var head = document.createElement('thead');
    var top = document.createElement('tr');
    var spacer = document.createElement('th');
    spacer.textContent = wbText('wbIns212', '行'); top.appendChild(spacer);
    for (let col = 0; col < columns; col++) {
        var th = document.createElement('th');
        var input = document.createElement('input');
        input.className = 'form-input form-input--sm';
        input.type = 'text';
        input.value = (props.headers || [])[col] || '';
        input.placeholder = wbFormat(wbText('wbIns211', '列{num}'), { num: col + 1 });
        input.setAttribute('aria-label', wbFormat(wbText('wbIns214', '第{col}列表头'), { col: col + 1 }));
        input.addEventListener('change', function (event) {
            updateProps<TableProps>(ctx, function (next) {
                if (!next.headers || !next.headers.length) next.headers = Array.from({length: columns}, function (_, index) { return wbFormat(wbText('wbIns211', '列{num}'), { num: index + 1 }); });
                next.headers[col] = (event.target as HTMLInputElement).value;
            });
        });
        th.appendChild(input);
        action(th, wbFormat(wbText('wbIns215', '删除第{col}列'), { col: col + 1 }), function () {
            updateProps<TableProps>(ctx, function (next) { removeTableColumn(next, col); });
            ctx.self.syncInspector();
        }, columns <= 1);
        top.appendChild(th);
    }
    head.appendChild(top); grid.appendChild(head);
    var body = document.createElement('tbody');
    ((props.rows || []) as string[][]).forEach(function (row, rowIndex) {
        var tr = document.createElement('tr');
        var label = document.createElement('th');
        label.scope = 'row'; label.textContent = String(rowIndex + 1);
        action(label, wbFormat(wbText('wbIns216', '删除第{row}行'), { row: rowIndex + 1 }), function () {
            updateProps<TableProps>(ctx, function (next) { next.rows!.splice(rowIndex, 1); });
            ctx.self.syncInspector();
        });
        tr.appendChild(label);
        row.forEach(function (value, column) {
            var td = document.createElement('td');
            var input = document.createElement('input');
            input.className = 'form-input form-input--sm';
            input.type = 'text'; input.value = value;
            input.setAttribute('aria-label', wbFormat(wbText('wbIns217', '第{row}行第{col}列'), { row: rowIndex + 1, col: column + 1 }));
            input.addEventListener('change', function (event) {
                commit(ctx, 'props.rows.' + rowIndex + '.' + column, (event.target as HTMLInputElement).value);
            });
            td.appendChild(input); tr.appendChild(td);
        });
        body.appendChild(tr);
    });
    grid.appendChild(body); scroller.appendChild(grid); ctx.panel.appendChild(scroller);
    var toolbar = document.createElement('div'); toolbar.className = 'wb-structured-actions';
    action(toolbar, wbText('wbIns218', '+ 添加行'), function () {
        updateProps<TableProps>(ctx, function (next) {
            if (!tableColumns(next)) next.headers = [wbFormat(wbText('wbIns211', '列{num}'), { num: 1 })];
            next.rows = next.rows || [];
            next.rows.push(Array(tableColumns(next)).fill(''));
        });
        ctx.self.syncInspector();
    });
    action(toolbar, wbText('wbIns219', '+ 添加列'), function () {
        updateProps<TableProps>(ctx, addTableColumn);
        ctx.self.syncInspector();
    });
    ctx.panel.appendChild(toolbar);
}

export function formPanel(ctx: ControlContext): void {
    heading(ctx, wbText('wbIns220', '表单字段'));
    const mountedDocument = ctx.self.doc;
    const mountedNode = ctx.self.findNode(ctx.node.id);
    const wrap = document.createElement('div');
    ctx.panel.appendChild(wrap);
    const status = document.createElement('p');
    status.className = 'wb-hint'; status.setAttribute('role', 'alert');
    wrap.appendChild(status);
    const fields = ((mountedNode?.props || {}).fields || []) as FormField[];
    function active(): boolean {
        return wrap.isConnected && ctx.self.doc === mountedDocument &&
            ctx.self.findNode(ctx.node.id) === mountedNode &&
            ctx.self.selectedId === ctx.node.id && !mountedNode?.locked;
    }
    function update(change: (next: FormField[]) => string | void): boolean {
        if (!active() || !mountedNode) return false;
        const props = clone(mountedNode.props || {}) as FormProps;
        const next = props.fields || (props.fields = []);
        const error = change(next);
        if (error) { status.textContent = error; ctx.self.feedback?.fail('field', error); return false; }
        if (JSON.stringify(next) === JSON.stringify(fields)) return false;
        ctx.self.feedback?.clear('field');
        commit({ ...ctx, node: mountedNode }, 'props', props);
        ctx.self.syncInspector();
        return true;
    }
    function input(parent: Element, label: string, value: string, change: (value: string) => void, choices?: [string, string][]): void {
        const row = document.createElement('label'); row.className = 'wb-field';
        const caption = document.createElement('span'); caption.textContent = label; row.appendChild(caption);
        const control = choices ? document.createElement('select') : document.createElement('input');
        control.className = choices ? 'form-select form-select--compact' : 'form-input form-input--sm';
        if (choices) choices.forEach(([v, text]) => { const option = document.createElement('option'); option.value = v; option.textContent = text; control.appendChild(option); });
        control.value = value; control.setAttribute('aria-label', label); control.disabled = !!mountedNode?.locked;
        control.addEventListener('change', () => { if (control.isConnected && active()) change(control.value); });
        row.appendChild(control); parent.appendChild(row);
    }
    function formAction(parent: Element, label: string, run: () => void, disabled?: boolean): void {
        const button = action(parent, label, () => { if (button.isConnected && active()) run(); }, disabled || !!mountedNode?.locked);
    }
    fields.forEach((item, index) => {
        const group = document.createElement('details'); group.className = 'wb-form-field';
        group.open = index === (ctx.self._formEditingIndex || 0);
        const summary = document.createElement('summary'); summary.textContent = (index + 1) + '. ' + (item.label || wbText('wbIns221', '未命名字段')); group.appendChild(summary);
        group.addEventListener('toggle', () => { if (active() && group.open) ctx.self._formEditingIndex = index; });
        const panel = document.createElement('div'); panel.className = 'wb-form-field-body'; group.appendChild(panel);
        const fieldNo = index + 1;
        const kinds: [string, string][] = [
            ['text', wbText('wbIns222', '单行文本')],
            ['email', wbText('wbIns223', '邮箱')],
            ['tel', wbText('wbIns224', '电话')],
            ['url', wbText('wbIns225', '网址 URL')],
            ['number', wbText('wbIns226', '数字 / 步进器')],
            ['date', wbText('wbIns227', '日期选择')],
            ['textarea', wbText('wbIns228', '多行文本')],
            ['select', wbText('wbIns229', '下拉选择')],
            ['radio', wbText('wbIns230', '单选组 / 胶囊单选')],
            ['checkbox', wbText('wbIns231', '复选框')],
            ['switch', wbText('wbIns232', '拨动开关')],
            ['range', wbText('wbIns233', '区间滑块')],
            ['tags', wbText('wbIns234', '多标签输入')],
            ['heading', wbText('wbIns235', '分段小标题')],
        ];
        const ftype = item.type || 'text';
        if (item.type && !kinds.some(([value]) => value === item.type)) kinds.push([item.type, item.type]);
        input(panel, wbText('wbIns238', '字段类型'), ftype, value => {
            update(next => {
                next[index].type = value;
                if ((value === 'select' || value === 'radio') && !next[index].options?.length) {
                    next[index].options = [{ value: 'option1', label: wbText('wbIns236', '选项一') }, { value: 'option2', label: wbText('wbIns237', '选项二') }];
                }
            });
        }, kinds);
        input(panel, wbText('wbIns239', '字段标签'), item.label || '', value => { update(next => { next[index].label = value; }); });
        if (ftype !== 'heading') {
            input(panel, wbText('wbIns240', '提交字段名'), item.name || '', value => { update(next => { next[index].name = value; }); });
            input(panel, wbText('wbIns241', '栅格列宽'), item.width || '100', value => { update(next => { next[index].width = value === '100' ? undefined : value; }); }, [
                ['100', wbText('wbIns242', '整行 100%')],
                ['50', wbText('wbIns243', '半宽并排 50%')],
                ['33', wbText('wbIns244', '三分之一宽 33%')],
            ]);
            const required = document.createElement('label'); required.className = 'wb-field wb-check-field';
            const check = document.createElement('input'); check.type = 'checkbox'; check.checked = !!item.required; check.disabled = !!mountedNode?.locked;
            check.setAttribute('aria-label', wbFormat(wbText('wbIns246', '第{index}字段必填'), { index: fieldNo })); check.addEventListener('change', () => { if (check.isConnected) update(next => { next[index].required = check.checked; }); });
            const reqText = document.createElement('span'); reqText.textContent = wbText('wbIns245', '必填');
            required.append(check, reqText); panel.appendChild(required);
        }
        if (ftype === 'number') {
            const stepRow = document.createElement('label'); stepRow.className = 'wb-field wb-check-field'; stepRow.textContent = wbText('wbIns247', '步进器加减按钮 (+/-)');
            const stepCheck = document.createElement('input'); stepCheck.type = 'checkbox'; stepCheck.checked = !!item.stepper; stepCheck.disabled = !!mountedNode?.locked;
            stepCheck.setAttribute('aria-label', wbFormat(wbText('wbIns248', '第{index}字段步进器'), { index: fieldNo })); stepCheck.addEventListener('change', () => { if (stepCheck.isConnected) update(next => { next[index].stepper = stepCheck.checked || undefined; }); });
            stepRow.appendChild(stepCheck); panel.appendChild(stepRow);
        }
        if (ftype === 'radio') {
            input(panel, wbText('wbIns249', '单选外观'), item.radioStyle || 'dot', value => { update(next => { next[index].radioStyle = value === 'dot' ? undefined : value; }); }, [
                ['dot', wbText('wbIns250', '标准圆点')],
                ['pill', wbText('wbIns251', '胶囊分段滑块')],
            ]);
        }
        if (ftype === 'number' || ftype === 'range' || ftype === 'date') {
            input(panel, wbText('wbIns252', '最小值 (min)'), item.min || '', value => { update(next => { next[index].min = value || undefined; }); });
            input(panel, wbText('wbIns253', '最大值 (max)'), item.max || '', value => { update(next => { next[index].max = value || undefined; }); });
        }
        if (!['checkbox', 'switch', 'select', 'radio', 'range', 'heading'].includes(ftype) && !(ftype === 'number' && item.stepper)) {
            input(panel, wbText('wbIns254', '占位提示'), item.placeholder || '', value => { update(next => { next[index].placeholder = value; }); });
        }
        if (ftype === 'tags' || ftype === 'range' || ftype === 'number') {
            input(panel, wbText('wbIns255', '初始默认值'), item.value || '', value => { update(next => { next[index].value = value || undefined; }); });
        }
        if (ftype !== 'heading') {
            const siblings: [string, string][] = [['', wbText('wbIns256', '始终显示（无条件）')]];
            fields.forEach((sib, sIdx) => {
                if (sIdx !== index && sib.type !== 'heading' && sib.name) {
                    siblings.push([sib.name, (sib.label || sib.name) + ' (' + sib.name + ')']);
                }
            });
            if (siblings.length > 1 || item.showIfField) {
                if (item.showIfField && !siblings.some(([v]) => v === item.showIfField)) siblings.push([item.showIfField, item.showIfField]);
                input(panel, wbText('wbIns257', '条件显示依赖字段'), item.showIfField || '', value => {
                    update(next => {
                        next[index].showIfField = value || undefined;
                        if (!value) next[index].showIfValue = undefined;
                    });
                }, siblings);
            }
            if (item.showIfField) input(panel, wbFormat(wbText('wbIns258', '第{index}字段显示条件值'), { index: fieldNo }), item.showIfValue || '', value => { update(next => { next[index].showIfValue = value; }); });
        }
        if (ftype === 'select' || ftype === 'radio') {
            const options = item.options || [];
            input(panel, wbFormat(wbText('wbIns259', '第{index}字段默认值'), { index: fieldNo }), item.value || '', value => { update(next => { next[index].value = value; }); }, [['', wbText('wbIns260', '无显式默认值')], ...options.map(option => [option.value, option.label] as [string, string])]);
            options.forEach((option, optionIndex) => {
                const row = document.createElement('div'); row.className = 'wb-field wb-form-opt-card';
                const optionNo = optionIndex + 1;
                const head = document.createElement('div'); head.className = 'wb-form-opt-head';
                const badge = document.createElement('span'); badge.className = 'wb-form-opt-num'; badge.textContent = '#' + optionNo;
                const acts = document.createElement('div'); acts.className = 'wb-form-opt-acts';
                const compactAct = (symbol: string, aria: string, run: () => void, disabled?: boolean) => {
                    const btn = document.createElement('button');
                    btn.type = 'button';
                    btn.className = 'wb-btn wb-btn-sm wb-btn-secondary wb-form-opt-btn';
                    btn.textContent = symbol;
                    btn.title = aria;
                    btn.setAttribute('aria-label', aria);
                    btn.disabled = !!disabled || !!mountedNode?.locked;
                    btn.addEventListener('click', () => { if (btn.isConnected && active()) run(); });
                    acts.appendChild(btn);
                };
                compactAct('↑', wbFormat(wbText('wbIns263', '上移第{index}字段第{option}选项'), { index: fieldNo, option: optionNo }), () => { update(next => { const list = next[index].options!; list.splice(optionIndex - 1, 0, list.splice(optionIndex, 1)[0]); }); }, optionIndex === 0);
                compactAct('↓', wbFormat(wbText('wbIns264', '下移第{index}字段第{option}选项'), { index: fieldNo, option: optionNo }), () => { update(next => { const list = next[index].options!; list.splice(optionIndex + 1, 0, list.splice(optionIndex, 1)[0]); }); }, optionIndex === options.length - 1);
                compactAct('×', wbFormat(wbText('wbIns265', '删除第{index}字段第{option}选项'), { index: fieldNo, option: optionNo }), () => { update(next => {
                    const current = next[index], list = current.options!, value = list[optionIndex].value;
                    if (list.length <= 1) return wbText('wbIns268', '至少保留一个选项。');
                    if (current.value === value || next.some(field => field.showIfField === current.name && field.showIfValue === value)) return wbText('wbIns269', '选项仍被默认值或显示条件引用，请先调整引用。');
                    list.splice(optionIndex, 1);
                }); });
                head.append(badge, acts);
                row.appendChild(head);
                input(row, wbFormat(wbText('wbIns261', '第{index}字段第{option}选项提交值'), { index: fieldNo, option: optionNo }), option.value, value => { update(next => {
                    const current = next[index], list = current.options!;
                    if (!value.trim()) return wbText('wbIns266', '选项提交值不能为空。');
                    if (list.some((entry, at) => at !== optionIndex && entry.value === value)) return wbText('wbIns267', '选项提交值重复，请使用不同的值。');
                    const old = list[optionIndex].value; list[optionIndex].value = value;
                    if (current.value === old) current.value = value;
                    next.forEach(field => { if (field.showIfField === current.name && field.showIfValue === old) field.showIfValue = value; });
                }); });
                input(row, wbFormat(wbText('wbIns262', '第{index}字段第{option}选项标签'), { index: fieldNo, option: optionNo }), option.label, value => { update(next => { next[index].options![optionIndex].label = value; }); });
                panel.appendChild(row);
            });
            formAction(panel, wbFormat(wbText('wbIns272', '+ 添加第{index}字段选项'), { index: fieldNo }), () => { update(next => {
                const list = next[index].options || (next[index].options = []);
                if (list.length >= 20) return wbText('wbIns270', '选项数量上限为 20。');
                let number = list.length + 1; while (list.some(option => option.value === 'option' + number)) number++;
                list.push({value: 'option' + number, label: wbFormat(wbText('wbIns271', '选项{num}'), { num: number })});
            }); });
        }
        const tools = document.createElement('div'); tools.className = 'wb-structured-actions';
        function move(to: number): void { if (!active()) return; ctx.self._formEditingIndex = to; update(next => { next.splice(to, 0, next.splice(index, 1)[0]); }); }
        formAction(tools, wbText('wbIns273', '上移'), () => move(index - 1), index === 0);
        formAction(tools, wbText('wbIns274', '下移'), () => move(index + 1), index === fields.length - 1);
        formAction(tools, wbText('wbIns275', '删除字段'), () => { update(next => { if (next.some(field => field.showIfField === next[index].name)) return wbText('wbIns276', '字段仍被显示条件引用，请先调整引用。'); next.splice(index, 1); }); }, fields.length <= 1);
        panel.appendChild(tools); wrap.appendChild(group);
    });
    formAction(wrap, wbText('wbIns277', '+ 添加字段'), () => { update(next => {
        let number = next.length + 1; while (next.some(item => item.name === 'field' + number)) number++;
        next.push({type: 'text', label: wbText('wbIns278', '新字段'), name: 'field' + number}); ctx.self._formEditingIndex = next.length - 1;
    }); });
    const hint = document.createElement('p'); hint.className = 'wb-hint'; hint.textContent = wbText('wbIns279', '提交字段名用于接收数据；提交地址由发布管线自动生成，无需手填。'); wrap.appendChild(hint);
}

/** 结算表单字段项（与 checkoutform.Field 序列化形状一致）。 */
interface CheckoutFieldItem {
    key: string;
    label?: string;
    required?: boolean;
    placeholder?: string;
}

/** 结算表单组件的 props。 */
interface CheckoutFormProps {
    fields?: CheckoutFieldItem[];
    collectBilling?: boolean;
}

/** 订单契约允许收集的结算字段目录（与 order/contract/data_source.go CheckoutFormFields 对齐）。 */
interface CheckoutCatalogEntry {
    key: string;
    labelKey: string;
    label: string;
    group: string;
    mandatory: boolean;
    defaultOn: boolean;
}

function checkoutGroupLabel(group: string): string {
    if (group === 'contact') return wbText('wbIns280', '联系信息');
    if (group === 'shipping') return wbText('wbIns281', '收货地址');
    if (group === 'billing') return wbText('wbIns282', '账单地址');
    return group;
}

const CHECKOUT_FIELD_CATALOG: CheckoutCatalogEntry[] = [
    { key: 'email', labelKey: 'wbIns223', label: '邮箱', group: 'contact', mandatory: true, defaultOn: true },
    { key: 'name', labelKey: 'wbIns283', label: '姓名', group: 'contact', mandatory: true, defaultOn: true },
    { key: 'phone', labelKey: 'wbIns224', label: '电话', group: 'contact', mandatory: true, defaultOn: true },
    { key: 'shipName', labelKey: 'wbIns284', label: '收货人', group: 'shipping', mandatory: false, defaultOn: false },
    { key: 'shipPhone', labelKey: 'wbIns285', label: '收货电话', group: 'shipping', mandatory: false, defaultOn: false },
    { key: 'country', labelKey: 'wbIns286', label: '国家/地区', group: 'shipping', mandatory: false, defaultOn: true },
    { key: 'province', labelKey: 'wbIns287', label: '省/州', group: 'shipping', mandatory: false, defaultOn: true },
    { key: 'city', labelKey: 'wbIns288', label: '城市', group: 'shipping', mandatory: false, defaultOn: true },
    { key: 'district', labelKey: 'wbIns289', label: '区/县', group: 'shipping', mandatory: false, defaultOn: true },
    { key: 'address', labelKey: 'wbIns290', label: '详细地址', group: 'shipping', mandatory: true, defaultOn: true },
    { key: 'zip', labelKey: 'wbIns291', label: '邮编', group: 'shipping', mandatory: false, defaultOn: true },
    { key: 'remark', labelKey: 'wbIns292', label: '订单备注', group: 'shipping', mandatory: false, defaultOn: true },
    { key: 'billName', labelKey: 'wbIns293', label: '账单姓名', group: 'billing', mandatory: false, defaultOn: true },
    { key: 'billPhone', labelKey: 'wbIns294', label: '账单电话', group: 'billing', mandatory: false, defaultOn: true },
    { key: 'billCountry', labelKey: 'wbIns295', label: '账单国家/地区', group: 'billing', mandatory: false, defaultOn: true },
    { key: 'billProvince', labelKey: 'wbIns296', label: '账单省/州', group: 'billing', mandatory: false, defaultOn: true },
    { key: 'billCity', labelKey: 'wbIns297', label: '账单城市', group: 'billing', mandatory: false, defaultOn: true },
    { key: 'billDistrict', labelKey: 'wbIns298', label: '账单区/县', group: 'billing', mandatory: false, defaultOn: true },
    { key: 'billAddress', labelKey: 'wbIns299', label: '账单详细地址', group: 'billing', mandatory: false, defaultOn: true },
    { key: 'billZip', labelKey: 'wbIns300', label: '账单邮编', group: 'billing', mandatory: false, defaultOn: true },
];

function normalizeCheckoutFields(raw: CheckoutFieldItem[] | undefined): CheckoutFieldItem[] {
    const byKey = new Map<string, CheckoutCatalogEntry>();
    CHECKOUT_FIELD_CATALOG.forEach(entry => { byKey.set(entry.key, entry); });
    if (!Array.isArray(raw) || raw.length === 0) {
        return CHECKOUT_FIELD_CATALOG.filter(entry => entry.defaultOn).map(entry => ({ key: entry.key }));
    }
    const seen = new Set<string>();
    const out: CheckoutFieldItem[] = [];
    raw.forEach(item => {
        const key = String((item && item.key) || '').trim();
        if (!byKey.has(key) || seen.has(key)) return;
        seen.add(key);
        const clean: CheckoutFieldItem = { key: key };
        if (item.label && item.label.trim()) clean.label = Array.from(item.label.trim()).slice(0, 60).join('');
        if (item.placeholder && item.placeholder.trim()) clean.placeholder = Array.from(item.placeholder.trim()).slice(0, 120).join('');
        if (item.required && !byKey.get(key)!.mandatory) clean.required = true;
        out.push(clean);
    });
    // 契约必填字段不可缺失，自动兜底补齐。
    CHECKOUT_FIELD_CATALOG.forEach(entry => {
        if (entry.mandatory && !seen.has(entry.key)) {
            seen.add(entry.key);
            out.push({ key: entry.key });
        }
    });
    return out;
}

export function checkoutFormPanel(ctx: ControlContext): void {
    heading(ctx, wbText('wbIns312', '结算字段'));
    const mountedDocument = ctx.self.doc;
    const mountedNode = ctx.self.findNode(ctx.node.id);
    const wrap = document.createElement('div');
    ctx.panel.appendChild(wrap);
    const propsView = (mountedNode?.props || {}) as CheckoutFormProps;
    const currentList = normalizeCheckoutFields(propsView.fields);
    const byKey = new Map<string, CheckoutCatalogEntry>();
    CHECKOUT_FIELD_CATALOG.forEach(entry => { byKey.set(entry.key, entry); });
    const stateHolder = ctx.self as unknown as { _checkoutEditingKey?: string };

    function active(): boolean {
        return wrap.isConnected && ctx.self.doc === mountedDocument &&
            ctx.self.findNode(ctx.node.id) === mountedNode &&
            ctx.self.selectedId === ctx.node.id && !mountedNode?.locked;
    }

    function applyChange(mutator: (next: CheckoutFieldItem[]) => void): void {
        if (!active() || !mountedNode) return;
        const nextProps = clone(mountedNode.props || {}) as CheckoutFormProps;
        const working = normalizeCheckoutFields(nextProps.fields);
        mutator(working);
        nextProps.fields = normalizeCheckoutFields(working);
        if (JSON.stringify(nextProps.fields) === JSON.stringify(propsView.fields)) return;
        commit({ ...ctx, node: mountedNode }, 'props', nextProps);
        ctx.self.syncInspector();
    }

    currentList.forEach((item, index) => {
        const meta = byKey.get(item.key)!;
        const group = document.createElement('details');
        group.className = 'wb-form-field';
        group.open = stateHolder._checkoutEditingKey ? stateHolder._checkoutEditingKey === item.key : index === 0;
        const summary = document.createElement('summary');
        const groupTag = checkoutGroupLabel(meta.group);
        const metaLabel = wbText(meta.labelKey, meta.label);
        summary.textContent = (index + 1) + '. ' + (item.label || metaLabel) + ' · ' + groupTag + (meta.mandatory ? wbText('wbIns301', '（必填）') : '');
        group.appendChild(summary);
        group.addEventListener('toggle', () => {
            if (active() && group.open) stateHolder._checkoutEditingKey = item.key;
        });

        const panel = document.createElement('div');
        panel.className = 'wb-form-field-body';
        group.appendChild(panel);

        // 自定义标签
        const labelRow = document.createElement('label');
        labelRow.className = 'wb-field';
        const labelCap = document.createElement('span');
        labelCap.textContent = wbText('wbIns302', '显示标签');
        const labelInput = document.createElement('input');
        labelInput.className = 'form-input form-input--sm';
        labelInput.type = 'text';
        labelInput.maxLength = 60;
        labelInput.placeholder = metaLabel;
        labelInput.value = item.label || '';
        labelInput.disabled = !!mountedNode?.locked;
        labelInput.setAttribute('aria-label', wbFormat(wbText('wbIns303', '{label}显示标签'), { label: metaLabel }));
        labelInput.addEventListener('change', () => {
            if (!labelInput.isConnected || !active()) return;
            applyChange(next => {
                const target = next.find(f => f.key === item.key);
                if (target) target.label = labelInput.value.trim();
            });
        });
        labelRow.append(labelCap, labelInput);
        panel.appendChild(labelRow);

        // 占位提示
        const phRow = document.createElement('label');
        phRow.className = 'wb-field';
        const phCap = document.createElement('span');
        phCap.textContent = wbText('wbIns254', '占位提示');
        const phInput = document.createElement('input');
        phInput.className = 'form-input form-input--sm';
        phInput.type = 'text';
        phInput.maxLength = 120;
        phInput.placeholder = wbText('wbIns304', '选填提示文字');
        phInput.value = item.placeholder || '';
        phInput.disabled = !!mountedNode?.locked;
        phInput.setAttribute('aria-label', wbFormat(wbText('wbIns305', '{label}占位提示'), { label: metaLabel }));
        phInput.addEventListener('change', () => {
            if (!phInput.isConnected || !active()) return;
            applyChange(next => {
                const target = next.find(f => f.key === item.key);
                if (target) target.placeholder = phInput.value.trim();
            });
        });
        phRow.append(phCap, phInput);
        panel.appendChild(phRow);

        // 必填开关（契约必填字段不可关闭）
        const reqRow = document.createElement('label');
        reqRow.className = 'wb-field wb-check-field';
        reqRow.textContent = meta.mandatory ? wbText('wbIns306', '必填（订单契约强制）') : wbText('wbIns307', '设为必填');
        const reqCheck = document.createElement('input');
        reqCheck.type = 'checkbox';
        reqCheck.checked = meta.mandatory || !!item.required;
        reqCheck.disabled = meta.mandatory || !!mountedNode?.locked;
        reqCheck.setAttribute('aria-label', wbFormat(wbText('wbIns308', '{label}必填'), { label: metaLabel }));
        reqCheck.addEventListener('change', () => {
            if (!reqCheck.isConnected || !active() || meta.mandatory) return;
            applyChange(next => {
                const target = next.find(f => f.key === item.key);
                if (target) target.required = reqCheck.checked;
            });
        });
        reqRow.appendChild(reqCheck);
        panel.appendChild(reqRow);

        const tools = document.createElement('div');
        tools.className = 'wb-structured-actions';
        action(tools, wbText('wbIns273', '上移'), () => {
            if (!active()) return;
            stateHolder._checkoutEditingKey = item.key;
            applyChange(next => {
                const idx = next.findIndex(f => f.key === item.key);
                if (idx > 0) next.splice(idx - 1, 0, next.splice(idx, 1)[0]);
            });
        }, index === 0 || !!mountedNode?.locked);
        action(tools, wbText('wbIns274', '下移'), () => {
            if (!active()) return;
            stateHolder._checkoutEditingKey = item.key;
            applyChange(next => {
                const idx = next.findIndex(f => f.key === item.key);
                if (idx >= 0 && idx < next.length - 1) next.splice(idx + 1, 0, next.splice(idx, 1)[0]);
            });
        }, index === currentList.length - 1 || !!mountedNode?.locked);
        const rmBtn = action(tools, wbText('wbIns309', '停用字段'), () => {
            if (!active() || meta.mandatory) return;
            applyChange(next => {
                const idx = next.findIndex(f => f.key === item.key);
                if (idx >= 0) next.splice(idx, 1);
            });
        }, meta.mandatory || !!mountedNode?.locked);
        if (meta.mandatory) rmBtn.title = wbText('wbIns310', '该字段为结算必填项，不能移除');
        panel.appendChild(tools);
        wrap.appendChild(group);
    });

    const activeKeys = new Set(currentList.map(f => f.key));
    const available = CHECKOUT_FIELD_CATALOG.filter(entry => !activeKeys.has(entry.key));
    if (available.length > 0) {
        const addBar = document.createElement('div');
        addBar.className = 'wb-structured-actions';
        available.forEach(entry => {
            action(addBar, '+ ' + wbText(entry.labelKey, entry.label), () => {
                if (!active()) return;
                stateHolder._checkoutEditingKey = entry.key;
                applyChange(next => { next.push({ key: entry.key }); });
            }, !!mountedNode?.locked);
        });
        wrap.appendChild(addBar);
    }

    if (!propsView.collectBilling && currentList.some(f => byKey.get(f.key)?.group === 'billing')) {
        const billingHint = document.createElement('p');
        billingHint.className = 'wb-hint';
        billingHint.textContent = wbText('wbIns311', '账单地址组字段将在勾选「收集账单地址」后展示在前台。');
        wrap.appendChild(billingHint);
    }
}
