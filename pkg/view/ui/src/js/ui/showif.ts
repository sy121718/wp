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
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = (global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime);
    global.WBUI = WBUI;

    // 可禁用控件：input / select / textarea / button / fieldset 天然带 disabled。
    type Disableable = HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement |
        HTMLButtonElement | HTMLFieldSetElement;

    // 条件字段的一份值快照；box 用于沿来源链继续向上求值。
    interface ShowIfField {
        value: string;
        box: HTMLElement | null;
    }

    // 已初始化的表单：标记挂在元素上，避免重扫时叠出第二套监听。
    interface ShowIfForm extends HTMLFormElement {
        /** 是否已登记 input / change 监听。 */
        __showifBound?: boolean;
        /** 去重用的键（同一张表单只增强一次）。 */
        __showifKey?: string;
    }

    function isDisableable(el: Element): el is Disableable {
        return el instanceof HTMLInputElement || el instanceof HTMLSelectElement ||
            el instanceof HTMLTextAreaElement || el instanceof HTMLButtonElement ||
            el instanceof HTMLFieldSetElement;
    }

    function setDisabled(box: Element, disabled: boolean) {
        WBUI.each(WBUI.$$('input, select, textarea, button', box), function (input) {
            if (!isDisableable(input)) { return; }
            if (disabled) {
                if (!input.hasAttribute('data-showif-lock')) {
                    input.setAttribute('data-showif-lock', input.disabled ? '1' : '0');
                }
                input.disabled = true;
            } else if (input.hasAttribute('data-showif-lock')) {
                input.disabled = input.getAttribute('data-showif-lock') === '1';
                input.removeAttribute('data-showif-lock');
            }
        });
    }

    /** 读取表单控件的名字、当前值与禁用态；不是表单控件时返回 null。 */
    function controlOf(el: Element): { name: string; type: string; value: string; checked: boolean; disabled: boolean } | null {
        if (el instanceof HTMLInputElement) {
            return { name: el.name, type: el.type, value: el.value, checked: el.checked, disabled: el.disabled };
        }
        if (el instanceof HTMLSelectElement || el instanceof HTMLTextAreaElement || el instanceof HTMLButtonElement) {
            return { name: el.name, type: el.type, value: el.value || '', checked: false, disabled: el.disabled };
        }
        return null;
    }

    function evaluate(form: HTMLFormElement) {
        // 保留前一轮因条件收起的输入值；控件本来就不可用时，不能作为条件来源。
        var fields = new Map<string, ShowIfField>();
        WBUI.each(Array.from(form.elements), function (el) {
            var control = controlOf(el);
            if (!control) { return; }
            var key = control.name || el.getAttribute('data-show-if-key') || '';
            if (!key) { return; }
            // 禁用控件不能作为条件来源（锁标记是 showif 自己临时禁用的，仍要参与）。
            // 判据对所有控件类型一致：曾经只对 input 判，select/textarea 会被误收。
            if (control.disabled && el.getAttribute('data-showif-lock') !== '0') { return; }
            var field = fields.get(key);
            if (!field) {
                field = { value: '', box: el.closest<HTMLElement>('[data-show-if-field]') };
                fields.set(key, field);
            }
            if ((control.type !== 'radio' && control.type !== 'checkbox') || control.checked) {
                field.value = control.value;
            }
        });
        // 每个条件沿自己的来源链求值，不读取刚更新的 hidden/disabled，和字段顺序无关。
        function enabled(start: Element): boolean {
            var box: Element | null = start;
            for (var depth = 0; box; depth++) {
                var source = fields.get(box.getAttribute('data-show-if-field') || '');
                if (!source || depth >= fields.size || !valueMatches(source.value, box.getAttribute('data-show-if-value') || '')) { return false; }
                box = source.box;
            }
            return true;
        }
        WBUI.each(WBUI.$$('[data-show-if-field]', form), function (box) {
            var hit = enabled(box);
            box.hidden = !hit;
            setDisabled(box, !hit);
        });
    }

    /* 期望值支持逗号分隔的**多值匹配**（`data-show-if-value="a,b"`）：一个控件常常同时
       决定好几组参数（例如「多关键词排名」与「竞品对比」都用到同一个 URL 输入框）。
       空期望值仍然只匹配空值（未选 / 未填），不做「空即全部」的特殊放宽。 */
    function valueMatches(actual: string, expected: string): boolean {
        if (expected.indexOf(',') < 0) { return actual === expected; }
        var want = expected.split(',');
        for (var i = 0; i < want.length; i++) {
            if (actual === want[i].trim()) { return true; }
        }
        return false;
    }

    function enhance(form: ShowIfForm) {
        if (form.__showifBound) { return evaluate(form); }
        form.__showifBound = true;
        form.addEventListener('input', function () { evaluate(form); });
        form.addEventListener('change', function () { evaluate(form); });
        evaluate(form);
    }

    WBUI.register(function (scope) {
        // 用 Map 按表单元素去重；键只用于兼容旧实现的稳定标识。
        var forms = new Map<string, ShowIfForm>();
        WBUI.each(WBUI.$$('[data-show-if-field]', scope || document), function (box) {
            var form = box.closest<ShowIfForm>('form');
            if (form) {
                if (!form.__showifKey) { form.__showifKey = 'f' + Math.random().toString(36).slice(2); }
                forms.set(form.__showifKey, form);
            }
        });
        forms.forEach(function (form) { enhance(form); });
    });
})(window as WBUIGlobalHost);
