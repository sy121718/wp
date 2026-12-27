import type { AnalysisInput } from './application-json.generated';

const analysisKeys = ['seo_keyword_research', 'seo_content_gap', 'content_brief_writer', 'content_auditor', 'seo_serp_geo_analyzer', 'page_design', 'on_page_seo_checker'];
export function isAnalysisKey(value: string) {
    return analysisKeys.includes(value) || /^repo_[a-f0-9]{24}$/.test(value);
}

type Control = HTMLInputElement | HTMLTextAreaElement;

// 管理页和工作台使用相同字段。正文、指标和来源只在用户运行时提交，不进浏览器持久存储。
export function bindSkillFields(root: HTMLElement, goal: HTMLTextAreaElement) {
    const editor = root.querySelector<HTMLElement>('[data-skill-fields]')!;
    const controls = Array.from(editor.querySelectorAll<Control>('[data-skill-field]'));
    const groups = Array.from(editor.querySelectorAll<HTMLDetailsElement>('[data-skill-group]'));
    const guides = Array.from(editor.querySelectorAll<HTMLElement>('[data-skill-guide]'));
    const error = editor.querySelector<HTMLElement>('[data-skill-error]')!;
    const example = editor.querySelector<HTMLButtonElement>('[data-skill-example]')!;
    let key = '';
    function message(value = '') {
        error.hidden = !value;
        error.textContent = value;
        if (value) error.scrollIntoView({block:'nearest'});
    }
    editor.addEventListener('input', () => message());
    function update(group: HTMLDetailsElement) {
        const size = group.querySelectorAll('fieldset').length;
        group.querySelector('[data-count]')!.textContent = size ? String(size) : '';
        group.querySelector<HTMLButtonElement>('[data-add]')!.disabled = size >= Number(group.dataset.max);
    }
    function add(group: HTMLDetailsElement, demo = false) {
        const row = group.querySelector('template')!.content.firstElementChild!.cloneNode(true) as HTMLFieldSetElement;
        group.querySelector('[data-rows]')!.append(row);
        row.querySelector('[data-remove]')!.addEventListener('click', () => {
            row.remove();
            update(group);
            message();
            group.querySelector<HTMLButtonElement>('[data-add]')!.focus();
        });
        update(group);
        if (demo) row.querySelectorAll<Control>('[data-example]').forEach(el => {el.value = el.dataset.example || '';});
        else row.querySelector<Control>('[data-part]')?.focus();
    }
    groups.forEach(group => {
        group.querySelector('[data-add]')!.addEventListener('click', () => add(group));
    });
    function clear() {
        controls.forEach(el => {el.value = '';});
        groups.forEach(group => {
            group.querySelector('[data-rows]')!.replaceChildren();
            group.open = false;
            update(group);
        });
        message();
    }
    function select(next: string) {
        if (next !== key) clear();
        key = next;
        const active = analysisKeys.includes(key);
        editor.hidden = !active;
        guides.forEach(el => {el.hidden = el.dataset.skillGuide !== key;});
        groups.forEach(group => {
            const type = group.dataset.skillGroup;
            group.hidden = !active || (type === 'metrics' && key !== 'seo_keyword_research' && key !== 'seo_content_gap')
                || (type === 'serp' && key !== 'seo_serp_geo_analyzer') || (type === 'pages' && key === 'content_auditor');
        });
    }
    example.addEventListener('click', () => {
        if (goal.value.trim() || controls.some(el => el.value.trim()) || editor.querySelector('fieldset')) {
            message(editor.dataset.keep);
            return;
        }
        goal.value = guides.find(g => !g.hidden)?.dataset.goal || '';
        goal.dispatchEvent(new Event('input', {bubbles:true}));
        controls.forEach(el => {
            const html = key === 'on_page_seo_checker' && el.dataset.skillField === 'text';
            el.value = (html ? el.dataset.html : el.dataset.example) || '';
        });
        groups.forEach(group => {
            if (!group.hidden) add(group,true);
        });
        message();
    });

    function encode(fallbackText = ''): string | null {
        const value = (name: string) => controls.find(el => el.dataset.skillField === name)!.value;
        const terms = value('keywords').split(/\r?\n/).map(item => item.trim()).filter(Boolean);
        const result: AnalysisInput = {
            query:goal.value.trim(), limit:0,
            audience:value('audience').trim() || undefined, market:value('market').trim() || undefined,
            text:value('text') || fallbackText || undefined, keywords:terms.length ? terms : undefined,
        };
        const invalid = (field?: HTMLElement, msg = editor.dataset.invalid) => {
            const group = field?.closest('details');
            if (group) group.open = true;
            message(msg);
            field?.focus();
            return null;
        };
        if (terms.length > 60 || terms.some(term => Array.from(term).length > 160)) return invalid(editor.querySelector('[data-skill-field="keywords"]')!);
        for (const group of groups) {
            if (group.hidden) continue;
            for (const row of Array.from(group.querySelectorAll('fieldset'))) {
                const fields = Array.from(row.querySelectorAll<Control>('[data-part]'));
                const bad = fields.find(el => !el.validity.valid || (el.required && !el.value.trim()));
                if (bad) return invalid(bad);
                const text = (part:string) => fields.find(el => el.dataset.part === part)!.value.trim();
                const num = (part:string) => text(part) ? Number(text(part)) : undefined;
                switch (group.dataset.skillGroup) {
                case 'pages':
                    (result.pages ??= []).push({url:text('url'), title:text('title'), coverage:text('coverage') || undefined});
                    break;
                case 'sources':
                    (result.sources ??= []).push({title:text('title'), url:text('url') || undefined, excerpt:text('excerpt')});
                    break;
                case 'serp':
                    (result.serp ??= []).push({title:text('title'), url:text('url'), position:num('position'), snippet:text('snippet') || undefined});
                    break;
                case 'metrics': {
                    const counts = fields.filter(el => el.type === 'number');
                    if (!counts.some(el => el.value)) return invalid(counts[0],editor.dataset.metric);
                    const unsafe = counts.find(el => el.value && el.dataset.part !== 'difficulty' && !Number.isSafeInteger(Number(el.value)));
                    if (unsafe) return invalid(unsafe);
                    (result.metrics ??= []).push({keyword:text('keyword'), source:text('source'), volume:num('volume'),
                        difficulty:num('difficulty'), clicks:num('clicks'), impressions:num('impressions')});
                    break;
                }
                }
            }
        }
        const raw = JSON.stringify(result);
        if (Array.from(raw).length > 32000) return invalid();
        message();
        return raw;
    }
    return {clear, select, encode};
}

if (document.querySelector('[data-skill-run]')) {
    const ui = (window as WBUIGlobalHost).WBUI as WBUIRuntime;
    ui.registerControl<HTMLElement>('[data-skill-run]', 'NativeSkill', (root, signal) => {
        const form = root.querySelector('form')!;
        const choice = form.querySelector<HTMLSelectElement>('[name=skill]')!;
        const goal = form.querySelector<HTMLTextAreaElement>('[data-skill-goal]')!;
        const query = form.querySelector<HTMLElement>('[data-skill-query]')!;
        const params = form.querySelector<HTMLInputElement>('[name=params]')!;
        const submit = form.querySelector<HTMLButtonElement>('[data-skill-submit]')!;
        const result = form.querySelector<HTMLElement>('[data-skill-result]')!;
        const chat = root.querySelector<HTMLAnchorElement>('[data-skill-chat]');
        const fields = bindSkillFields(root,goal);
        const enabled = Array.from(choice.options).filter(option => option.value && !option.disabled);
        form.querySelector<HTMLElement>('[data-skill-disabled]')!.hidden = enabled.length > 0;
        function select() {
            const key = choice.value;
            fields.select(key);
            result.replaceChildren();
            query.hidden = !isAnalysisKey(key) && key !== 'knowledge_search';
            goal.required = !query.hidden;
            submit.disabled = !enabled.some(option => option.value === key);
            params.value = '';
            if (chat) {
                const url = new URL(chat.href);
                if (isAnalysisKey(key)) url.searchParams.set('skill',key);
                else url.searchParams.delete('skill');
                chat.href = url.href;
            }
        }
        choice.addEventListener('change', select, {signal});
        document.querySelectorAll<HTMLButtonElement>('[data-skill-pick]').forEach(button => {
            button.addEventListener('click', () => {
                choice.value = button.dataset.skillPick || '';
                select();
                root.scrollIntoView({block:'start'});
                (query.hidden ? choice : goal).focus({preventScroll:true});
            }, {signal});
        });
        form.addEventListener('invalid', event => {
            if (event.target instanceof Element) {
                const group = event.target.closest('details');
                if (group) group.open = true;
            }
        }, {capture:true,signal});
        form.addEventListener('submit', event => {
            const key = choice.value;
            if (submit.disabled || form.hasAttribute('aria-busy') || choice.selectedOptions[0]?.disabled) {
                event.preventDefault();
                return;
            }
            const value = isAnalysisKey(key) ? fields.encode() : JSON.stringify(query.hidden ? {} : {query:goal.value.trim()});
            if (!value) {
                event.preventDefault();
                return;
            }
            params.value = value;
            result.replaceChildren();
        }, {signal});
        form.addEventListener('write:success', () => result.focus(), {signal});
        const primary = enabled.find(option => isAnalysisKey(option.value)) || enabled[0];
        choice.value = primary?.value || '';
        select();
    });
}

const repositoryBox = document.querySelector<HTMLDetailsElement>('[data-repo-import]');
if (repositoryBox) {
    const address = repositoryBox.querySelector<HTMLInputElement>('[data-repo-address]')!;
    const preview = repositoryBox.querySelector<HTMLElement>('#skill-review')!;
    const form = address.form!;
    function fillRepository(url:string) {
        form.reset();
        preview.replaceChildren();
        repositoryBox!.open = true;
        address.value = url;
        address.focus();
    }
    const source = new URLSearchParams(location.search).get('repository');
    if (source?.startsWith('https://github.com/')) fillRepository(source);
    form.addEventListener('formdata', event => {
        const zip = event.formData.get('archive');
        if (zip instanceof File && !zip.name && zip.size === 0) event.formData.delete('archive');
    });
    form.addEventListener('input', () => preview.replaceChildren());
    form.addEventListener('submit', () => preview.replaceChildren());
    form.addEventListener('write:success', () => preview.focus());
    document.querySelectorAll<HTMLButtonElement>('[data-repo-update]').forEach(el => {
        el.addEventListener('click', () => fillRepository('https://github.com/' + el.dataset.repoUpdate + '/blob/HEAD/' + el.dataset.repoEntry));
    });
}
