import type { WorkbenchStreamReq } from '../ui/application-json.generated';

type ManagerSelection = Pick<WorkbenchStreamReq, 'projectId' | 'siteId' | 'providerKey' | 'model' | 'input'> & { workflow?: string };
let selection: ManagerSelection | undefined;

// 仅把列表范围交给远程抽屉。问题正文不进地址栏、浏览器历史或本地存储。
export function prepareManager(button: HTMLElement, details: ManagerSelection): void {
    const src = button.dataset.drawerSrc;
    if (!src) return;
    const url = new URL(src, location.href);
    const scope = {projectId: details.projectId || '', siteId: details.siteId || ''};
    if (button.dataset.wbManage === 'capabilities') {
        selection = undefined;
        button.dataset.drawerSrc = url.pathname + '?' + new URLSearchParams(scope).toString();
        return;
    }
    const memory = button.dataset.wbManage === 'memory';
    url.search = new URLSearchParams({ panel: memory ? 'memory' : 'daily', ...scope }).toString();
    selection = memory ? undefined : { ...details };
    button.dataset.drawerSrc = url.pathname + url.search;
}

const ui = (window as WBUIGlobalHost).WBUI as WBUIRuntime;
ui.registerControl<HTMLElement>('[data-ai-manager]', 'AIManager', (root, signal) => {
    const draft = selection;
    const sameScope = draft && (draft.projectId || '') === root.dataset.project && (draft.siteId || '') === root.dataset.site;
    const form = root.querySelector<HTMLFormElement>('[data-schedule-draft] form');
    if (form) form.querySelectorAll<HTMLButtonElement>('[type="submit"]').forEach(b => { b.disabled = true; });
    if (form && sameScope && draft.providerKey && draft.model) {
        const provider = form.querySelector<HTMLInputElement>('[name="providerKey"]');
        const model = form.querySelector<HTMLInputElement>('[name="model"]');
        const label = form.querySelector<HTMLElement>('[data-model-label]');
        const goal = form.querySelector<HTMLTextAreaElement>('[name="goal"]');
        const workflow = form.querySelector<HTMLSelectElement>('[name="workflow"]');
        const controls = form.querySelector<HTMLFieldSetElement>('fieldset');
        if (provider && model && label && goal && controls && workflow) {
            provider.value = draft.providerKey;
            model.value = draft.model;
            label.textContent = draft.providerKey + ' / ' + draft.model;
            controls.disabled = false;
            form.querySelectorAll<HTMLButtonElement>('[type="submit"]').forEach(b => { b.disabled = false; });
            if (draft.input) {
                goal.value = draft.input;
                if (draft.projectId && (draft.workflow === 'operations' || draft.workflow === 'seo')) workflow.value = draft.workflow;
                const details = form.closest('details');
                if (details) details.open = true;
                draft.input = '';
            }
        }
    }
    root.addEventListener('write:success', () => {
        if (root.isConnected) root.querySelector<HTMLButtonElement>('[data-manager-refresh]')?.click();
    }, {signal});
});
