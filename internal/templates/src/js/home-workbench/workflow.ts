import { isWorkflow, type Workflow } from './reports';

export function bindWorkflows(host: HTMLElement, input: HTMLTextAreaElement | null, project: HTMLSelectElement | null, options: {
    pickImage(): void;
    modeChanged(): void;
}) {
    const choices = Array.from(host.querySelectorAll<HTMLButtonElement>('[data-wb-workflow]'));
    const panel = host.querySelector<HTMLElement>('[data-wb-flow-editor]');
    const caption = panel?.querySelector<HTMLElement>('[data-wb-flow-caption]');
    const example = panel?.querySelector<HTMLButtonElement>('[data-wb-example]');
    const screenshot = panel?.querySelector<HTMLButtonElement>('[data-wb-shot]');
    const hint = host.querySelector<HTMLElement>('[data-wb-flow-error]');
    const info=host.querySelector<HTMLElement>('[data-wb-flow-scope]');
    const placeholder = input?.placeholder || '';
    let current: Workflow | undefined;
    function choice(value?: string) {
        return choices.find(btn => btn.dataset.wbWorkflow === value);
    }
    function name(value: string) {
        const label = value === 'team' ? host.querySelector('[data-wb-assist="team"]') : choice(value)?.querySelector('strong');
        return label?.textContent || '';
    }
    function error(key?: string) {
        if (hint) {
            hint.hidden = !key;
            hint.textContent = key ? hint.dataset[key] || '' : '';
        }
    }
    function select(value?: Workflow) {
        current = value;
        const active = choice(current);
        choices.forEach(button => button.setAttribute('aria-pressed', String(button === active)));
        if (panel) panel.hidden = !active;
        if (example) example.hidden = !!input?.value.trim();
        if (caption) caption.textContent = current ? name(current) : '';
        if (screenshot) screenshot.hidden = current !== 'reference';
        if (input) input.placeholder = active?.dataset.placeholder || placeholder;
        error();
        explainScope();
        options.modeChanged();
    }
    function explainScope() {
        if (!info) return;
        info.hidden=!!project?.value || (current!=='operations' && current!=='seo');
        info.textContent=(project && project.options.length>1 ? info.dataset.project : info.dataset.unavailable)||'';
    }
    choices.forEach(button => button.addEventListener('click', () => {
        const value = button.dataset.wbWorkflow;
        if (!isWorkflow(value)) return;
        select(value === current ? undefined : value);
        input?.focus();
    }));
    example?.addEventListener('click', () => {
        if (!input) return;
        if (input.value.trim()) {
            input.focus();
            return;
        }
        input.value = choice(current)?.dataset.wbPrompt || '';
        input.focus();
        input.dispatchEvent(new Event('input', {bubbles: true}));
    });
    screenshot?.addEventListener('click', options.pickImage);
    panel?.querySelector('[data-wb-exit-flow]')?.addEventListener('click', () => {
        select();
        input?.focus();
    });
    input?.addEventListener('input', () => {
        error();
        if (example) example.hidden = !!input.value.trim();
    });
    project?.addEventListener('change', () => error());
    function validate(goal: string, hasImages: boolean) {
        if (current === 'reference' && !hasImages && !/https:\/\/\S+/.test(goal)) {
            error('reference');
            input?.focus();
            return false;
        }
        if (!goal) {
            error('goal');
            input?.focus();
            return false;
        }
        error();
        return true;
    }
    return {name, select, validate, explainScope, current: () => current};
}
