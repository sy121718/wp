/* ui/showif.js — 表单字段条件显示（core.form 的 data-show-if 声明）。
 *
 * 模板把条件写成字段容器的 data-show-if-field / data-show-if-value；
 * 本控件对每张表单登记一次 input/change 监听，按声明求值：
 *   · 命中（字段值 === 期望值）→ 移除 hidden，恢复参与提交；
 *   · 未命中 → 加 hidden 并给容器内全部输入挂 disabled，
 *     隐藏字段不提交（HTML 规范：disabled 输入不进表单编码）。
 * 不监听 htmx 事件、不读业务端点：扫描走 WBUI.register（index.js 的
 * MutationObserver 会把交换进来的新表单再次交给这里）。
 */
(function (global) {
    'use strict';

    var WBUI = global.WBUI || (global.WBUI = {});
    global.WBUI = WBUI;

    function setDisabled(box, disabled) {
        WBUI.each(WBUI.$$('input, select, textarea, button', box), function (input) {
            if (disabled) {
                if (!input.hasAttribute('data-showif-lock')) { input.setAttribute('data-showif-lock', input.disabled ? '1' : '0'); }
                input.disabled = true;
            } else if (input.hasAttribute('data-showif-lock')) {
                input.disabled = input.getAttribute('data-showif-lock') === '1';
                input.removeAttribute('data-showif-lock');
            }
        });
    }

    function evaluate(form) {
        // 字段名 → 当前值：以表单编码视角取值（checkbox 取 checked，radio/select 取选中项）。
        var values = {};
        WBUI.each(form.elements, function (el) {
            if (!el.name) { return; }
            if (el.type === 'checkbox') { values[el.name] = el.checked ? (el.value || 'on') : ''; return; }
            if (el.type === 'radio' && !el.checked) { return; }
            values[el.name] = el.value;
        });
        WBUI.each(WBUI.$$('[data-show-if-field]', form), function (box) {
            var field = box.getAttribute('data-show-if-field');
            var want = box.getAttribute('data-show-if-value') || '';
            var hit = (values[field] || '') === want;
            box.hidden = !hit;
            setDisabled(box, !hit);
        });
    }

    function enhance(form) {
        if (form.__showifBound) { return evaluate(form); }
        form.__showifBound = true;
        form.addEventListener('input', function () { evaluate(form); });
        form.addEventListener('change', function () { evaluate(form); });
        evaluate(form);
    }

    WBUI.register(function (scope) {
        var forms = {};
        WBUI.each(WBUI.$$('[data-show-if-field]', scope || document), function (box) {
            var form = box.closest('form');
            if (form) { forms[form.__showifKey || (form.__showifKey = 'f' + Math.random().toString(36).slice(2))] = form; }
        });
        WBUI.each(Object.keys(forms), function (key) { enhance(forms[key]); });
    });
})(window);
