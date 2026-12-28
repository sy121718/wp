import { documentTools } from './resources';
import { renderMarkdownInto } from './markdown';
import type { WorkbenchWorkflowStep } from '../ui/browser-contracts.generated';

export type Workflow = 'operations' | 'seo' | 'reference';
export function isWorkflow(value: unknown): value is Workflow {
    return value === 'operations' || value === 'seo' || value === 'reference';
}

type ReportOptions = {
    csv: string;
    hasProjects:()=>boolean;
    project: () => { id: string; name: string; task: string; version: number } | undefined;
    name: (workflow: string) => string;
    prepare: (input: string, retry?: Workflow) => boolean;
    schedule: (button: HTMLButtonElement, input: string, workflow: Workflow) => void;
};

// 同一轮的实时步骤和历史回放共用渲染逻辑。来源与状态仅取自已验证的服务端事件。
export function bindReports(host: HTMLElement, options: ReportOptions) {
    const roleNames = new Map(Array.from(host.querySelectorAll<HTMLOptionElement>('[data-wb-specialist] option'), option => [option.value, option.text]));
    const stepTemplate = host.querySelector<HTMLTemplateElement>('template[data-wb-step]');
    const progressTemplate = host.querySelector<HTMLTemplateElement>('template[data-wb-progress]');
    const actionTemplate = host.querySelector<HTMLTemplateElement>('template[data-wb-report-tools]');
    const reader = host.querySelector<HTMLDialogElement>('[data-wb-reader]');
    const body = reader?.querySelector<HTMLElement>('.ai-wb-reader-body');
    const footer = reader?.querySelector('footer');
    const readerTools = footer?.querySelector('[data-wb-reader-tools]');
    const saveButton = footer?.querySelector<HTMLButtonElement>('[data-wb-save-open]');
    const saveTemplate = host.querySelector<HTMLTemplateElement>('template[data-wb-save-template]');
    const canSave = !!saveTemplate?.content.querySelector('form[data-write]');
    function close() {
        reader?.close();
        body?.replaceChildren();
        readerTools?.replaceChildren();
        if (saveButton) {
            saveButton.hidden = true;
            saveButton.onclick = null;
        }
    }
    reader?.querySelector('[data-wb-close-reader]')?.addEventListener('click', close);

    function interrupt(scope: ParentNode) {
        scope.querySelectorAll<HTMLElement>('[data-step-status="running"]').forEach(row => {
            const label = row.querySelector<HTMLElement>('[data-step-state]')!;
            row.dataset.stepStatus = 'stopped';
            label.textContent = label.dataset.stopped || '';
        });
    }

    function start(parent: HTMLElement, question: string) {
        let progress: HTMLDetailsElement | undefined;
        const rows = new Map<string, HTMLElement>();
        let workflow = '';
        function update(step: WorkbenchWorkflowStep) {
            if (!progressTemplate || !stepTemplate) return;
            if (!workflow || isWorkflow(step.workflow)) workflow = step.workflow;
            if (!progress) {
                progress = progressTemplate.content.firstElementChild!.cloneNode(true) as HTMLDetailsElement;
                parent.append(progress);
            }
            progress.querySelector('[data-wb-progress-name]')!.textContent = options.name(workflow) ||
                host.querySelector('[data-wb-skill-open]')?.textContent || '';
            const key = step.runId + '/' + step.source;
            let row = rows.get(key);
            if (!row) {
                row = stepTemplate.content.firstElementChild!.cloneNode(true) as HTMLElement;
                row.dataset.stepSource = step.source;
                const name = row.querySelector<HTMLElement>('[data-step-name]')!;
                name.textContent = roleNames.get(step.source) || name.getAttribute('data-' + step.source) || step.source;
                rows.set(key, row);
                progress.querySelector('ol')!.append(row);
            }
            const status = row.querySelector<HTMLElement>('[data-step-state]')!;
            status.textContent = status.getAttribute('data-' + step.status) || step.status;
            row.dataset.stepStatus = step.status;
        }
        function finish(target: HTMLElement, answer: string, failed = false) {
            if (!progress || !actionTemplate) return;
            if (failed) interrupt(progress);
            const flow = isWorkflow(workflow) ? workflow : undefined;
            const retry = !!flow && (failed || !!progress.querySelector('[data-step-status="failed"]'));
            const final = !!answer.trim() && !failed;
            if (!final && !retry) return;
            const panel = progress;
            let saved = false;
            function tools(inReader: boolean) {
                const controls = actionTemplate!.content.firstElementChild!.cloneNode(true) as HTMLElement;
                const message = controls.querySelector<HTMLElement>('[data-wb-action-message]')!;
                const read = controls.querySelector<HTMLButtonElement>('[data-wb-read]')!;
                const copy = controls.querySelector<HTMLButtonElement>('[data-wb-copy]')!;
                const download = controls.querySelector<HTMLButtonElement>('[data-wb-download]')!;
                const next = controls.querySelector<HTMLButtonElement>('[data-wb-next]')!;
                const schedule = controls.querySelector<HTMLButtonElement>('[data-wb-manage="schedule"]')!;
                const operations=controls.querySelector<HTMLButtonElement>('[data-wb-manage="operations"]');
                if(!options.hasProjects() || inReader || !final || (flow !== 'operations' && flow !== 'seo' && workflow !== 'team')) operations?.remove();
                const again = controls.querySelector<HTMLButtonElement>('[data-wb-retry-flow]')!;
                read.hidden = inReader || !final;
                copy.hidden = download.hidden = !final;
                next.hidden = inReader || !final || (flow !== 'seo' && flow !== 'reference');
                schedule.hidden = inReader || !final || (flow !== 'operations' && flow !== 'seo');
                again.hidden = inReader || !retry;
                if (inReader) {
                    next.remove();
                    schedule.remove();
                    again.remove();
                }
                read.addEventListener('click', () => {
                    if (!reader || !body || !footer || !readerTools) return;
                    const title = document.createElement('h2');
                    title.textContent = question;
                    const content = document.createElement('article');
                    content.className = 'ai-wb-answer';
                    renderMarkdownInto(content, answer, options.csv);
                    body.replaceChildren(title, panel.cloneNode(true), content);
                    documentTools(host,content,answer);
                    footer.hidden = false;
                    readerTools.replaceChildren(tools(true));
                    const project = options.project();
                    if (saveButton) saveButton.hidden = !canSave || !project || !flow || saved;
                    if (canSave && project && saveButton && saveTemplate && !saved && flow) {
                        const editor = saveTemplate.content.firstElementChild!.cloneNode(true) as HTMLElement;
                        const form = editor.querySelector('form')!;
                        const name = form.querySelector<HTMLInputElement>('[name=title]')!;
                        const text = form.querySelector<HTMLTextAreaElement>('[name=content]')!;
                        const scope = form.querySelector<HTMLInputElement>('[name=project]')!;
                        const stale = form.querySelector<HTMLElement>('[data-wb-stale]')!;
                        const fields = form.querySelector('fieldset')!;
                        editor.querySelector('[data-wb-save-name]')!.textContent = project.name;
                        scope.value = project.id;
                        const personal=editor.querySelector<HTMLElement>('[data-save-personal]');
                        const shared=editor.querySelector<HTMLElement>('[data-save-shared]');
                        if (personal) personal.hidden=!!project.id;
                        if (shared) shared.hidden=!project.id;
                        name.value = question.slice(0, name.maxLength);
                        text.value = answer;
                        const valid = () => {
                            const current = options.project();
                            return reader?.open && read.isConnected && form.isConnected && !saved && scope.value === project.id &&
                                current?.id === project.id && current.task === project.task && current.version === project.version;
                        };
                        form.addEventListener('submit', event => {
                            if (valid() && !editor.hidden) return;
                            event.preventDefault();
                            stale.hidden = false;
                            fields.disabled = true;
                        });
                        form.addEventListener('write:success', () => {
                            if (!valid()) return;
                            fields.disabled = saved = true;
                            saveButton.hidden = true;
                        });
                        const original = document.createElement('div');
                        original.append(...Array.from(body.childNodes));
                        body.replaceChildren(original, editor);
                        saveButton.onclick = () => {
                            original.hidden = footer.hidden = true;
                            editor.hidden = false;
                            body.scrollTop = 0;
                            name.focus();
                        };
                        editor.querySelector('[data-wb-back-report]')?.addEventListener('click', () => {
                            original.hidden = footer.hidden = false;
                            editor.hidden = true;
                            body.scrollTop = 0;
                            body.focus();
                        });
                    }
                    reader.showModal();
                    body.scrollTop = 0;
                });
                copy.addEventListener('click', async () => {
                    try {
                        await navigator.clipboard.writeText(answer);
                        message.textContent = copy.dataset.done || '';
                    } catch {
                        message.textContent = copy.dataset.error || '';
                    }
                });
                download.addEventListener('click', () => {
                    const url = URL.createObjectURL(new Blob([answer], {type:'text/markdown;charset=utf-8'}));
                    const link = document.createElement('a');
                    link.href = url;
                    link.download = 'report-' + (flow || 'team') + '.md';
                    link.click();
                    window.setTimeout(() => URL.revokeObjectURL(url), 1000);
                });
                if (flow) {
                    next.addEventListener('click', () => {
                        const prompt = next.dataset[flow];
                        if (prompt) message.textContent = (options.prepare(prompt) ? next.dataset.continue : message.dataset.busy) || '';
                    });
                    again.addEventListener('click', () => {
                        if (!options.prepare(question, flow)) message.textContent = message.dataset.busy || '';
                    });
                    if (!schedule.hidden) options.schedule(schedule, question, flow);
                }
                return controls;
            }
            target.append(tools(false));
        }
        return { update, finish };
    }
    return { start, close, interrupt };
}
