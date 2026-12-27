import { mailText } from '../ui/mail-canvas.js';
// template/attrs.js — 右侧属性栏：可视化控件 + 动态字段一键绑定。

import {
    BLOCK_SPEC, DYNAMIC_FIELDS,
    type TemplateNode
} from './state.js';

export interface AttrRenderOptions {
    document?: Document;
    onText?(key: string, value: string): void;
    onAttr?(key: string, attr: string, value: string): void;
}

export function setSegmentActive(button: HTMLElement | null, active: boolean): void {
    button?.classList.toggle('is-active', active);
    button?.setAttribute('aria-pressed', String(active));
}

var ATTR_LABEL: Record<string, string> = {
    'background-color': mailText('mcBackground', '背景色'),
    'padding': mailText('mcPadding', '内边距'),
    'width': mailText('mcWidth', '宽度'),
    'color': mailText('mcTextColor', '文字颜色'),
    'font-size': mailText('mcFontSize', '字号'),
    'line-height': mailText('mcLineHeight', '行高'),
    'text-align': mailText('mcAlignment', '对齐方式'),
    'src': mailText('mcImageURL', '图片地址'),
    'alt': mailText('mcImageAlt', '图片说明（Alt）'),
    'href': mailText('mcLinkURL', '跳转链接'),
    'height': mailText('mcSpacerHeight', '留白高度（px）'),
    'product_id': mailText('mcProductID', '商品 ID')
};

var ATTR_PLACEHOLDER: Record<string, string> = {
    'background-color': '#ffffff',
    'padding': '16px',
    'width': '100%',
    'color': '#1f2937',
    'font-size': '15px',
    'line-height': '1.7',
    'src': 'https://…',
    'alt': mailText('mcAltHelp', '图片加载失败时显示的文字'),
    'href': mailText('mcLinkHelp', 'https://… 或点击下方绑定动态链接'),
    'height': '24',
    'product_id': mailText('mcProductHelp', '填写商品 ID，发信时自动渲染商品卡片')
};

export function attrFields(node: TemplateNode): { attrs: string[]; hasText: boolean } {
    var spec = BLOCK_SPEC[node.type] || { attrs: [], hasText: false };
    return { attrs: spec.attrs || [], hasText: !!spec.hasText };
}

/** insertAtCursor 在输入框/文本域光标处插入文本并触发同步。 */
export function insertAtCursor(el: HTMLInputElement | HTMLTextAreaElement, snippet: string, onChange: (val: string) => void): void {
    var start = el.selectionStart != null ? el.selectionStart : el.value.length;
    var end = el.selectionEnd != null ? el.selectionEnd : el.value.length;
    el.value = el.value.slice(0, start) + snippet + el.value.slice(end);
    var nextPos = start + snippet.length;
    try { el.setSelectionRange(nextPos, nextPos); } catch (e) { /* ignore */ }
    el.focus();
    onChange(el.value);
}

/** renderAttrs 生成当前选中块的可视化属性面板（无冗余 key 暴露，附带动态字段点选条）。 */
export function renderAttrs(node: TemplateNode | null, opts?: AttrRenderOptions): DocumentFragment {
    var o: AttrRenderOptions = opts || {};
    var doc = o.document || document;
    var frag = doc.createDocumentFragment();
    if (!node) { return frag; }

    var spec = BLOCK_SPEC[node.type] || { label: node.type, attrs: [], hasText: false };

    if (spec.hasText) {
        var textWrap = doc.createElement('div');
        textWrap.className = 'tpl-attr-field';
        var tLabel = doc.createElement('span');
        tLabel.className = 'tpl-attr-label';
        tLabel.textContent = node.type === 'button' ? mailText('mcButtonText', '按钮文案') : (node.type === 'raw' ? mailText('mcCustomHTML', '自定义 HTML 片段') : mailText('mcTextContent', '文本内容'));
        textWrap.appendChild(tLabel);

        var inputEl: HTMLInputElement | HTMLTextAreaElement;
        if (node.type === 'button') {
            inputEl = doc.createElement('input');
            inputEl.type = 'text';
            inputEl.className = 'form-input';
        } else {
            inputEl = doc.createElement('textarea');
            inputEl.rows = 5;
            inputEl.className = 'form-textarea';
        }
        inputEl.value = node.text || '';
        inputEl.placeholder = node.type === 'raw' ? mailText('mcRawHTML', '原样输出的 HTML 片段') : mailText('mcFieldHelp', '输入文字，点击下方胶囊直接插入动态字段');
        inputEl.addEventListener('input', function () {
            if (o.onText) { o.onText(node.key, inputEl.value); }
        });
        textWrap.appendChild(inputEl);

        if (node.type !== 'raw') {
            textWrap.appendChild(buildDynamicFieldBar(doc, false, function (token) {
                insertAtCursor(inputEl, token, function (val) {
                    if (o.onText) { o.onText(node.key, val); }
                });
            }));
        }
        frag.appendChild(textWrap);
    }

    (spec.attrs || []).forEach(function (attr) {
        frag.appendChild(buildAttrControl(doc, node, attr, o));
    });

    if (!spec.hasText && !(spec.attrs || []).length) {
        var note = doc.createElement('p');
        note.className = 'tpl-attr-hint';
        note.textContent = mailText('mcNoSettings', '这个组件没有额外需要配置的属性。');
        frag.appendChild(note);
    }
    return frag;
}

function buildDynamicFieldBar(doc: Document, urlOnly: boolean, onPick: (token: string) => void): HTMLElement {
    var box = doc.createElement('div');
    box.className = 'tpl-vars-box';
    var title = doc.createElement('div');
    title.className = 'tpl-vars-title';
    title.textContent = urlOnly ? mailText('mcLinkQuick', '快捷绑定动态链接') : mailText('mcInsertField', '点击插入动态字段（自动同步变量）');
    box.appendChild(title);

    var chips = doc.createElement('div');
    chips.className = 'tpl-vars-chips';
    DYNAMIC_FIELDS.filter(function (f) { return urlOnly ? !!f.isUrl : true; }).forEach(function (f) {
        var b = doc.createElement('button');
        b.type = 'button';
        b.className = 'tpl-var-chip';
        b.textContent = '+ ' + f.label;
        b.title = mailText('mcInsertToken', '插入 {token}', { token: '{{.' + f.key + '}}' });
        b.addEventListener('click', function () { onPick('{{.' + f.key + '}}'); });
        chips.appendChild(b);
    });
    box.appendChild(chips);
    return box;
}

function buildAttrControl(doc: Document, node: TemplateNode, attr: string, o: AttrRenderOptions): HTMLElement {
    var wrap = doc.createElement('div');
    wrap.className = 'tpl-attr-field';

    var lbl = doc.createElement('span');
    lbl.className = 'tpl-attr-label';
    lbl.textContent = ATTR_LABEL[attr] || attr;
    wrap.appendChild(lbl);

    var val = node.attrs[attr] || '';
    var emit = function (v: string): void {
        if (o.onAttr) { o.onAttr(node.key, attr, v); }
    };

    if (attr === 'text-align') {
        var seg = doc.createElement('div');
        seg.className = 'wb-seg';
        seg.dataset.wbSeg = '1';
        seg.setAttribute('role', 'group');
        seg.setAttribute('aria-label', ATTR_LABEL[attr]);
        [{ v: 'left', t: mailText('mcAlignLeft', '左对齐') }, { v: 'center', t: mailText('mcAlignCenter', '居中') }, { v: 'right', t: mailText('mcAlignRight', '右对齐') }].forEach(function (it) {
            var b = doc.createElement('button');
            b.type = 'button';
            b.className = 'wb-seg-item wb-seg-btn';
            b.textContent = it.t;
            setSegmentActive(b, (val || 'left') === it.v);
            b.addEventListener('click', function () {
                seg.querySelectorAll('button').forEach(x => setSegmentActive(x, x === b));
                emit(it.v);
            });
            seg.appendChild(b);
        });
        wrap.appendChild(seg);
        return wrap;
    }

    if (attr === 'color' || attr === 'background-color') {
        var row = doc.createElement('div');
        row.className = 'tpl-color-row';
        var picker = doc.createElement('input');
        picker.type = 'color';
        picker.className = 'tpl-color-picker';
        picker.value = /^#[0-9a-fA-F]{6}$/.test(val) ? val : (attr === 'background-color' ? '#ffffff' : '#1f2937');
        var txt = doc.createElement('input');
        txt.type = 'text';
        txt.className = 'form-input';
        txt.value = val;
        txt.placeholder = ATTR_PLACEHOLDER[attr] || '#ffffff';
        picker.addEventListener('input', function () {
            txt.value = picker.value;
            emit(picker.value);
        });
        txt.addEventListener('input', function () {
            if (/^#[0-9a-fA-F]{6}$/.test(txt.value.trim())) { picker.value = txt.value.trim(); }
            emit(txt.value);
        });
        row.appendChild(picker);
        row.appendChild(txt);
        wrap.appendChild(row);
        return wrap;
    }

    var inp = doc.createElement('input');
    inp.type = attr === 'height' ? 'number' : 'text';
    inp.className = 'form-input';
    inp.value = val;
    inp.placeholder = ATTR_PLACEHOLDER[attr] || '';
    inp.addEventListener('input', function () { emit(inp.value); });
    wrap.appendChild(inp);

    if (attr === 'href') {
        wrap.appendChild(buildDynamicFieldBar(doc, true, function (token) {
            inp.value = token;
            emit(token);
        }));
    }
    return wrap;
}
