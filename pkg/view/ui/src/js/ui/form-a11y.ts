/* ui/form-a11y.ts — 表单字段无障碍增强：
 *  · 为同字段的提示 / 错误区补唯一 id，并绑定控件 aria-describedby；
 *  · 把字段错误状态同步成 aria-invalid；
 *  · 局部刷新换入的新字段同样生效（MutationObserver + 控件就绪事件）。
 */
(function () {
    'use strict';
    var seq = 0;

    function controlsOf(field: Element): HTMLInputElement[] {
        var list: HTMLInputElement[] = [];
        var label = field.querySelector('label[for]');
        if (label) {
            var id = label.getAttribute('for');
            if (id) {
                var byId = field.querySelector('#' + (window.CSS && typeof window.CSS.escape === 'function' ? window.CSS.escape(id) : id));
                if (byId && byId.matches('input, select, textarea')) list.push(byId as HTMLInputElement);
            }
        }
        if (!list.length) {
            var ctl = field.querySelector('input:not([type="hidden"]), select, textarea');
            if (ctl) list.push(ctl as HTMLInputElement);
        }
        return list;
    }

    function apply(root: ParentNode): void {
        var fields = root.querySelectorAll ? root.querySelectorAll('.form-field') : [];
        Array.prototype.forEach.call(fields, function (field: Element) {
            var hints = field.querySelectorAll('.hint, [data-field-hint]');
            var errors = field.querySelectorAll('.form-error, [data-field-error]');
            var ids: string[] = [];
            Array.prototype.forEach.call(hints, function (h: Element) {
                if (!h.id) h.id = 'field-hint-' + (++seq);
                ids.push(h.id);
            });
            Array.prototype.forEach.call(errors, function (e: Element) {
                if (!e.id) e.id = 'field-error-' + (++seq);
                ids.push(e.id);
            });
            if (!ids.length) return;
            var invalid = false;
            Array.prototype.forEach.call(errors, function (e: Element) {
                if (!e.hasAttribute('hidden')) invalid = true;
            });
            controlsOf(field).forEach(function (ctl) {
                var cur = (ctl.getAttribute('aria-describedby') || '').split(/\s+/).filter(Boolean);
                ids.forEach(function (id) { if (cur.indexOf(id) < 0) cur.push(id); });
                if (cur.length) ctl.setAttribute('aria-describedby', cur.join(' '));
                if (invalid) ctl.setAttribute('aria-invalid', 'true');
            });
        });
    }

    function boot() {
        apply(document);
        document.addEventListener('wb:content-ready', function (ev) {
            var el = (ev as CustomEvent<{ el?: Element }>).detail && (ev as CustomEvent<{ el?: Element }>).detail!.el;
            apply(el && el.isConnected ? el : document);
        });
        document.addEventListener('wbui:drawer-open', function (ev) {
            var detail = (ev as CustomEvent<{ body?: Element }>).detail;
            apply(detail && detail.body ? detail.body : document);
        });
        if (typeof MutationObserver !== 'undefined') {
            var mo = new MutationObserver(function (mutations) {
                for (var i = 0; i < mutations.length; i++) {
                    var added = mutations[i].addedNodes;
                    for (var j = 0; j < added.length; j++) {
                        var n = added[j];
                        if (n.nodeType === 1) apply(n as Element);
                    }
                }
            });
            mo.observe(document.documentElement, { childList: true, subtree: true });
        }
    }

    if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', boot);
    else boot();
})();
