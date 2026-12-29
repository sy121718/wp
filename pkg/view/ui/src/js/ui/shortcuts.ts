/* ui/shortcuts.ts — 后台声明式快捷键：
 *  · data-shortcut="ctrl+s"：Cmd/Ctrl+S 触发该元素（缺省提交当前表单的保存按钮）；
 *  · data-shortcut="/"：/ 聚焦搜索框（页面声明的 data-shortcut="/" 或首个可见搜索框）；
 *  · data-shortcut="?"：? 打开快捷键帮助弹窗；Esc 关闭。
 */
(function () {
    'use strict';

    function isTyping(target: EventTarget | null): boolean {
        var el = target as HTMLElement | null;
        if (!el || !el.tagName) return false;
        if (el.isContentEditable) return true;
        return /^(INPUT|TEXTAREA|SELECT)$/.test(el.tagName);
    }

    function visible(el: Element | null): el is HTMLElement {
        return !!el && (el as HTMLElement).getClientRects().length > 0 && !el.closest('[hidden], [inert]');
    }

    // 多表单工作区只允许提交当前表单声明的保存动作，避免误触旁边的删除、审批等操作。
    function saveWork(area: HTMLElement, event: KeyboardEvent) {
        event.preventDefault();
        if (event.repeat || document.querySelector('dialog[open], [data-drawer][aria-hidden="false"]')) return;
        const active = document.activeElement;
        const owner = active instanceof HTMLInputElement || active instanceof HTMLSelectElement ||
            active instanceof HTMLTextAreaElement || active instanceof HTMLButtonElement ? active.form : active?.closest('form');
        if (active && (active.closest('[inert], [aria-readonly="true"], [readonly]') ||
            (!owner && active !== document.body && !area.contains(active)))) return;
        const form = owner || (area instanceof HTMLFormElement ? area : area.querySelector<HTMLFormElement>('form[data-work-main]'));
        if (!form || !area.contains(form) || !visible(form) || form.matches('[aria-busy="true"], [aria-disabled="true"]')) return;
        const selector = form.dataset.workSave || (form.hasAttribute('data-dirty-guard') ? '[data-shortcut~="ctrl+s"]' : '');
        if (!selector) return;
        const buttons = Array.from(form.elements).filter((el): el is HTMLButtonElement | HTMLInputElement =>
            (el instanceof HTMLButtonElement || el instanceof HTMLInputElement) && el.type === 'submit' &&
            el.matches(selector) && !el.matches('[formaction], :disabled, [aria-disabled="true"]') && visible(el));
        if (buttons.length === 1) buttons[0].click();
    }

    function helpDialog(): HTMLDialogElement | null {
        return document.getElementById('admin-shortcuts-help') as HTMLDialogElement | null;
    }

    function openHelp(): void {
        var dlg = helpDialog();
        if (!dlg) return;
        if (typeof (dlg as HTMLDialogElement & { showModal?: () => void }).showModal === 'function') {
            if (!dlg.open) dlg.showModal();
        } else {
            dlg.setAttribute('open', '');
        }
    }

    function closeHelp(): void {
        var dlg = helpDialog();
        if (!dlg || !dlg.hasAttribute('open')) return;
        if (typeof dlg.close === 'function') dlg.close();
        else dlg.removeAttribute('open');
    }

    document.addEventListener('click', function (ev) {
        var target = ev.target as Element | null;
        if (target && target.closest && target.closest('[data-shortcut-close]')) {
            closeHelp();
        }
    });

    document.addEventListener('keydown', function (ev) {
        if (ev.isComposing) return;
        var key = ev.key;
        if ((ev.ctrlKey || ev.metaKey) && !ev.altKey && key.toLowerCase() === 's') {
            if (ev.defaultPrevented) return;
            const area = document.querySelector<HTMLElement>('[data-work-area]');
            if (area) return saveWork(area, ev);
            var btn: HTMLElement | null = Array.from(document.querySelectorAll<HTMLElement>('[data-shortcut~="ctrl+s"]')).find(visible) || null;
            if (!btn) {
                var active = document.activeElement as HTMLElement | null;
                var form = active && active.closest ? active.closest('form') : null;
                btn = form ? form.querySelector<HTMLElement>('button[type="submit"]:not(:disabled), input[type="submit"]:not(:disabled)') : null;
            }
            if (btn && !(btn as HTMLButtonElement).disabled) {
                ev.preventDefault();
                btn.click();
            }
            return;
        }
        if (isTyping(ev.target)) {
            if (key === 'Escape') closeHelp();
            return;
        }
        if (key === '/') {
            var search = Array.from(document.querySelectorAll<HTMLElement>('[data-shortcut~="/"]')).find(visible)
                || Array.from(document.querySelectorAll<HTMLElement>('input[type="search"], [data-search-input]')).find(visible);
            if (search && !(search as HTMLInputElement).disabled) {
                ev.preventDefault();
                search.focus();
            }
            return;
        }
        if (key === '?') {
            ev.preventDefault();
            openHelp();
            return;
        }
        if (key === 'Escape') closeHelp();
    });

    // 长按 Meta/Control 420ms 浮现快捷键键帽角标，松开、按下任意键或失焦即收回。
    var hintTimer = 0;
    function hideShortcutHints(): void {
        if (hintTimer) {
            window.clearTimeout(hintTimer);
            hintTimer = 0;
        }
        document.documentElement.removeAttribute('data-shortcut-hints');
    }

    document.addEventListener('keydown', function (ev) {
        if ((ev.key === 'Meta' || ev.key === 'Control') && !ev.repeat) {
            if (!hintTimer) {
                hintTimer = window.setTimeout(function () {
                    hintTimer = 0;
                    document.documentElement.setAttribute('data-shortcut-hints', '1');
                }, 420);
            }
            return;
        }
        hideShortcutHints();
    });
    document.addEventListener('keyup', function (ev) {
        if (ev.key === 'Meta' || ev.key === 'Control') {
            hideShortcutHints();
        }
    });
    window.addEventListener('blur', hideShortcutHints);
})();
