// editor/methods/controls/color.js — 颜色控件（从 methods/inspector.js 提取）。

import { wbColorPicker } from '../../core.js';
import { wbText, wbFormat } from '../../i18n.js';
import type { ColorPickerOptions } from '../../core.ts';
import { commit, get } from './base.js';
import { requestCanvas } from '../../bridge-channel.js';
import type { ControlContext } from './base.ts';
import type { ComponentNode, Control } from '../../contracts.ts';

// cssPropOf 由字段路径推断要读取的计算样式属性。
//
// 只做提示用，认不出来就返回空（不猜、不报错）。
function cssPropOf(path: string | null | undefined): string {
    var key = String(path || '').split('.').pop();
    key = (key || '').toLowerCase();
    if (key.indexOf('background') === 0 || key === 'bg' || key === 'bgcolor') return 'bg';
    if (key.indexOf('border') === 0) return 'border-color';
    if (key === 'color' || key === 'textcolor' || key === 'fill' || key === 'stroke') return 'color';
    return '';
}

// effectiveColorOf 读画布上该节点**当前真实生效**的颜色。
//
// 为什么读计算样式而不是在面板里推「这个字段对应哪个令牌」：
// getComputedStyle 拿到的是已经算完的最终值 —— 主题、页面级覆盖、组件自身 CSS 全都算进去了，
// 而令牌映射表既不完备（各组件字段名不同）也会随主题结构变化而失真。
// 背景色要沿祖先上溯到第一个不透明的元素，否则组件外层没有底色时只会显示 transparent。
function effectiveColorOf(node: ComponentNode | null | undefined, path: string): Promise<string> {
    if (!node || !node.id) return Promise.resolve('');
    return requestCanvas<string>('computed-color', { id: node.id, path: path })
        .then(function (c) { return typeof c === 'string' ? c : ''; })
        .catch(function () { return ''; });
}

// colorControl 颜色控件：色板 + 文本（支持 var(--token)）。
//
// 属性为空 = 继承：此时把画布上当前生效的颜色显示出来（含"继承"小字提示），
// 只作展示不写模型 —— 用户改一下才落到组件属性上。
// 否则从组件面板拖出来的组件颜色字段是空框，看起来像"没应用主题"。
export function colorControl(ctx: ControlContext, label: string, path: string, ctl: Control): void {
    var raw = get(ctx, path);
    var empty = raw == null || String(raw).trim() === '';
    var render = function (inherited: string) {
        var wrap = document.createElement('div');
        wrap.className = 'wb-field' + (empty ? ' is-inherited' : ' is-modified');
        wrap.dataset.valueState = empty ? 'inherited' : 'override';
        var head = document.createElement('div');
        head.className = 'wb-field-head';
        var caption = document.createElement('label'); caption.textContent = label; head.appendChild(caption);
        if (!empty) {
            var resetBtn = document.createElement('button');
            resetBtn.type = 'button';
            resetBtn.className = 'wb-reset-dot is-dirty';
            resetBtn.setAttribute('data-color-reset', '');
            resetBtn.setAttribute('aria-label', wbText('wbCtlReset', '复位为继承'));
            resetBtn.title = wbText('wbCtlReset', '复位为继承');
            resetBtn.addEventListener('click', function () {
                if (ctx.self.selectedId !== ctx.node.id) return;
                commit(ctx, path, '');
                if (ctx.self.syncInspector) ctx.self.syncInspector();
            });
            head.appendChild(resetBtn);
        }
        wrap.appendChild(head);
        // 拖动仅预览（不污染撤销栈）；松手/回车/失焦 final=true 时产生唯一一条历史记录。
        var ownerId = ctx.node.id;
        var options: ColorPickerOptions = {
            value: empty ? '' : String(raw),
            onInput: function (v, final) {
                if (!final) return;
                if (!wrap.isConnected || ctx.self.selectedId !== ownerId) return;
                commit(ctx, path, v);
                var nowEmpty = v == null || String(v).trim() === '';
                wrap.dataset.valueState = nowEmpty ? 'inherited' : 'override';
                wrap.classList.toggle('is-inherited', nowEmpty);
                wrap.classList.toggle('is-modified', !nowEmpty);
            }
        };
        // 继承提示只在有继承色时出现；exactOptionalPropertyTypes 下不写 undefined。
        if (inherited) { options.placeholder = wbFormat(wbText('wbCtl007', '继承 {value}'), {value: inherited}); options.preview = inherited; }
        var picker = wbColorPicker(options);
        wrap.appendChild(picker);
        if (inherited) {
            var hint = document.createElement('div'); hint.className = 'wb-field-hint';
            hint.textContent = wbFormat(wbText('wbCtl008', '当前继承自主题/页面：{value}（改动后只影响本组件）'), {value: inherited});
            wrap.appendChild(hint);
        }
        ctx.panel.appendChild(wrap);
    };
    if (!empty) { render(''); return; }
    // 继承色来自画布计算样式（sandbox 后经桥脚本查询）；回来时面板若已换新就不追加。
    var panel = ctx.panel;
    effectiveColorOf(ctx.node, path).then(function (inherited) {
        if (!panel.isConnected) return;
        render(inherited);
    }).catch(function () { if (panel.isConnected) render(''); });
}
