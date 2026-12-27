import type { WorkbenchSEOSuggestion } from '../ui/browser-contracts.generated';
import { record } from './protocol';

type Selection = {
    copy: WorkbenchSEOSuggestion;
    current(): boolean;
    metric?: string;
};

// 只读取结构化字段。回复正文、商品、执行模式和操作目标都不参与带入。
function isSuggestion(value: unknown): value is WorkbenchSEOSuggestion {
    const plain = (text: unknown, limit: number) => typeof text === 'string' && !!text &&
        text === text.trim() && !/[<>\p{Cc}]/u.test(text) && Array.from(text).length <= limit;
    return record(value) && typeof value.projectId === 'string' && !!value.projectId &&
        typeof value.reportId === 'string' && /^[1-9][0-9]{0,18}$/.test(value.reportId) &&
        plain(value.title, 100) && plain(value.description, 320);
}

export function bindSeoTransfer(host: HTMLElement, task: () => string, busy: () => boolean) {
    const template = host.querySelector<HTMLTemplateElement>('[data-wb-seo-template]');
    const opener = host.querySelector<HTMLButtonElement>('[data-wb-manage="operations"]');
    let pending: Selection | undefined;
    let timer: number | undefined;
    function reset() {
        window.clearTimeout(timer);
        pending = undefined;
    }
    function queue(selection: Selection) {
        reset();
        pending = selection;
        // 只等待本次远程抽屉请求，超时后不能把内容送入下一次手动打开的抽屉。
        timer = window.setTimeout(reset, 30000);
    }
    let opening = false;
    document.addEventListener('wbui:drawer-close', reset);
    document.addEventListener('wbui:drawer-invalid', reset);
    window.addEventListener('popstate', reset);
    window.addEventListener('click', event => {
        if (!opening && pending && event.target instanceof Element && event.target.closest('[data-drawer-open]')) reset();
    }, true);

    function append(panel: HTMLElement, value: unknown, project: string, site: string, requested?: string) {
        if (!template || !opener || !isSuggestion(value) || site || !project || project !== value.projectId) return;
        if (requested && requested !== 'latest' && requested !== value.reportId) return;
        const card = template.content.firstElementChild!.cloneNode(true) as HTMLElement;
        const link = card.querySelector<HTMLAnchorElement>('[data-wb-seo-report]')!;
        const url = new URL(link.getAttribute('href')!, location.href);
        url.search = new URLSearchParams({project, id:value.reportId}).toString();
        link.href = url.href;
        card.querySelector('[data-report-number]')!.textContent = value.reportId;
        card.querySelector('[data-wb-seo-title]')!.textContent = value.title;
        card.querySelector('[data-wb-seo-description]')!.textContent = value.description;
        const alert = card.querySelector<HTMLElement>('[data-wb-seo-error]')!;
        const origin = task();
        const current = () => origin === task() && host.contains(card) && host.isConnected && host.dataset.activeTab === 'ai';
        card.querySelector('[data-wb-seo-apply]')!.addEventListener('click', () => {
            if (!current() || opener.disabled || busy() || document.body.classList.contains('drawer-open')) {
                alert.textContent = (current() ? card.dataset.busy : card.dataset.stale) || '';
                alert.hidden = false;
                return;
            }
            alert.hidden = true;
            queue({copy:value,current});
            opening = true;
            try { opener.click(); } finally { opening = false; }
            if (!document.body.classList.contains('drawer-open')) reset();
        });
        panel.append(card);
    }

    function receive(root: HTMLElement, edited: () => boolean, error: (reason: string) => void) {
        const selected = pending;
        reset();
        if (!selected) return;
        if (!selected.current() || root.dataset.site || root.dataset.project !== selected.copy.projectId) return error('expired');
        if (busy() || edited()) return error('draft');
        const rows = Array.from(root.querySelectorAll<HTMLElement>('[data-operation-metric]'))
            .filter(row => row.querySelector('[data-op-suggestion]'));
        const open = (row: HTMLElement) => !!row.querySelector('[data-op-kind="seo"]');
        const row = selected.metric ? rows.find(item => item.dataset.operationMetric === selected.metric)
            : rows.find(item => open(item) && item.dataset.operationMetric === 'draftProducts') ||
              rows.find(open) || rows.find(item => item.dataset.operationMetric === 'draftProducts') || rows[0];
        if (!row) return error('unavailable');
        const preview = row.querySelector<HTMLDetailsElement>('[data-op-kind="seo"]');
        const start = row.querySelector<HTMLButtonElement>('button[value="start"]');
        const info = row.querySelector<HTMLElement>('[data-op-suggestion]')!;
        if (preview) {
            const title = preview.querySelector<HTMLInputElement>('[data-op-field="seoTitle"]');
            const description = preview.querySelector<HTMLTextAreaElement>('[data-op-field="seoDescription"]');
            if (!title || !description || title.disabled || description.disabled) return error('unavailable');
            title.value = selected.copy.title;
            description.value = selected.copy.description;
            preview.open = true;
        } else if (!start || selected.metric) return error('unavailable');
        info.querySelector('[data-report-number]')!.textContent = selected.copy.reportId;
        info.hidden = false;
        requestAnimationFrame(() => {
            if (!info.isConnected || !selected.current()) return;
            const focus = preview?.querySelector<HTMLElement>('[data-op-field="productId"]') || start;
            focus?.focus({preventScroll:true});
            info.scrollIntoView({block:'start'});
        });
        return {
            current:selected.current,
            afterStart(metric?: string) {
                if (!preview && metric && metric === row.dataset.operationMetric && selected.current()) queue({...selected, metric});
            },
        };
    }
    return {append,receive};
}
