import { bindSkillFields, isAnalysisKey } from '../ui/ai-skill';
import type { WorkbenchSkillItem } from '../ui/browser-contracts.generated';

export function bindSkills(host: HTMLElement, goal: HTMLTextAreaElement | null, options: {
    changed():void;
    choose():void;
    closePopovers():void;
}) {
    const dialog = host.querySelector<HTMLDialogElement>('[data-wb-skill-dialog]');
    const edit = host.querySelector<HTMLElement>('[data-wb-skill-edit]');
    const list = host.querySelector<HTMLElement>('[data-wb-skill-list]');
    const empty = host.querySelector<HTMLElement>('[data-wb-skill-empty]');
    const link = host.querySelector<HTMLAnchorElement>('[data-wb-skill-link]');
    const error = host.querySelector<HTMLElement>('[data-wb-skill-error]');
    const editor = dialog && goal && bindSkillFields(dialog, goal);
    const params = new URLSearchParams(location.search);
    const intent = host.querySelector<HTMLAnchorElement>('[data-repo-intent]');
    let currentProject = '';
    function suggestRepository() {
        if (!intent) return;
        const text = goal?.value || '';
        const url = text.match(/https:\/\/github\.com\/[A-Za-z0-9_.-]+\/[A-Za-z0-9_.-]+(?:\/(?:tree|blob)\/[A-Za-z0-9_./-]+)?(?=$|[\s，。！!）)])/i)?.[0];
        intent.hidden = !url || !/(导入|安装|引入|import|install)/i.test(text) || /(不要|不想|禁止|don't|do not)\s*(导入|安装|引入|import|install)/i.test(text);
        const dest = new URL(intent.href);
        dest.search = '';
        if (!intent.hidden && url) {
            if (currentProject) dest.searchParams.set('project', currentProject);
            dest.searchParams.set('repository', url);
        }
        intent.href = dest.href;
    }
    goal?.addEventListener('input', suggestRepository);
    let requested = !params.has('task') ? params.get('skill') || '' : '';
    let key = '';
    let title = '';
    let allowed = new Set<string>();
    function warn(reason?: string) {
        if (!error) return;
        error.textContent = reason ? error.dataset[reason] || '' : '';
        error.hidden = !reason;
    }
    function open() {
        if (!dialog || key.startsWith('repo_') || !isAnalysisKey(key) || !allowed.has(key) || dialog.open) return;
        void ((window as WBUIGlobalHost).WBUI as WBUIRuntime).loadStylesheet('/static/css/ai-skill.css');
        options.closePopovers();
        dialog.showModal();
        dialog.querySelector('.ai-wb-reader-body')?.scrollTo(0,0);
    }
    function select(value = '', name = '') {
        key = value;
        title = name;
        editor?.select(key);
        if (edit) edit.hidden = key.startsWith('repo_') || !isAnalysisKey(key) || !allowed.has(key);
        warn(key && !allowed.has(key) ? 'missing' : undefined);
        if (!value) dialog?.close();
        options.changed();
    }
    dialog?.querySelectorAll('[data-wb-skill-close]').forEach(button => button.addEventListener('click', () => {
        dialog.close();
        goal?.focus();
    }));
    dialog?.querySelector('[data-wb-skill-clear]')?.addEventListener('click', () => editor?.clear());
    host.querySelector('[data-wb-skill-edit-btn]')?.addEventListener('click', open);
    host.querySelector('[data-wb-skill-open]')?.addEventListener('click', event => {
        event.stopPropagation();
        options.choose();
    });
    function render(items: WorkbenchSkillItem[], project: string, site: string) {
        currentProject = project;
        suggestRepository();
        if (!list) return;
        list.replaceChildren();
        allowed = new Set(items.map(item => item.key));
        if (empty) {
            empty.hidden = items.length > 0;
            empty.textContent = (project ? empty.dataset.empty : empty.dataset.pick) || '';
        }
        if (link) {
            const url = new URL(link.href);
            if (project) url.searchParams.set('project',project);
            else url.searchParams.delete('project');
            link.href = url.href;
            link.hidden = !!site;
        }
        items.forEach(item => {
            const button = document.createElement('button');
            button.type = 'button';
            button.className = 'ai-wb-skill-item';
            button.dataset.skillKey = item.key;
            const name = document.createElement('strong');
            name.textContent = item.name;
            const code = document.createElement('span');
            code.className = 'text-mute text-sm';
            code.textContent = '/' + item.key;
            button.append(name,code);
            button.addEventListener('click', () => {
                options.closePopovers();
                if (goal?.value.trim() === '/') goal.value = '';
                select(item.key,item.name);
                if (isAnalysisKey(key) && !key.startsWith('repo_')) open();
                else goal?.focus();
            });
            list.append(button);
        });
        if (requested && (isAnalysisKey(requested) || requested === "knowledge_search")) {
            select(requested,items.find(item => item.key === requested)?.name);
            requested = '';
            const url = new URL(location.href);
            url.searchParams.delete('skill');
            history.replaceState(history.state,'',url);
        } else if (key) select(key,title);
    }
    function input(text: string, file?: string) {
        if (key && !allowed.has(key)) {
            warn('missing');
            return null;
        }
        if (!isAnalysisKey(key)) return undefined;
        if (!editor || Array.from(text).length > 12000 || (file && Array.from(file).length > 12000)) {
            warn('limit');
            return null;
        }
        warn();
        const value = editor.encode(file);
        if (!value) open();
        return value;
    }
    return { render, input, clear: () => select(), key: () => key, title: () => title || key,
        native: () => isAnalysisKey(key), audit: () => key === 'content_auditor', available: () => !key || allowed.has(key) };
}
