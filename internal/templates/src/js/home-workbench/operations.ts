import {bindSeoTransfer} from './seo-transfer';
import {record, type ActionCard} from './protocol';
import type {WorkbenchStreamReq} from '../ui/application-json.generated';

type Binding = Required<Pick<WorkbenchStreamReq,'operationId'|'operationVersion'|'operationMode'>>
    & Pick<WorkbenchStreamReq,'operationKind'|'operationBody'|'operationExpert'>;
export type OperationDraft = {
    project:string; site:string; binding:Binding; label:string; prompt:string;
};
type Scope = {project:string; site:string};
type Action = 'choose'|'schedule'|'assist'|'preview';
type Context = {
    scope:()=>Scope|undefined;
    task:()=>string;
    check:(action:Action)=>'none'|'busy'|'model'|undefined;
    choose:()=>void;
    schedule:(input:string,workflow:'operations'|'proactive')=>void;
    assist:(draft:OperationDraft)=>void;
};
const ui=(window as WBUIGlobalHost).WBUI as WBUIRuntime;

type Field = HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement;

function syncOptions(preview: HTMLElement) {
    const picker = preview.querySelector<HTMLSelectElement>('[data-op-field="warehouseId"]');
    const depot = picker?.value === 'manual'
        ? picker.closest('.aop-identity')?.querySelector<HTMLInputElement>('input')?.value.trim().toLowerCase()
        : picker?.value;
    preview.querySelectorAll<HTMLOptionElement>('[data-warehouse]').forEach(opt => {
        opt.disabled = opt.dataset.warehouse !== depot;
    });
}

function bindPreview(preview: HTMLElement, binding: Binding, prompt: string): string | undefined {
    const kind = preview.dataset.opKind;
    if (!kind || !['discount','purchase','product','seo'].includes(kind)) return;
    const body: Record<string,string|number|boolean> = {};
    const words = new Map<string,string>();
    for (const selection of preview.querySelectorAll<Field>('[data-op-field]')) {
        const key = selection.dataset.opField!;
        const field = selection instanceof HTMLSelectElement && selection.value === 'manual'
            ? selection.closest('.aop-identity')!.querySelector<HTMLInputElement>('input')! : selection;
        if (field.disabled) return;
        if (!(field instanceof HTMLSelectElement)) field.value = field.value.trim();
        if (kind === 'seo' || kind === 'product') {
            const invalid = !(field instanceof HTMLSelectElement) && /[<>\p{Cc}]/u.test(field.value);
            field.setCustomValidity(invalid ? preview.dataset.invalidCopy! : '');
        }
        if (!field.reportValidity()) return;
        let value = field.value;
        if (key === 'currency') value = value.toUpperCase();
        if (key.endsWith('Id')) value = value.toLowerCase();
        if (key === 'firstOrder' && field instanceof HTMLSelectElement) {
            body[key] = value === 'first';
            words.set('scope', field.selectedOptions[0].text);
        } else {
            body[key] = field instanceof HTMLInputElement && field.type === 'number' ? field.valueAsNumber : value;
            words.set(key === 'percentOff' ? 'rate' : key, field instanceof HTMLSelectElement ? field.selectedOptions[0].text : value);
        }
    }
    binding.operationKind = kind;
    binding.operationBody = JSON.stringify(body);
    return prompt.replace(/\[([A-Za-z]+)\]/g, (_, key) => words.get(key) || '');
}

export function bindOperations(host:HTMLElement,app:Context) {
    const seo = bindSeoTransfer(host,app.task,()=>!app.scope() || !!app.check('preview'));
    const badge=host.querySelector<HTMLElement>('#wb-operation-count');
    const load=host.querySelector<HTMLButtonElement>('[data-wb-operation-refresh]');
    let restore: (Scope & {metric:string}) | undefined;
    let lastCount = 0;
    let timer: number | undefined;
    function pause(){
        window.clearTimeout(timer);
        timer=undefined;
    }
    function refresh(scope?:Scope, onReturn=false) {
        pause();
        if(!badge||!load?.dataset.readSrc)return;
        const url=new URL(load.dataset.readSrc,location.href);
        url.search = scope?.project ? new URLSearchParams({projectId:scope.project,siteId:scope.site}).toString() : '';
        const address = url.pathname+url.search;
        if (address !== load.dataset.readSrc || !scope?.project) {
            badge.replaceChildren();
            load.dataset.readSrc=address;
            lastCount=0;
        }
        badge.hidden=!scope?.project;
        if(!scope?.project || !host.isConnected || host.dataset.activeTab!=='ai' || document.hidden)return;
        // 只读取当前可见工程的本地计数。范围切换和引导加载时取消旧计时器。
        timer=window.setTimeout(()=>{
            const current=app.scope();
            if(current?.project===scope.project && current.site===scope.site) refresh(current);
        },150000);
        if(onReturn && Date.now()-lastCount<15000)return;
        lastCount=Date.now();
        load.click();
    }
    // 仅在后台操作成功后刷新轻量计数；巡检的完整报告与数据仍由用户主动打开。
    document.addEventListener('write:success', event=>{
        const form=event.target;
        if (!(form instanceof HTMLFormElement) || !form.closest('[data-ai-manager]') || !form.querySelector('input[name="action"][value="run"]')) return;
        const scope=app.scope();
        if(scope && host.isConnected && host.dataset.activeTab==='ai' && !document.hidden)refresh(scope);
    });
    ui.registerControl<HTMLElement>('[data-wb-operations]', 'Operations', (root,signal)=>{
        if(!document.querySelector('[data-wb-manager-style]'))void ui.loadStylesheet('/static/css/ai-manage.css').catch(()=>{ /* 无样式时仍可用原生控件 */ });
        const project=root.dataset.project||'', site=root.dataset.site||'';
        const message=root.querySelector<HTMLElement>('[data-operation-error]')!;
        const sameScope=()=>{
            const current=app.scope();
            return host.isConnected && host.dataset.activeTab==='ai' && current?.project===project && current.site===site;
        };
        function error(reason:string){
            message.textContent=root.dataset[reason]||'';
            message.hidden=false;
            message.scrollIntoView({block:'nearest'});
        }
        if(restore?.project===project&&restore.site===site) {
            const metric=restore.metric;
            restore=undefined;
            const row=Array.from(root.querySelectorAll<HTMLElement>('[data-operation-metric]')).find(el=>el.dataset.operationMetric===metric);
            if(row) {
                row.focus({preventScroll:true});
                row.scrollIntoView({block:'nearest'});
            }
        }
        function edited(except?:Element|null) {
            return Array.from(root.querySelectorAll<HTMLInputElement|HTMLTextAreaElement|HTMLSelectElement>(
                'textarea, [data-op-field], [data-op-manual] input:enabled'
            )).some(field=>!!field.value && !except?.contains(field));
        }
        const suggestion = seo.receive(root,edited,error);
        const stale = () => !sameScope() || (suggestion && !suggestion.current());
        root.addEventListener('input', event => {
            const field = event.target;
            if (!(field instanceof HTMLElement)) return;
            const preview = field.closest<HTMLElement>('.aop-preview');
            if (!preview) return;
            if (field instanceof HTMLInputElement || field instanceof HTMLTextAreaElement) field.setCustomValidity('');
            if (field instanceof HTMLSelectElement) {
                const manual = field.closest('.aop-identity')?.querySelector<HTMLElement>('[data-op-manual]');
                if (manual) {
                    manual.hidden = field.value !== 'manual';
                    manual.querySelector('input')!.disabled = manual.hidden;
                }
            }
            if (field.closest('.aop-identity')) syncOptions(preview);
        }, {signal});
        const notes=root.querySelectorAll<HTMLDetailsElement>('.aop-note');
        notes.forEach(note=>{
            note.addEventListener('toggle',()=>{
                note.querySelector('fieldset')!.disabled=!note.open;
            },{signal});
        });
        const mutations=new WeakMap<HTMLFormElement,{note:string;purpose:string}>();
        root.addEventListener('submit',event=>{
            const form=event.target;
            if(!(form instanceof HTMLFormElement))return;
            const purpose=event.submitter instanceof HTMLButtonElement?event.submitter.value:'';
            const note=purpose==='handled'||purpose==='learn'?form.querySelector('textarea'):undefined;
            if(stale() || !purpose || purpose!=='read' && edited(note)) {
                event.preventDefault();
                event.stopPropagation();
                error(stale() ? 'stale' : 'draft');
                return;
            }
            mutations.set(form,{note:note?.value||'',purpose});
            message.hidden=true;
        },{signal});
        root.addEventListener('write:success',event=>{
            const form=event.target;
            if(!sameScope()||!(form instanceof HTMLFormElement))return;
            refresh({project,site});
            const saved=mutations.get(form);
            if(saved?.purpose==='read') {
                const notice=form.closest<HTMLElement>('[data-op-notice]');
                const status=notice?.querySelector<HTMLElement>('[data-op-read-done]');
                if(notice && status) {
                    notice.dataset.opUnread='no';
                    status.hidden=false;
                    form.hidden=true;
                    notice.querySelector<HTMLButtonElement>('[data-op-jump]')?.focus({preventScroll:true});
                }
                return;
            }
            if(saved && ['learn','forget','reopen','recheck'].includes(saved.purpose)){
                host.querySelector<HTMLButtonElement>('[data-wb-tool-count-refresh]')?.click();
            }
            const note=form.querySelector('textarea');
            if(note&&note.value===saved?.note)note.value='';
            if(edited())return error('draft');
            const metric=form.closest<HTMLElement>('[data-operation-metric]')?.dataset.operationMetric;
            if(metric)restore={project,site,metric};
            if(saved?.purpose==='start')suggestion?.afterStart(metric);
            root.querySelector<HTMLButtonElement>('[data-manager-refresh]')?.click();
        },{signal});
        root.addEventListener('click',event=>{
            const button=event.target instanceof Element?event.target.closest<HTMLButtonElement>('button'):null;
            if(!button||button.disabled)return;
            if(button.dataset.opJump){
                if(stale())return error('stale');
                const row=Array.from(root.querySelectorAll<HTMLElement>('[data-operation-metric]')).find(el=>el.dataset.operationMetric===button.dataset.opJump);
                if(!row)return error('stale');
                row.focus({preventScroll:true});
                row.scrollIntoView({block:'start'});
                return;
            }
            const tools=button.hasAttribute('data-op-tools');
            const schedule=button.hasAttribute('data-operation-schedule');
            const choose=button.hasAttribute('data-operation-choose');
            const mode=button.dataset.operationAssist;
            const reload=button.hasAttribute('data-manager-refresh');
            if(!tools&&!schedule&&!choose&&!mode&&!reload)return;
            const preview=mode==='preview'?button.closest<HTMLElement>('.aop-preview'):null;
            if(stale() || edited(preview)){
                event.preventDefault();
                event.stopPropagation();
                return error(stale() ? 'stale' : 'draft');
            }
            if(reload)return;
            event.stopPropagation();
            if(tools) {
                const manager = host.querySelector<HTMLButtonElement>('[data-wb-manage="tools"]');
                if (!manager || manager.disabled) return error('busy');
                ui.closeDrawer?.({immediate:true});
                manager.click();
                return;
            }
            const reason=app.check(choose?'choose':schedule?'schedule':preview?'preview':'assist');
            if(reason)return error(reason);
            if(choose){
                ui.closeDrawer?.({immediate:true});
                app.choose();
                return;
            }
            const row=button.closest<HTMLElement>('[data-operation-metric]');
            const label=row?.querySelector<HTMLElement>('[data-operation-name]')?.innerText.trim()||'';
            let prompt=button.dataset.prompt;
            if(!prompt||!project)return;
            if(schedule) {
                ui.closeDrawer?.({immediate:true});
                app.schedule(label?label+'\n'+prompt:prompt,button.dataset.operationSchedule==='proactive'?'proactive':'operations');
                return;
            }
            const meta=button.closest<HTMLElement>('[data-operation-id]');
            const operationId=meta?.dataset.operationId;
            const operationVersion=Number(meta?.dataset.operationVersion);
            if(!label||!operationId||!Number.isSafeInteger(operationVersion)||operationVersion<1||(mode!=='plan'&&mode!=='preview'))return error('stale');
            const binding:Binding={operationId,operationVersion,operationMode:mode};
            const expert=meta?.querySelector<HTMLSelectElement>('[data-op-expert]');
            let title=label;
            if (mode==='plan' && expert?.value) {
                binding.operationExpert=expert.value;
                title+=' · '+expert.selectedOptions[0].text;
            }
            if (mode==='preview') {
                if (!preview) return error('stale');
                const summary=bindPreview(preview,binding,prompt);
                if (!summary) return;
                prompt=summary;
            }
            ui.closeDrawer?.({immediate:true});
            app.assist({project,site,label:title,prompt:title+'\n'+prompt,binding});
        },{signal});
    });
    // 刷新带有抽屉地址的工作台时，公共抽屉可能先于按需工作台脚本完成挂载。
    const restored=document.querySelector<HTMLElement>('[data-drawer-body] [data-wb-operations]');
    if(restored)ui.scan?.(restored);
    return {refresh,pause,appendSuggestion:seo.append};
}

// 只在所有修改字段都能明确展示时折叠原始参数，新增或未知参数仍按原文核对。
function draftKind(path: string, diff: Record<string,unknown>): string {
    const text = (v: unknown) => typeof v === 'string' && !!v.trim();
    if (!text(diff.projectId)) return '';
    const size = Object.keys(diff).length;
    if (path === '/api/v1/discounts/drafts' && size === 4 && text(diff.name) &&
        typeof diff.firstOrder === 'boolean' && typeof diff.percentOff === 'number' &&
        Number.isInteger(diff.percentOff) && diff.percentOff >= 1 && diff.percentOff <= 99) return 'discount';
    if (path === '/api/v1/purchase/drafts' && size === 9 && text(diff.code) && text(diff.sourceId) &&
        text(diff.warehouseId) && text(diff.skuCode) && text(diff.currency) && text(diff.unitPrice) &&
        typeof diff.quantity === 'number' && Number.isSafeInteger(diff.quantity) && diff.quantity > 0 &&
        typeof diff.remark === 'string') return 'purchase';
    if (path !== '/api/v1/products/draft-copy' || size !== 6 || !text(diff.productId) ||
        !text(diff.name) || !text(diff.revision)) return '';
    const {before,after} = diff;
    if (!record(before) || !record(after)) return '';
    const matches = (...keys: string[]) => [before,after].every(obj =>
        Object.keys(obj).length === keys.length && keys.every(key => typeof obj[key] === 'string'));
    if (matches('subtitle')) return 'product';
    return matches('seoTitle','seoDescription') ? 'seo' : '';
}

export function appendDraftCard(host: HTMLElement, box: HTMLElement, card: ActionCard, projects: HTMLSelectElement|null): boolean {
    const diff = card.diffPreview;
    if (card.method !== 'POST' || !record(diff)) return false;
    const kind = draftKind(card.path, diff);
    const template = host.querySelector<HTMLTemplateElement>('template[data-wb-draft]');
    if (!kind || !template) return false;
    const fragment = template.content.cloneNode(true) as DocumentFragment;
    fragment.querySelectorAll<HTMLElement>('[data-draft-only]').forEach(el => {
        if (!el.dataset.draftOnly?.split(' ').includes(kind)) el.remove();
    });
    const project = Array.from(projects?.options || []).find(option => option.value === diff.projectId);
    fragment.querySelector('[data-project-name]')!.textContent = project?.textContent || '';
    fragment.querySelectorAll<HTMLElement>('[data-draft-key]').forEach(el => {
        const [key,field] = el.dataset.draftKey!.split('.');
        const value = diff[key];
        const item = field && record(value) ? value[field] : value;
        el.textContent = item === '' ? '—' : String(item);
    });
    if (kind === 'discount') fragment.querySelector(diff.firstOrder ? '[data-all]' : '[data-first]')!.remove();
    if (kind === 'purchase') fragment.querySelector('[data-draft-summary]')!.textContent = card.summary || '';
    fragment.querySelector('pre')!.textContent = JSON.stringify(diff, null, 2);
    box.append(fragment);
    return true;
}
