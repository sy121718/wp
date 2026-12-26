/* 构建预览成功后才展示HTML；业务错误保留在发起页面，不把JSON当作预览文档。 */
(function (global: WBUIGlobalHost) {
    'use strict';
    var ui = global.WBUI as WBUIRuntime;
    // 请求键：宿主元素或其表单，只做身份比较，不读取成员。
    var requests = new WeakMap<Element, AbortController>();
    function status(host: Element, message?: string | null): void {
        // 原语义：表单宿主找不到外壳时退回父元素；两者都没有时沿用原行为（调用处会抛错）。
        var container = (host.matches('form') ? (host.closest('[data-write-host]') || host.parentElement) : host) as Element;
        var node = container.querySelector<HTMLElement>('[data-product-preview-status]');
        if (!node) {
            node = document.createElement('p'); node.className = 'form-hint';
            node.setAttribute('data-product-preview-status', ''); node.setAttribute('role', 'status');
            container.appendChild(node);
        }
        node.textContent = message || '';
        node.hidden = !message;
    }
    function normalizeDocument(html: string, url: string): string {
        var parsed = new DOMParser().parseFromString(html, 'text/html');
        if (!parsed.head.querySelector('base')) {
            var base = parsed.createElement('base');
            base.href = new URL('/', url || global.location.href).href;
            parsed.head.prepend(base);
        }
        return '<!doctype html>\n' + parsed.documentElement.outerHTML;
    }
    // 预览接口的 JSON 形状（只读取错误文案与内嵌文档）。
    type PreviewJson = WPHTTP<import('./browser-contracts.generated.d.ts').PreviewInstanceResp | null>;

    // 预览错误：本文件给失败补一个「文案已就绪」标记。
    interface PreviewError extends Error {
        productPreviewMessage?: boolean;
    }

    async function readDocument(url: string, options?: RequestInit, failed?: string | null): Promise<string> {
        var post = options && options.method === 'POST';
        var response = await fetch(url, Object.assign({credentials: 'same-origin', redirect: 'error', headers: {'Accept': post ? 'application/json' : 'text/html, application/json'}}, options));
        var type = response.headers.get('content-type') || '';
        if (type.includes('application/json')) {
            var payload = (await response.json()) as PreviewJson | null;
            if (post && response.ok) {
                if (!payload || typeof payload.code !== 'number') throw new Error(failed as string);
                if (payload.code === 200) {
                    var html = payload.data && payload.data.html;
                    if (typeof html !== 'string' || !html.trim()) throw new Error(failed as string);
                    return normalizeDocument(html, response.url || new URL(url, global.location.href).href);
                }
            }
            // 错误消息可能是任意 JSON 值，Error 构造器会按 String 语义收成文案。
            var failure = new Error((payload && payload.message || failed) as string) as PreviewError;
            failure.productPreviewMessage = true;
            throw failure;
        }
        if (post || !response.ok || !type.includes('text/html')) throw new Error(failed as string);
        return normalizeDocument(await response.text(), response.url || new URL(url, global.location.href).href);
    }
    function openWindow(): Window | null {
        var popup = global.open('', '_blank');
        if (popup) popup.opener = null;
        return popup;
    }
    function showDocument(popup: Window | null, html: string, title?: string): boolean {
        if (!popup || popup.closed) return false;
        var doc = popup.document;
        doc.title = title || document.title;
        doc.body.replaceChildren(); doc.body.style.margin = '0';
        var frame = doc.createElement('iframe');
        frame.setAttribute('sandbox', 'allow-scripts'); frame.title = doc.title;
        frame.style.width = '100vw'; frame.style.height = '100vh'; frame.style.border = '0';
        frame.srcdoc = html;
        doc.body.appendChild(frame);
        return true;
    }
    function errorMessage(error: PreviewError, host: Element): string | null {
        return error.productPreviewMessage ? error.message : host.getAttribute('data-preview-failed');
    }
    async function loadFrame(host: Element, popup?: Window | null): Promise<void> {
        var previous = requests.get(host);
        if (previous) previous.abort();
        var controller = new AbortController();
        requests.set(host, controller);
        status(host, ''); host.setAttribute('aria-busy', 'true');
        // 宿主按约定总带预览 iframe；缺失时保持原行为（读取 srcdoc 会抛错）。
        var frame = host.querySelector('[data-product-preview-frame]') as HTMLIFrameElement;
        try {
            var html = await readDocument(host.getAttribute('data-preview-url') as string, {signal: controller.signal}, host.getAttribute('data-preview-failed') as string | undefined);
            if (requests.get(host) !== controller || !host.isConnected) { if (popup) popup.close(); return; }
            frame.srcdoc = html;
            frame.hidden = false;
            if (popup && !showDocument(popup, html, frame.title)) status(host, host.getAttribute('data-preview-failed'));
        } catch (error) {
            if (popup && !popup.closed) popup.close();
            var err = error as PreviewError;
            if (err.name !== 'AbortError' && requests.get(host) === controller) {
                frame.hidden = true;
                frame.removeAttribute('srcdoc');
                status(host, errorMessage(err, host));
            }
        } finally {
            if (requests.get(host) === controller) host.removeAttribute('aria-busy');
        }
    }
    document.addEventListener('click', function (event) {
        // 点击事件的 target 恒为元素；保持原样直接读 closest。
        var trigger = (event.target as Element).closest('[data-product-preview-refresh], [data-product-preview-open]');
        if (!trigger) return;
        var host = trigger.closest('[data-product-preview]');
        if (!host) return;
        var popup = trigger.hasAttribute('data-product-preview-open') ? openWindow() : null;
        if (trigger.hasAttribute('data-product-preview-open') && !popup) { status(host, host.getAttribute('data-preview-failed')); return; }
        loadFrame(host, popup);
    });
    document.addEventListener('submit', async function (event) {
        // submit 的 target 是提交的表单元素。
        var form = event.target as HTMLFormElement;
        if (!form.matches('[data-product-preview-form]')) return;
        event.preventDefault();
        if (requests.has(form)) return;
        var popup = openWindow();
        if (!popup) { status(form, form.getAttribute('data-preview-failed')); return; }
        var controller = new AbortController();
        requests.set(form, controller);
        var buttons = (Array.from(form.elements) as HTMLButtonElement[]).filter(function (element) { return element.type === 'submit' && !element.disabled; });
        buttons.forEach(function (button) { button.disabled = true; });
        status(form, '');
        try {
            var html = await readDocument(form.action, {method: 'POST', body: new FormData(form), signal: controller.signal}, form.getAttribute('data-preview-failed'));
            if (!showDocument(popup, html, document.title)) status(form, form.getAttribute('data-preview-failed'));
        } catch (error) {
            if (!popup.closed) popup.close();
            status(form, errorMessage(error as PreviewError, form));
        } finally {
            requests.delete(form);
            buttons.forEach(function (button) { button.disabled = false; });
        }
    });
    ui.productPreview = {readDocument: readDocument, showDocument: showDocument, openWindow: openWindow};
    if (typeof ui.registerControl === 'function') {
        ui.registerControl('[data-product-preview]', 'ProductPreview', function (host, signal) {
            signal.addEventListener('abort', function () {
                var ctrl = requests.get(host);
                if (ctrl) { ctrl.abort(); requests.delete(host); }
            }, { once: true });
            if (host.querySelector('[data-product-preview-frame]')) loadFrame(host);
        });
    } else {
        ui.register(function (scope) {
            ui.$$('[data-product-preview]', scope).forEach(function (host) {
                if (ui.markOnce(host, 'ProductPreview') && host.querySelector('[data-product-preview-frame]')) loadFrame(host);
            });
        });
    }
})(window as WBUIGlobalHost);
