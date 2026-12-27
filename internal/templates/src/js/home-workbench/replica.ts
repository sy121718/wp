import {isBootstrap, isReplica, responseData} from './protocol';
import type {WorkbenchReplicaResp} from '../ui/application-json.generated';

import type {LocalSnapshot} from './snapshot';
import type {BrowserLink} from './browser';

interface ReplicaHost {
    localBrowser:BrowserLink;
    bootstrapURL: string;
    pageToken: () => string;
    mode: () => string;
    closePopovers: () => void;
    present: (result: WorkbenchReplicaResp, project: string, site: string, report: HTMLElement) => void;
}

function renderComparison(host: HTMLElement, data: WorkbenchReplicaResp, target: string) {
    const template = host.querySelector<HTMLTemplateElement>('[data-wb-replica-result]')!;
    const report = template.content.firstElementChild!.cloneNode(true) as HTMLElement;
    const field = (name: string) => report.querySelector<HTMLElement>('[data-rep-' + name + ']')!;
    field('target').textContent = target;
    field('sections').textContent = String(data.sections);
    for (const [list, rows] of [[field('fixes'), data.corrections], [field('notes'), data.limitations]] as const) {
        if (!rows?.length) continue;
        list.parentElement!.hidden = false;
        const words = list.dataset;
        const facts = new Map([
            ['frameMismatch', words.frameMismatch], ['clipped', words.clipped], ['imageMissing', words.imageMissing],
            ['backgroundZoomInferred', words.backgroundZoomInferred], ['revisionFailed', words.revisionFailed], ['keptFirst', words.keptFirst], ['resized', words.resized],
        ]);
        // 只使用当前列表声明的取词，不输出未知码或服务端原文。
        const messages = new Set(rows.map(code => facts.get(code) || words.unknown));
        for (const text of messages) {
            const item = document.createElement('li');
            item.textContent = text || '';
            list.append(item);
        }
    }
    const switches = report.querySelectorAll<HTMLButtonElement>('[data-rep-view]');
    function show(view: 'desktop'|'mobile') {
        const comparison = data[view];
        report.dataset.view = view;
        report.querySelector('.wb-rep-pair')?.scrollTo(0,0);
        for (const button of switches) button.setAttribute('aria-pressed', String(button.dataset.repView === view));
        (field('original') as HTMLImageElement).src = comparison.originalPreview;
        (field('draft') as HTMLImageElement).src = comparison.draftPreview;
        field('change').textContent = comparison.changedPct.toFixed(2) + '%';
        field('error').textContent = comparison.initialError.toFixed(2) + '% → ' + comparison.meanError.toFixed(2) + '%';
    }
    switches.forEach(button => button.addEventListener('click', () => show(button.dataset.repView === 'mobile' ? 'mobile' : 'desktop')));
    show('desktop');
    return report;
}

export function bindReplica(host: HTMLElement, app: ReplicaHost) {
    const dialog = host.querySelector<HTMLDialogElement>('[data-wb-replica]');
    if (!dialog) return;
    const form = dialog.querySelector<HTMLFormElement>('form')!;
    const fields = form.querySelector('fieldset')!;
    const submit = dialog.querySelector<HTMLButtonElement>('[data-replica-submit]')!;
    const status = form.querySelector<HTMLElement>('[data-replica-status]')!;
    const readonly = form.querySelector<HTMLElement>('[data-replica-readonly]')!;
    const project = form.querySelector<HTMLSelectElement>('[name="projectId"]')!;
    const site = form.querySelector<HTMLSelectElement>('[name="siteId"]')!;
    const files = form.querySelector<HTMLDetailsElement>('.wb-rep-files')!;
    const input = (name: string) => form.querySelector<HTMLInputElement>('[name="' + name + '"]')!;
    const notice=form.querySelector<HTMLElement>('[data-replica-bound]')!;
    let bound:LocalSnapshot|undefined;
    let active: AbortController | undefined;
    function reset(){
        bound=undefined;
        notice.hidden=true;
        input('url').readOnly=project.disabled=input('snapshot').disabled=input('mobileSnapshot').disabled=false;
        form.reset();
    }
    function message(text?: string, error = false) {
        status.textContent = text || '';
        status.hidden = !text;
        status.classList.toggle('form-error', error);
        if (text) status.scrollIntoView({block:'nearest'});
    }
    function close() {
        active?.abort();
        active = undefined;
        form.removeAttribute('aria-busy');
        fields.disabled = false;
        reset();
        dialog!.close();
    }
    app.localBrowser.snapshot.onRemove(()=>{
        if(!bound||!dialog.open)return;
        bound=undefined;
        active?.abort();
        active=undefined;
        form.removeAttribute('aria-busy');
        fields.disabled=false;
        input('snapshot').value='';
        input('url').value='';
        submit.disabled=true;
        notice.hidden=true;
        message(form.dataset.stale,true);
    });
    dialog.querySelectorAll('[data-replica-close]').forEach(button => button.addEventListener('click',close));
    dialog.addEventListener('cancel', close);
    host.querySelectorAll<HTMLButtonElement>('[data-wb-replica-open]').forEach(button => button.addEventListener('click', () => {
        if (button.disabled || dialog.open) return;
        const fromExtension=button.hasAttribute('data-wb-snapshot-apply');
        const source=fromExtension?app.localBrowser.snapshot.current():undefined;
        if(fromExtension&&!source)return;
        app.closePopovers();
        reset();
        files.open = false;
        message();
        // 操作新任务时独立选择范围。尚未完成预演前，不改变当前对话。
        for (const [select, selector] of [[project,'[data-wb-project-select]'],[site,'[data-wb-site-select]']] as const) {
            const source = host.querySelector<HTMLSelectElement>(selector)!;
            select.length = 1;
            for (const item of source.options) if (item.value) select.add(new Option(item.text, item.value));
            select.value = source.value;
        }
        site.disabled = !project.value;
        if (source) {
            if(source.project!==project.value||source.site!==site.value)return;
            bound=source;
            notice.hidden=false;
            input('url').value=source.url;
            input('url').readOnly=true;
            const transfer=new DataTransfer();
            transfer.items.add(source.file);
            input('snapshot').files=transfer.files;
            input('snapshot').disabled=input('mobileSnapshot').disabled=true;
            files.open=true;
            project.disabled=!!source.project;
            site.disabled=!!source.site||!project.value;
        }
        readonly.hidden = app.mode() !== 'readonly';
        submit.disabled = !readonly.hidden;
        input('executionMode').value = app.mode();
        dialog.showModal();
        if(!source)input('url').focus();
        else if(!project.value)project.focus();
        else input('path').focus();
    }));
    project.addEventListener('change', async () => {
        if(input('url').readOnly && !bound)return;
        active?.abort();
        site.length = 1;
        site.disabled = true;
        message();
        if (!project.value) return;
        const request = active = new AbortController();
        submit.disabled = true;
        const url = new URL(app.bootstrapURL,location.origin);
        url.searchParams.set('projectId',project.value);
        try {
            const scope = await responseData(await fetch(url,{credentials:'same-origin',redirect:'error',cache:'no-store',signal:request.signal}));
            if (request.signal.aborted) return;
            if (!isBootstrap(scope) || !scope.projects?.some(p => p.id === project.value)) throw new Error('scope');
            for (const item of scope.sites || []) site.add(new Option(item.name,item.id));
            site.disabled = false;
            submit.disabled = !readonly.hidden;
        } catch {
            if (!request.signal.aborted) message(form.dataset.error,true);
        } finally {
            if (active === request) active = undefined;
        }
    });
    form.addEventListener('submit', async event => {
        event.preventDefault();
        if (active || submit.disabled || !dialog.open || app.mode() !== input('executionMode').value || !readonly.hidden) return;
        const desktop = input('snapshot').files?.[0], mobile = input('mobileSnapshot').files?.[0];
        if(bound && (app.localBrowser.snapshot.current()!==bound || input('url').value!==bound.url ||
            (bound.project && project.value!==bound.project) || (bound.site && site.value!==bound.site) ||
            bound.file!==desktop || mobile))return message(form.dataset.stale,true);
        if ((desktop?.size || 0) + (mobile?.size || 0) > 12 * 1024 * 1024) {
            files.open = true;
            return message(form.dataset.tooBig,true);
        }
        if (mobile && (!desktop || ![desktop,mobile].every(f => /\.mht(ml)?$/i.test(f.name)))) {
            files.open = true;
            return message(form.dataset.pair,true);
        }
        const body = new FormData(form);
        if(bound){
            body.set('projectId',project.value);
            body.set('siteId',site.value);
            body.set('snapshot',bound.file);
        }
        if (!desktop) body.delete('snapshot');
        if (!mobile) body.delete('mobileSnapshot');
        const request = active = new AbortController();
        const browserTurn=app.localBrowser.start(project.value,site.value,true,false,request.signal);
        if(!browserTurn) {
            active=undefined;
            return message(form.dataset.connection,true);
        }
        body.set('browserKey',browserTurn.key);
        fields.disabled = submit.disabled = true;
        form.setAttribute('aria-busy','true');
        message(form.dataset.loading);
        let failure = form.dataset.error;
        try {
            const upload = fetch(form.action,{method:'POST',body,credentials:'same-origin',redirect:'error',signal:request.signal,
                headers:{'X-CSRF-Token':app.pageToken()}});
            browserTurn.poll();
            const response=await upload;
            if (!response.ok && response.headers.get('Content-Type')?.includes('application/json')) {
                const problem: unknown = await response.json();
                if (problem && typeof problem === 'object' && 'code' in problem && problem.code === response.status &&
                    'message' in problem && typeof problem.message === 'string' && problem.message) failure = problem.message;
                throw new Error('preview');
            }
            const result = await responseData(response);
            if (request.signal.aborted || !dialog.open || !host.isConnected || host.dataset.activeTab !== 'ai') return;
            if (!isReplica(result,project.value,site.value)) throw new Error('replica');
            const scope = result.actionConfirm.diffPreview;
            const siteName = Array.from(site.options).find(option => option.value === scope.siteId)?.text || scope.siteId;
            const target = [project.selectedOptions[0]?.text, siteName, scope.draftPath].join('  ·  ');
            const report = renderComparison(host, result, target);
            dialog.close();
            if(bound)app.localBrowser.snapshot.clear();
            app.present(result, project.value, scope.siteId, report);
            reset();
        } catch {
            if (!request.signal.aborted) {
                if (!desktop) files.open = true;
                message(failure,true);
            }
        } finally {
            browserTurn.close();
            if (active === request) {
                active = undefined;
                fields.disabled = submit.disabled = false;
                form.removeAttribute('aria-busy');
            }
        }
    });
    return () => {
        if (dialog.open) close();
    };
}
