/* 只执行构建器已解析的动作，不读取AST、CSS选择器或推断全站路径。 */
(function (global: WBUIGlobalHost) {
    'use strict';

    // 站点动作 API 的形状来自共享声明；这里只在内部收窄元素类型。

    // elementOf 事件目标收窄：只有 Element 才有 closest。
    function elementOf(target: EventTarget | null): Element | null {
        return target instanceof Element ? target : null;
    }

    // isDisabled 读原生 disabled 属性（只有表单控件才有；其它元素视为可用）。
    function isDisabled(el: Element): boolean {
        return (el instanceof HTMLButtonElement || el instanceof HTMLInputElement ||
            el instanceof HTMLSelectElement || el instanceof HTMLTextAreaElement ||
            el instanceof HTMLFieldSetElement) && el.disabled;
    }

    // 收窄成在某个组件实例内的控件：按属性值筛选，且最近的组件实例必须是 root。
    function owned(root: Element, selector: string, attribute: string, value: string): HTMLElement[] {
        return Array.from(root.querySelectorAll<HTMLElement>(selector)).filter(function (el) {
            return el.getAttribute(attribute) === value && el.closest('[data-component-instance]') === root;
        });
    }

    function run(source: Element | null, key: string | null): boolean {
        var root = source ? source.closest('[data-component-instance]') : null;
        if (!root || !key) return false;
        var controls = owned(root, '[data-component-action]', 'data-component-action', key);
        if (controls.length !== 1) return false;
        var control = controls[0], kind = control.getAttribute('data-action-kind');
        if (kind === 'page' || kind === 'presentation' || kind === 'external') {
            var url: URL;
            try { url = new URL(control.getAttribute('data-action-url') || '', global.location.href); } catch (_) { return false; }
            if (!control.getAttribute('data-action-url') || !/^https?:$/.test(url.protocol) || url.username || url.password) return false;
            if (kind !== 'external' && url.origin !== global.location.origin) return false;
            if (kind === 'external' && control.getAttribute('data-action-new-tab') === 'true') global.open(url.href, '_blank', 'noopener,noreferrer');
            else global.location.assign(url.href);
            return true;
        }
        if (kind !== 'local' && kind !== 'instance') return false;
        var instance = control.getAttribute('data-action-instance'), partKey = control.getAttribute('data-action-part');
        if (!instance || !partKey || (kind === 'local' && instance !== root.getAttribute('data-component-instance'))) return false;
        var targets = Array.from(global.document.querySelectorAll<HTMLElement>('[data-component-instance]')).filter(function (node) {
            return node.getAttribute('data-component-instance') === instance;
        });
        if (targets.length !== 1) return false;
        var target = targets[0], parts = owned(target, '[data-component-part]', 'data-component-part', partKey);
        if (parts.length !== 1) return false;
        var part = parts[0];
        part.hidden = false;
        if (!part.hasAttribute('tabindex')) part.setAttribute('tabindex', '-1');
        part.scrollIntoView({ block: 'nearest', behavior: 'auto' });
        part.focus({ preventScroll: true });
        target.dispatchEvent(new CustomEvent('site:action', { bubbles: true, detail: { key: key, kind: kind, part: partKey, instanceId: instance, sourceInstanceId: root.getAttribute('data-component-instance') } }));
        return true;
    }
    global.WPSiteActions = Object.freeze({ run: run });
    global.document.addEventListener('click', function (event) {
        if (event.defaultPrevented || event.button > 0 || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
        var control = elementOf(event.target)?.closest<HTMLElement>('[data-component-action]');
        if (!control || isDisabled(control) || control.getAttribute('aria-disabled') === 'true') return;
        if (run(control, control.getAttribute('data-component-action'))) event.preventDefault();
    });
})(window as WBUIGlobalHost);
