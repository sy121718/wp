import { wbText, wbFormat } from '../editor/i18n.js';
import type { BlockSummary, BusinessPreset, EditorMeta } from '../../../../../pkg/builder/editor/src/js/editor/contracts.ts';
import type { EditorInstance, DropPlacement } from '../../../../../pkg/builder/editor/src/js/editor/instance.ts';

/** 待插入位置：来自编辑器画布的拖放落点。 */
interface PendingInsertTarget {
    id: string;
    placement: DropPlacement;
}

/** 「创建并引用」时提交到 /api/block/create 的隐藏字段。 */
interface CreateBlockFields {
    projectId: string;
    presetKey: string;
    presetVersion: number;
    kind: string;
    category: string;
    reuseMode: string;
}

function insertReference(self: EditorInstance, block: BlockSummary, target: PendingInsertTarget | null) {
    if (target && self.findNode(target.id)) self.insertComponent(self.globalRefItem(block), target.id, target.placement);
    else self.insertComponent(self.globalRefItem(block));
    self.pendingInsertTarget = null;
}

function element(tag: string, className?: string, text?: string | null): HTMLElement {
    const node = document.createElement(tag);
    if (className) node.className = className;
    if (text != null) node.textContent = text;
    return node;
}

// createdBlockID 只从 Jet 生成的实体链接消费创建结果；响应正文不是前端预设源。
function createdBlockID(fragment: Element | null): string {
    const link = fragment && fragment.querySelector('[data-block-created-link]');
    const href = link && link.getAttribute('href');
    if (!href) return '';
    const url = new URL(href, document.baseURI || 'http://localhost/');
    if (!/^https?:$/.test(url.protocol)) return '';
    if (window.location && window.location.origin && window.location.origin !== 'null' && url.origin !== window.location.origin) return '';
    return url.searchParams.get('block') || '';
}

// 命名仅在第一次创建时需要；同预设已有实例由用户明确选择，不自动取第一个。
export function openBusinessPreset(self: EditorInstance, preset: BusinessPreset, meta: EditorMeta): void {
    if (!preset || !preset.presetKey || !Number.isInteger(preset.presetVersion) || (preset.presetVersion ?? 0) < 1) return;
    // 内容模板类预设是整页文档（entityType + templateRole），插入到画布里没有意义；
    // 它的使用入口是设置页的「前端模板绑定」。
    if (preset.kind === 'template') { self.feedback?.fail('insert', wbText('wbContentPreset', '该预设是内容模板，请在商品或文章设置页勾选。')); return; }
    if (!meta.projectId) { self.feedback?.fail('insert', wbText('wbChooseProject', '请先选择站点工程，再创建业务区块。')); return; }
    if (!window.WBUI || !window.WBUI.writeBase) { self.feedback?.fail('insert', wbText('wbWriterMissing', '写入基座未就绪，请刷新编辑器后重试。')); return; }
    const previous = document.getElementById('wb-business-preset-dialog');
    if (previous) { (previous.querySelector('[name="name"]') as HTMLInputElement | null)?.focus(); return; }
    const opener = document.activeElement;
    const target: PendingInsertTarget | null = self.pendingInsertTarget
        ? { ...(self.pendingInsertTarget as unknown as PendingInsertTarget) }
        : null;
    const dialog = element('dialog', 'wb-confirm wb-business-preset-dialog') as HTMLDialogElement;
    dialog.id = 'wb-business-preset-dialog';
    dialog.setAttribute('aria-labelledby', 'wb-business-preset-title');
    const form = element('form', 'wb-confirm-inner') as HTMLFormElement;
    form.method = 'post';
    form.method = 'post';
    form.setAttribute('action', '/api/block/create');
    form.setAttribute('data-write', '');
    form.setAttribute('data-write-target', 'result');
    form.setAttribute('data-write-swap', 'innerHTML');
    form.setAttribute('data-msg-failed', wbText('wbCreateFailed', '创建失败，请稍后重试。'));
    const title = element('h3', 'wb-confirm-title', preset.label || wbText('wbBizPreset', '业务预设'));
    title.id = 'wb-business-preset-title';
    const description = element('p', 'wb-confirm-msg', preset.description || wbText('wbPresetIntro', '命名后创建可复用区块，再插入当前页面。以后可在全局块中直接引用。'));
    const result = element('div') as HTMLDivElement;
    result.setAttribute('data-write-result', '');
    form.append(title, description, result);
    const existing = (meta.blocks || []).filter((block: BlockSummary) => block.projectId === meta.projectId && block.reuseMode === 'global' && block.presetKey === preset.presetKey && block.presetVersion === preset.presetVersion);
    if (existing.length) {
        const choices = element('div', 'wb-business-preset-existing');
        choices.append(element('p', 'wb-confirm-msg', wbText('wbReuseBlock', '引用已有区块：')));
        existing.forEach((block: BlockSummary) => {
            const choose = element('button', 'btn', block.name) as HTMLButtonElement;
            choose.type = 'button';
            choose.setAttribute('aria-label', wbFormat(wbText('wbReuseLabel', '引用已有区块：{name}'), { name: block.name }));
            choose.addEventListener('click', () => {
                if (form.getAttribute('aria-busy') === 'true') return;
                insertReference(self, block, target);
                dialog.close();
            });
            choices.append(choose);
        });
        form.append(choices);
    }
    const field = element('div', 'wb-field');
    const label = element('label', '', existing.length ? wbText('wbNewBlockName', '或创建另一份，填写新名称') : wbText('wbBlockName', '区块名称')) as HTMLLabelElement;
    label.htmlFor = 'wb-business-preset-name';
    const name = element('input', 'form-input') as HTMLInputElement;
    name.id = 'wb-business-preset-name';
    name.type = 'text'; name.name = 'name'; name.required = true; name.maxLength = 100;
    name.value = preset.label || '';
    name.setAttribute('autocomplete', 'off');
    name.setAttribute('aria-describedby', 'wb-business-preset-name-hint');
    const hint = element('p', 'wb-confirm-msg', wbText('wbBlockUnique', '同工程内名称必须唯一。创建后可修改内容，影响范围由引用关系决定。'));
    hint.id = 'wb-business-preset-name-hint';
    field.append(label, name, hint);
    form.append(field);
    const fields: CreateBlockFields = {
        projectId: meta.projectId || '', presetKey: preset.presetKey || '', presetVersion: preset.presetVersion || 0,
        kind: preset.kind || 'block', category: preset.category || 'general', reuseMode: 'global',
    };
    (Object.keys(fields) as Array<keyof CreateBlockFields>).forEach((key: keyof CreateBlockFields) => {
        const input = element('input') as HTMLInputElement;
        input.type = 'hidden'; input.name = key; input.value = String(fields[key]); form.append(input);
    });
    const status = element('p', 'wb-business-preset-status');
    status.id = 'wb-business-preset-status'; status.hidden = true;
    status.setAttribute('data-write-status', ''); status.setAttribute('role', 'status'); status.setAttribute('aria-live', 'polite');
    form.append(status);
    // 成功片段由写基座 换进结果区；前端只认 Jet 生成的实体链接，不解释 JSON、不读回执 AST。
    let completed = false;
    form.addEventListener('write:success', () => {
        if (completed || !dialog.open) return;
        const id = createdBlockID(result);
        if (!id) {
            status.textContent = wbText('wbBlockNoLink', '区块已创建，但回执缺少实体链接。请刷新全局块后检查。');
            status.setAttribute('data-tone', 'error');
            status.hidden = false;
            return;
        }
        const block: BlockSummary = {
            id, projectId: fields.projectId, name: name.value.trim(), kind: preset.kind || 'block',
            category: preset.category || 'general', reuseMode: 'global',
            presetKey: preset.presetKey, presetVersion: preset.presetVersion,
        };
        const blocks = meta.blocks || (meta.blocks = []);
        const previousBlock = blocks.findIndex((item: BlockSummary) => item.id === block.id);
        if (previousBlock < 0) blocks.push(block);
        else blocks[previousBlock] = block;
        completed = true;
        self.renderPaletteBlocks();
        insertReference(self, block, target);
        dialog.close();
    });
    const actions = element('div', 'wb-confirm-actions');
    const cancel = element('button', 'btn', wbText('uiActCancel', '取消')) as HTMLButtonElement; cancel.type = 'button';
    const submit = element('button', 'btn btn-primary', wbText('wbCreateAndUse', '创建并引用')) as HTMLButtonElement; submit.type = 'submit';
    cancel.addEventListener('click', () => { if (form.getAttribute('aria-busy') !== 'true') dialog.close(); });
    dialog.addEventListener('cancel', (event: Event) => { if (form.getAttribute('aria-busy') === 'true') event.preventDefault(); });
    dialog.addEventListener('close', () => {
        dialog.remove();
        if (opener && opener.isConnected) (opener as HTMLElement).focus();
    });
    actions.append(cancel, submit); form.append(actions); dialog.append(form); document.body.append(dialog);
    dialog.showModal();
    name.focus(); name.select();
}
