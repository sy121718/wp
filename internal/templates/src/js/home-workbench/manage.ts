import type { WorkbenchStreamReq } from '../ui/application-json.generated';

type ManagerSelection = Pick<WorkbenchStreamReq, 'projectId' | 'siteId' | 'providerKey' | 'model' | 'input'> & { workflow?: string; assistMode?: string };
let selection: ManagerSelection | undefined;

// 仅把列表范围交给远程抽屉。问题正文不进地址栏、浏览器历史或本地存储。
export function prepareManager(button: HTMLElement, details: ManagerSelection): void {
    const src = button.dataset.drawerSrc;
    if (!src) return;
    const url = new URL(src, location.href);
    const scope = {projectId: details.projectId || '', siteId: details.siteId || ''};
    if (button.dataset.wbManage === 'operations') {
        // 刷新远程抽屉时由 Jet 以相同工程、站点重建完整入口，公共抽屉仍按精确地址校验。
        const base=new URL(location.href);
        for(const [key,value] of [['project',scope.projectId],['site',scope.siteId]]) {
            if(value)base.searchParams.set(key,value);
            else base.searchParams.delete(key);
        }
        base.searchParams.set('tab','ai');
        if(base.href!==location.href)history.replaceState(history.state,'',base);
    }
    if (button.dataset.wbManage === 'experts') {
        selection = {...details};
        button.dataset.drawerSrc = url.pathname + '?' + new URLSearchParams(scope).toString();
        return;
    }
    if (button.dataset.wbManage === 'capabilities' || button.dataset.wbManage === 'tools' || button.dataset.wbManage === 'operations') {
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
    if(root.hasAttribute('data-wb-operations'))return;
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
                if (draft.projectId && (draft.workflow === 'operations' || draft.workflow === 'seo' || draft.workflow === 'proactive')) workflow.value = draft.workflow;
                const details = form.closest('details');
                if (details) details.open = true;
                draft.input = '';
            }
        }
    }
    root.querySelectorAll<HTMLFieldSetElement>('[data-plan-fields]').forEach(fields => {
        const plan=fields.form;
        const workflow=fields.querySelector<HTMLSelectElement>('[name="workflow"]');
        const active=workflow?.querySelector<HTMLOptionElement>('option[value="proactive"]');
        const terms=fields.querySelector<HTMLElement>('[data-plan-terms]');
        const expert=fields.querySelector<HTMLSelectElement>('[name="expert"]');
        const profile=fields.querySelector<HTMLElement>('[data-plan-expert]');
        const eventHint=fields.querySelector<HTMLElement>('[data-plan-event]');
        const event=fields.querySelector<HTMLOptionElement>('[name="frequency"] option[value="page_live"]');
        if(!plan||!workflow||!terms||!expert||!profile||!active)return;
        const sync=()=>{
            const selected=workflow.value==='proactive';
            terms.hidden=!selected;
            profile.hidden=selected;
            active.disabled=!!event?.selected || expert.value!=='none';
            if(event)event.disabled=selected;
            if(eventHint)eventHint.hidden=selected;
            if(selected && terms.dataset.ask)plan.dataset.confirm=terms.dataset.ask;
            else delete plan.dataset.confirm;
        };
        fields.addEventListener('change',sync,{signal});
        sync();
    });
    root.addEventListener('write:success', event => {
        if (event.target instanceof HTMLFormElement && event.target.hasAttribute('data-tool-review')) return;
        if (root.hasAttribute('data-ai-tools')) document.querySelector<HTMLButtonElement>('[data-wb-tool-count-refresh]')?.click();
        if (root.isConnected) root.querySelector<HTMLButtonElement>('[data-manager-refresh]')?.click();
    }, {signal});
});


ui.registerControl<HTMLElement>('[data-experts]', 'AIExperts', root => {
    const draft = selection;
    if (!draft || draft.projectId !== root.dataset.project || draft.siteId !== root.dataset.site) return;
    const input = root.querySelector<HTMLInputElement>('[data-expert-try] [name=input]');
    const mode = root.querySelector<HTMLSelectElement>('[data-expert-try] [name=assistMode]');
    if (input && draft.input && draft.input.length <= input.maxLength) input.value = draft.input;
    if (mode && draft.assistMode) mode.value = draft.assistMode;
    selection = undefined;
});

ui.registerControl<HTMLFormElement>('form[data-expert-save]', 'AIExpertEditor', (form, signal) => {
    const base = form.querySelector<HTMLSelectElement>('select[name=base]');
    const tip = form.querySelector<HTMLElement>('[data-base-tip]');
    if (!base || !tip) return;
    function describe() {
        tip!.textContent = base!.selectedOptions[0]?.dataset.example || '';
        tip!.hidden = !tip!.textContent;
    }
    base.addEventListener('change', describe, {signal});
    describe();
});
