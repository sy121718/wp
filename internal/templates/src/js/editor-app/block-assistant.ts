import type { EditorInstance } from '../../../../../pkg/builder/editor/src/js/editor/instance.ts';
import type { ComponentNode } from '../../../../../pkg/builder/editor/src/js/editor/contracts.ts';
import type { PaletteItem } from '../../../../../pkg/builder/editor/src/js/editor/catalog.ts';
import type { FabStreamChunk } from '../ui/application-json.generated.d.ts';
import { readEvents } from '../ui/ai-stream.js';
import { readModelChoice } from '../ui/ai-model-choice.js';

type Field = {
    name: 'text' | 'title' | 'fontWeight' | 'fontSize';
    label: string;
    current: string;
    instruction: string;
    accepts: (text: string) => boolean;
};

function object(value: unknown): value is Record<string, unknown> {
    return !!value && typeof value === 'object' && !Array.isArray(value);
}

// 只改用户指定的一个属性，不接受模型指定的节点、路径或整段补丁。
function fieldsFor(editor: EditorInstance, node: ComponentNode | null, words: DOMStringMap): Field[] {
    if (!node || editor.selectedIds.length > 1 || editor.selectedSlot || !node.props) return [];
    for (let cursor: ComponentNode | null = node; cursor; cursor = editor.findParent(cursor.id)) {
        if (cursor.locked || cursor.type === 'core.layoutSlot' || cursor.hidden) return [];
    }
    const result: Field[] = [];
    const key = editor.textFieldOf(node.type);
    const props = node.props;
    const plain = node.type === 'core.text' && props.mode === 'plaintext';
    const limits: Record<string, number> = {
        'core.heading': 500, 'core.button': 200, 'core.card': 200, 'core.infobox': 200, 'core.badge': 50
    };
    const limit = plain ? 2000 : limits[node.type];
    if ((key === 'text' || key === 'title') && limit && !node.bindings?.[key]) {
        const current = props[key] ?? '';
        if (typeof current === 'string' && !/[<>]/.test(current)) {
            result.push({
                name: key, label: words.textLabel!, current,
                instruction: '只返回修改后的纯文本，最多 ' + limit + ' 字，不含 HTML、Markdown、说明或引号。',
                accepts: value => Array.from(value).length <= limit && !/[<>\u0000-\u0008\u000b-\u001f]/.test(value)
                    && (plain || !value.includes('\n')) && !value.includes('```')
            });
        }
    }
    if (!['core.heading', 'core.text', 'core.button'].includes(node.type) || node.bindings?.advanced) return result;
    const advanced = props.advanced ?? {};
    if (!object(advanced)) return result;
    for (const name of ['fontSize', 'fontWeight'] as const) {
        const responsive = advanced[name] ?? {};
        if (!object(responsive) || node.bindings?.['advanced.' + name]) continue;
        const current = responsive[editor.device] ?? '';
        if (typeof current !== 'string') continue;
        const size = name === 'fontSize';
        result.push({
            name, current, label: (size ? words.size : words.weight) + ' · ' + editor.device,
            instruction: size ? '仅返回 12 至 96 的整数像素值并带 px 单位，例如 24px。'
                : '仅返回 100 至 900 之间的一个整百数字，例如 600。',
            accepts: value => size ? /^(1[2-9]|[2-8][0-9]|9[0-6])px$/.test(value) : /^[1-9]00$/.test(value)
        });
    }
    return result;
}

function applyValue(editor: EditorInstance, node: ComponentNode, field: Field, value: string) {
    const props = {...node.props};
    const name = field.name;
    if (name === 'fontSize' || name === 'fontWeight') {
        const advanced = object(props.advanced) ? props.advanced : {};
        const responsive = object(advanced[name]) ? advanced[name] : {};
        props.advanced = {...advanced, [name]: {...responsive, [editor.device]: value}};
    } else {
        props[name] = value;
    }
    editor.snapshot();
    node.props = props;
    editor.invalidateInspector();
    editor.renderTree();
    editor.syncInspector();
    editor.refreshCanvas();
    editor.renderUI();
}

export function installBlockAssistant(dialog: HTMLDialogElement, editor: EditorInstance,
    headers: (extra?: Record<string, string>) => Record<string, string>, items: PaletteItem[]) {
    const words = dialog.dataset;
    const get = (name: string) => dialog.querySelector<HTMLElement>('[data-' + name + ']')!;
    const button = (name: string) => dialog.querySelector<HTMLButtonElement>('button[data-' + name + ']')!;
    const prompt = dialog.querySelector('textarea')!;
    const select = dialog.querySelector('select')!;
    const share = dialog.querySelector<HTMLInputElement>('[data-share]')!;
    const generate = button('generate'), explain = button('explain'), apply = button('apply'), stop = button('stop');
    const answer = get('answer'), status = get('status');
    let pending: AbortController | undefined;
    let fields: Field[] = [];
    let node: ComponentNode | null;
    let model: ReturnType<typeof readModelChoice>;
    let initial = '';

    // 快照只在本地比对。即使页面和选区相同，也不可套用到已经更新的草稿上。
    function fingerprint() {
        return JSON.stringify([editor.meta.projectId, editor.pageId, editor.meta.lang, editor.draftVersion,
            editor.selectedId, editor.selectedIds, editor.selectedSlot, editor.device, editor.doc, readModelChoice()]);
    }
    function fresh() {
        return dialog.isConnected && dialog.open && !editor.busy && !editor.immersive && !editor._saveRunning
            && initial === fingerprint() && node === editor.findNode(editor.selectedId);
    }
    function busy(on: boolean) {
        generate.disabled = explain.disabled = on;
        stop.hidden = !on;
    }
    function reset() {
        pending?.abort();
        pending = undefined;
        apply.disabled = true;
        apply.onclick = null;
        busy(false);
        get('result').hidden = get('approval').hidden = true;
        status.textContent = answer.textContent = '';
    }
    function choose() {
        reset();
        const value = fields[select.selectedIndex]?.current || '';
        get('before').textContent = value || words.inherit!;
        share.checked = false;
        get('share-label').hidden = share.disabled = !value || value.length > 2000;
    }
    async function ask(writing: boolean) {
        const question = prompt.value.trim();
        const field = fields[select.selectedIndex];
        if (pending || (writing && !field)) return;
        if (!question) { prompt.focus(); return; }
        reset();
        if (!fresh()) { status.textContent = words.stale!; return; }
        const request = pending = new AbortController();
        busy(true);
        status.textContent = words.wait!;
        const type = node?.type || '';
        const context = [words.current, type, editor.meta.lang, editor.device, field?.label].filter(Boolean).join(' · ');
        const body = new URLSearchParams({
            ...model, projectId: editor.meta.projectId || '', ctxPath: location.pathname, ctxTitle: context,
            input: writing ? question + '\n' + field.instruction : question
        });
        body.set(writing ? 'writing' : 'guide', 'true');
        if (writing) body.set('block', 'true');
        if (field && share.checked && !share.disabled) body.set('quote', field.current);
        try {
            const response = await fetch(words.stream!, {
                method: 'POST', credentials: 'same-origin', redirect: 'error',
                headers: headers({'Content-Type': 'application/x-www-form-urlencoded'}), body, signal: request.signal
            });
            if (!response.ok || !response.body ||
                response.headers.get('content-type')?.split(';')[0].trim() !== 'text/event-stream') throw Error();
            let result = '';
            await readEvents(response.body, request.signal, raw => {
                if (pending !== request) return;
                if (result || typeof raw.kind !== 'string' || raw.actionConfirm || raw.preview) throw Error();
                const event: FabStreamChunk = {kind: raw.kind};
                if (event.kind === 'reasoning') return;
                if (event.kind === 'text' && typeof raw.text === 'string') {
                    if (!writing) {
                        get('result').hidden = false;
                        get('after').hidden = true;
                        answer.append(raw.text);
                    }
                    return;
                }
                if (event.kind !== 'done' || typeof raw.answer !== 'string' || !raw.answer.trim()) throw Error();
                result = raw.answer.trim();
            });
            if (pending !== request) return;
            if (!fresh()) { reset(); status.textContent = words.stale!; return; }
            if (writing && (!field.accepts(result) || !result || field.current === result)) {
                status.textContent = words.invalid!;
                return;
            }
            if (!result) throw Error();
            status.textContent = '';
            get('result').hidden = false;
            get('after').hidden = !writing;
            answer.textContent = result;
            if (writing && node) {
                get('approval').hidden = apply.disabled = false;
                apply.onclick = () => {
                    if (!node || !fresh() || fields[select.selectedIndex] !== field) {
                        reset();
                        status.textContent = words.stale!;
                        return;
                    }
                    apply.disabled = true;
                    applyValue(editor, node, field, result);
                    dialog.close();
                };
            }
            get('result').scrollIntoView({block: 'nearest'});
        } catch {
            if (pending !== request) return;
            reset();
            status.textContent = words.error!;
        } finally {
            if (pending === request) { pending = undefined; busy(false); }
        }
    }

    dialog.addEventListener('keydown', event => {
        event.stopPropagation();
        if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 's') event.preventDefault();
    });
    button('close').onclick = () => dialog.close();
    stop.onclick = reset;
    dialog.addEventListener('close', () => {
        reset();
        initial = prompt.value = get('before').textContent = '';
        fields = [];
        node = null;
    });
    select.onchange = choose;
    share.onchange = prompt.oninput = reset;
    generate.onclick = () => void ask(true);
    explain.onclick = () => void ask(false);

    return (question = '') => {
        node = editor.findNode(editor.selectedId);
        const item = items.find(item => item.type === node?.type);
        model = readModelChoice();
        get('model').textContent = model.model ? model.providerKey + ' / ' + model.model : words.default!;
        get('component').textContent = item?.label || node?.type || words.current!;
        get('description').textContent = item?.hint || '';
        initial = fingerprint();
        fields = fieldsFor(editor, node, words);
        get('fields').hidden = generate.hidden = !fields.length;
        get('readonly').hidden = !!fields.length;
        select.replaceChildren(...fields.map(field => new Option(field.label, field.name)));
        choose();
        if (question) prompt.value = question;
        dialog.showModal();
    };
}
