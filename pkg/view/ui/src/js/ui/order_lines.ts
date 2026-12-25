/* ui/order_lines.js — 代客建单的动态明细行：克隆模板行、删除行、保底保留一行。
 *
 * 只为交互存在：变体选项全部由 Jet 渲染进 <template data-order-line-template>，
 * 这里不拼 option、不算金额、不做校验（金额与校验都在后端）。
 * 每行必须同时提交 variantId 与 quantity：删行 = 整行移出 DOM，
 * 不能给行内控件加 disabled（否则两列数组错位，数量会跑到别的商品上）。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = global.WBUI as WBUIRuntime | undefined;
    if (!WBUI) { return; }

    function lineEls(root: HTMLElement): HTMLElement[] {
        return Array.prototype.slice.call(WBUI!.$$('[data-order-line]', root)) as HTMLElement[];
    }

    function syncLines(root: HTMLElement): void {
        var rows = lineEls(root);
        rows.forEach(function (row, idx) {
            row.setAttribute('data-order-line-pos', String(idx));
            var badge = row.querySelector<HTMLElement>('[data-order-line-index]');
            if (badge) { badge.textContent = String(idx + 1); }
            var up = row.querySelector<HTMLButtonElement>('[data-order-line-move="up"]');
            var down = row.querySelector<HTMLButtonElement>('[data-order-line-move="down"]');
            if (up) { up.disabled = idx === 0; }
            if (down) { down.disabled = idx === rows.length - 1; }
        });
    }

    function notifyChange(root: HTMLElement): void {
        syncLines(root);
        root.dispatchEvent(new Event('change', { bubbles: true }));
    }

    function resetLine(row: HTMLElement): void {
        var inputs = row.querySelectorAll<HTMLInputElement>('input');
        for (var i = 0; i < inputs.length; i++) {
            inputs[i].value = '';
            inputs[i].dispatchEvent(new Event('input', { bubbles: true }));
        }
        var select = row.querySelector<HTMLSelectElement>('select');
        if (select) {
            select.selectedIndex = 0;
            select.dispatchEvent(new Event('change', { bubbles: true }));
        }
    }

    var cloneSeq = 0;

    function uniquifyRowIDs(fragment: DocumentFragment): void {
        var nodes = Array.prototype.slice.call(fragment.querySelectorAll('[id]')) as HTMLElement[];
        if (!nodes.length) { return; }
        var map: Record<string, string> = {};
        var suffix = '-r' + (++cloneSeq);
        nodes.forEach(function (el) {
            var oldId = el.id;
            if (!oldId) { return; }
            var nextId = oldId + suffix;
            while (document.getElementById(nextId)) {
                nextId = oldId + '-r' + (++cloneSeq);
            }
            map[oldId] = nextId;
            el.id = nextId;
        });
        fragment.querySelectorAll('label[for]').forEach(function (lbl) {
            var oldFor = lbl.getAttribute('for');
            if (oldFor && map[oldFor]) { lbl.setAttribute('for', map[oldFor]); }
        });
        ['aria-describedby', 'aria-labelledby', 'aria-controls'].forEach(function (attr) {
            fragment.querySelectorAll('[' + attr + ']').forEach(function (el) {
                var val = el.getAttribute(attr);
                if (!val) { return; }
                var next = val.trim().split(/\s+/).map(function (tok) { return map[tok] || tok; }).join(' ');
                el.setAttribute(attr, next);
            });
        });
    }

    function addLine(root: HTMLElement): void {
        var tpl = document.querySelector<HTMLTemplateElement>('[data-order-line-template]');
        if (!tpl || !tpl.content) { return; }
        var frag = tpl.content.cloneNode(true) as DocumentFragment;
        uniquifyRowIDs(frag);
        root.appendChild(frag);
        // 新行里的 <select> 需要 select.js 重新接管（自绘控件）。
        WBUI!.scan(root);
        notifyChange(root);
    }

    WBUI.register(function (scope) {
        WBUI!.$$('[data-order-lines]', scope).forEach(function (node) {
            var root = node as HTMLElement;
            if (!WBUI!.markOnce(root, 'OrderLines')) { return; }
            syncLines(root);
            var host = (root.closest('form') || root) as HTMLElement;
            host.addEventListener('click', function (e) {
                var target = e.target as HTMLElement | null;
                if (!target) { return; }
                if (target.closest('[data-order-line-add]')) {
                    e.preventDefault();
                    addLine(root);
                    return;
                }
                var mv = target.closest<HTMLButtonElement>('[data-order-line-move]');
                if (mv && !mv.disabled) {
                    e.preventDefault();
                    var moveRow = mv.closest('[data-order-line]') as HTMLElement | null;
                    if (!moveRow || moveRow.parentElement !== root) { return; }
                    var dir = mv.getAttribute('data-order-line-move');
                    if (dir === 'up' && moveRow.previousElementSibling) {
                        root.insertBefore(moveRow, moveRow.previousElementSibling);
                        notifyChange(root);
                        mv.focus();
                    } else if (dir === 'down' && moveRow.nextElementSibling) {
                        root.insertBefore(moveRow.nextElementSibling, moveRow);
                        notifyChange(root);
                        mv.focus();
                    }
                    return;
                }
                var rm = target.closest('[data-order-line-remove]');
                if (!rm) { return; }
                e.preventDefault();
                var row = rm.closest('[data-order-line]') as HTMLElement | null;
                if (!row) { return; }
                // 清除将要删除行的字段错误关联，避免错误摘要残留失效跳转。
                row.querySelectorAll<HTMLElement>('input, select, textarea').forEach(function (ctl) {
                    ctl.dispatchEvent(new Event('input', { bubbles: true }));
                });
                // 至少留一行：全删光后提交只会换来一条「明细为空」的参数错误。
                if (lineEls(root).length <= 1) {
                    resetLine(row);
                    notifyChange(root);
                    return;
                }
                row.remove();
                notifyChange(root);
            });
        });
    });
})(window as WBUIGlobalHost);
