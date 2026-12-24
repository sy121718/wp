// 翻页由原生锚点和 CSS 完成。仅对已声明端点的当前页补充新内容。
(function () {
    const host = window as WBUIGlobalHost;
    if (host.WPSitePreview?.active) return;
    let pending: AbortController | undefined;

    // 只接收由受控模板生成的展示内容，交互表单保持已发布的原件。
    function displayOnly(root: Element): boolean {
        for (const el of root.querySelectorAll('*')) {
            if (el.namespaceURI !== 'http://www.w3.org/1999/xhtml' || el.localName.includes('-') ||
                /^(SCRIPT|STYLE|BASE|IFRAME|OBJECT|EMBED|LINK|META|TEMPLATE|FORM|INPUT|TEXTAREA|BUTTON|SELECT|NOSCRIPT)$/.test(el.tagName)) return false;
            for (const attr of el.attributes) {
                if (/^(on|hx-|data-hx-)|^(is|srcdoc|formaction)$/i.test(attr.name)) return false;
                if (/^(href|src)$/i.test(attr.name) && !/^https?:$/.test(new URL(attr.value, location.href).protocol)) return false;
            }
        }
        return true;
    }

    async function refresh() {
        pending?.abort();
        pending = undefined;
        const page = document.getElementById(location.hash.slice(1));
        const root = page?.parentElement;
        if (!page?.matches('.sky-loop-page') || !root?.matches('.sky-loop-paged[data-sky-loop-endpoint]')) return;
        const link = Array.from(root.querySelectorAll<HTMLAnchorElement>(':scope > .sky-loop-pager > a[data-loop-page]'))
            .find(item => item.hash === location.hash);
        if (!link?.dataset.loopPage) return;
        const request = pending = new AbortController();
        const timeout = setTimeout(() => request.abort(), 15000);
        try {
            const url = new URL(link.dataset.loopPage, location.href);
            if (url.origin !== location.origin || url.username || url.password || page.querySelector('form,input,textarea,select,[contenteditable]')) return;
            const response = await fetch(url, {
                signal: request.signal, mode: 'same-origin', redirect: 'error', headers: { Accept: 'text/html' }
            });
            if (!response.ok || !/^text\/html(?:;|$)/i.test(response.headers.get('Content-Type') || '')) return;
            const body = await response.text();
            if (request.signal.aborted || pending !== request || !page.isConnected || page.parentElement !== root ||
                location.hash !== link.hash || page.contains(document.activeElement)) return;
            // 仅接受固定站内模板返回的同名页，保留原生锚点、分页条及其他页。
            if (/<!doctype\b|<\/?(?:html|head|body)\b/i.test(body)) return;
            const template = document.createElement('template');
            template.innerHTML = body;
            const fresh = template.content.firstElementChild;
            if (template.content.childElementCount !== 1 || !fresh?.matches('.sky-loop-page') || fresh.id !== page.id ||
                !fresh.childElementCount || !displayOnly(fresh)) return;
            page.replaceChildren(...Array.from(fresh.childNodes));
            document.dispatchEvent(new CustomEvent('wb:content-ready', { detail: { el: page } }));
        } catch {
            // 断网、取消以及无法解析的响应均保留已发布的内容。
        } finally {
            clearTimeout(timeout);
            if (pending === request) pending = undefined;
        }
    }

    window.addEventListener('hashchange', refresh);
    window.addEventListener('pagehide', () => pending?.abort());
    if (location.hash) void refresh();
})();
