// 接续仅记住本标签页的目标身份。导航仍由授权链接、公共表单成功动作负责。
const newPath = '/admin/products/new';
const editPath = '/admin/products/edit';
const validID = /^[A-Za-z0-9_-]{1,64}$/;

export function rememberLaunch(root: HTMLElement, link: HTMLAnchorElement, expected: string, edit: boolean) {
    const url = new URL(link.href);
    const project = url.searchParams.get('project') || '';
    const product = url.searchParams.get('product') || '';
    if (url.origin !== location.origin || url.username || url.password || url.pathname !== (edit ? editPath : newPath)
        || !validID.test(project) || expected && expected !== project || (edit ? !validID.test(product) : !!product)
        || url.searchParams.size !== (edit ? 2 : 1)) return;
    remember(root, url.pathname, project, product);
}

function remember(root: HTMLElement, path: string, project: string, product: string) {
    const {guideOwner:owner, guideStorage:key} = root.querySelector<HTMLElement>('[data-guide-storage]')?.dataset || {};
    if (owner && key) try {
        sessionStorage.setItem(key, JSON.stringify({path, project, product, owner, at:Date.now()}));
    } catch { /* 禁用会话存储仍可手动打开。 */ }
}

type Panel = {
    open(): void;
    focus(area: HTMLElement | null, ask: HTMLElement): void;
    ask(): void;
    exit(): void;
};

export function bindLaunch(root: HTMLElement, host: HTMLElement, currentScope: () => string | null, ui: Panel) {
    const entry = document.querySelector<HTMLElement>('#adminMainContent [data-product-launch]');
    const layout = entry?.querySelector<HTMLTemplateElement>('template[data-launch-panel]');
    if (!entry || !layout) return;
    const source = entry, template = layout;
    const project = source.dataset.project || '', product = source.dataset.product || '';
    const path = product ? editPath : newPath;
    const form = document.getElementById(product ? 'product-edit-main' : 'product-create-form');
    if (!(form instanceof HTMLFormElement) || location.pathname !== path || !validID.test(project) || product && !validID.test(product)) return;
    const {guideOwner:owner, guideStorage:key} = host.dataset;
    const start = host.querySelector<HTMLButtonElement>('[data-guide-product]')!;
    const panel = host.querySelector<HTMLElement>('[data-guide-product-panel]')!;
    const content = panel.querySelector<HTMLElement>('[data-guide-product-steps]')!;
    const retry = panel.querySelector<HTMLButtonElement>('[data-guide-renew]')!;
    let rows: HTMLElement[] = [];
    let index = 0;
    let pending: AbortController | undefined;
    let minimized = false;

    const valid = () => {
        const params = new URLSearchParams(location.search);
        return root.isConnected && source.isConnected && template.isConnected && form.isConnected &&
            host.dataset.guideOwner === owner && source.dataset.project === project && source.dataset.product === product &&
            location.pathname === path && !params.has('site') && !params.has('siteId') &&
            params.getAll('product').length === (product ? 1 : 0) && (params.get('product') || '') === product &&
            currentScope() === 'projectId=' + project && (!product || form.querySelector<HTMLInputElement>('input[type="hidden"][name="id"]')?.value === product);
    };
    const active = () => !panel.hidden;
    const control = (name: string) => content.querySelector<HTMLButtonElement>('[data-launch-' + name + ']')!;
    function pick(position: number) {
        if (!valid()) { ui.exit(); return; }
        const row = rows[position];
        if (!row) return;
        index = position;
        rows.forEach(item => {
            item.querySelector('[data-launch-pick]')!.setAttribute('aria-expanded', String(item === row));
            item.querySelector<HTMLElement>('[data-launch-help]')!.hidden = item !== row;
        });
        control('prev').disabled = position === 0;
        control('next').disabled = position === rows.length - 1;
        const count = control('count');
        count.textContent = count.dataset.format?.replace('{position}', String(position + 1)).replace('{total}', String(rows.length)) || '';
        row.scrollIntoView({block:'nearest'});
        const target = row.dataset.launchTarget || '';
        const area = /^#[A-Za-z][A-Za-z0-9_-]*$/.test(target) ? document.getElementById(target.slice(1)) : null;
        const targetArea = area?.closest('#adminMainContent') ? area : null;
        const details = targetArea?.closest('details');
        if (details) details.open = true;
        ui.focus(targetArea, control('ask'));
        remember(root, path, project, product);
    }

    function show() {
        content.replaceChildren(template.content.cloneNode(true));
        rows = Array.from(content.querySelectorAll('[data-launch-step]'));
        pick(Math.max(0, rows.findIndex(row => row.dataset.launchStep === source.dataset.next)));
    }

    // 主表单只交换保存回执。重读当前页的授权模板，避免整页刷新丢掉尚未提交的其他字段。
    async function refresh() {
        if (minimized || !active() || !valid()) return;
        pending?.abort();
        const request = pending = new AbortController();
        const url = location.href;
        const fresh = () => !request.signal.aborted && active() && valid() && location.href === url;
        retry.hidden = true;
        try {
            const response = await fetch(url, {signal:request.signal, cache:'no-store', redirect:'error',
                credentials:'same-origin', headers:{Accept:'text/html'}});
            if (!response.ok || !/^text\/html(?:;|$)/i.test(response.headers.get('content-type') || '')) throw new Error();
            const doc = new DOMParser().parseFromString(await response.text(), 'text/html');
            if (!fresh()) return;
            const updated = doc.querySelector<HTMLElement>('#adminMainContent [data-product-launch]');
            const next = updated?.querySelector<HTMLTemplateElement>('template[data-launch-panel]');
            if (!updated || updated.dataset.project !== project || updated.dataset.product !== product ||
                owner !== doc.querySelector<HTMLElement>('[data-ai-fab] [data-guide]')?.dataset.guideOwner ||
                !next?.content.querySelector('[data-launch-step]')) throw new Error();
            template.content.replaceChildren(next.content);
            source.dataset.next = updated.dataset.next || '';
            delete source.dataset.launchStale;
            show();
        } catch {
            if (fresh()) retry.hidden = false;
        }
    }

    function open() {
        if (!valid()) return false;
        ui.open();
        panel.hidden = false;
        start.setAttribute('aria-expanded', 'true');
        if (minimized) pick(index);
        else show();
        minimized = false;
        if (source.hasAttribute('data-launch-stale')) void refresh();
        return true;
    }
    function close() {
        if (!active()) return;
        pending?.abort();
        minimized = false;
        panel.hidden = true;
        start.setAttribute('aria-expanded', 'false');
        if (key) try { sessionStorage.removeItem(key); } catch { /* 存储不可用。 */ }
    }

    start.hidden = false;
    start.addEventListener('click', () => active() ? ui.exit() : open());
    retry.addEventListener('click', refresh);
    content.addEventListener('click', event => {
        if (!(event.target instanceof Element)) return;
        const button = event.target.closest('button');
        if (!button || !active()) return;
        if (!valid() || button.hasAttribute('data-launch-exit')) ui.exit();
        else if (button.hasAttribute('data-launch-minimize')) root.querySelector<HTMLButtonElement>('[data-ai-fab-close]')?.click();
        else if (button.hasAttribute('data-launch-ask')) ui.ask();
        else if (button.hasAttribute('data-launch-prev')) pick(index - 1);
        else if (button.hasAttribute('data-launch-next')) pick(index + 1);
        else if (button.hasAttribute('data-launch-pick')) pick(rows.indexOf(button.closest('[data-launch-step]')!));
    });
    source.addEventListener('launch:refresh', refresh);
    form.addEventListener('submit', () => {
        pending?.abort();
        if (source.hasAttribute('data-launch-stale')) retry.hidden = false;
    });
    if (!product) form.addEventListener('write:success', event => {
        if (event.target !== form || !active() || !valid()) return;
        const link = form.querySelector<HTMLAnchorElement>('[data-write-result] a[data-product-created-link][href]');
        if (link && form.dataset.writeNav === '[data-product-created-link]') rememberLaunch(root, link, project, true);
    });
    return {
        active, open, close,
        minimize() {
            pending?.abort();
            minimized = true;
        },
        context() {
            if (!valid()) return '';
            const title = rows[index]?.querySelector('[data-launch-title]')?.textContent?.trim();
            return title ? start.textContent + ' · ' + title : '';
        }
    };
}
