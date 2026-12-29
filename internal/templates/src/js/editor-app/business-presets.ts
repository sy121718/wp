import { wbText, wbFormat } from '../editor/i18n.js';
import type { BlockSummary, BusinessPreset, EditorMeta } from '../../../../../pkg/builder/editor/src/js/editor/contracts.ts';
import type { EditorInstance, DropPlacement } from '../../../../../pkg/builder/editor/src/js/editor/instance.ts';

/** 待插入位置：来自编辑器画布的拖放落点。 */
interface PendingInsertTarget {
    id: string;
    placement: DropPlacement;
}

function insertReference(self: EditorInstance, block: BlockSummary, target: PendingInsertTarget | null) {
    if (target && self.findNode(target.id)) self.insertComponent(self.globalRefItem(block), target.id, target.placement);
    else self.insertComponent(self.globalRefItem(block));
    self.pendingInsertTarget = null;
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
    const projectId = meta.projectId;
    if (!projectId) { self.feedback?.fail('insert', wbText('wbChooseProject', '请先选择站点工程，再创建业务区块。')); return; }
    if (!window.WBUI || !window.WBUI.writeBase) { self.feedback?.fail('insert', wbText('wbWriterMissing', '写入基座未就绪，请刷新编辑器后重试。')); return; }
    const previous = document.getElementById('wb-business-preset-dialog');
    if (previous) { (previous.querySelector('[name="name"]') as HTMLInputElement | null)?.focus(); return; }
    const opener = document.activeElement;
    const target: PendingInsertTarget | null = self.pendingInsertTarget
        ? { ...(self.pendingInsertTarget as unknown as PendingInsertTarget) }
        : null;
    const source = document.getElementById('wb-business-preset') as HTMLTemplateElement;
    const dialog = source.content.querySelector('dialog')!.cloneNode(true) as HTMLDialogElement;
    const form = dialog.querySelector('form');
    const title = dialog.querySelector('h3')!;
    const description = dialog.querySelector<HTMLElement>('[data-preset-description]')!;
    if (preset.label) title.textContent = preset.label;
    if (preset.description) description.textContent = preset.description;
    const choices = dialog.querySelector<HTMLElement>('[data-preset-choices]')!;
    const prototype = choices.querySelector<HTMLButtonElement>('[data-preset-choice]')!;
    prototype.remove();
    const existing = (meta.blocks || []).filter((block: BlockSummary) => block.projectId === projectId && block.reuseMode === 'global' && block.presetKey === preset.presetKey && block.presetVersion === preset.presetVersion);
    if (!form && !existing.length) {
        self.feedback?.fail('insert', wbText('wbPForbidden', '无权限'));
        return;
    }
    const busy = () => form?.getAttribute('aria-busy') === 'true';
    choices.hidden = !existing.length;
    for (const block of existing) {
        const choose = prototype.cloneNode(true) as HTMLButtonElement;
        choose.textContent = block.name;
        choose.setAttribute('aria-label', wbFormat(wbText('wbReuseLabel', '引用已有区块：{name}'), { name: block.name }));
        choose.addEventListener('click', () => {
            if (busy()) return;
            insertReference(self, block, target);
            dialog.close();
        });
        choices.append(choose);
    }
    const cancel = dialog.querySelector<HTMLButtonElement>('[data-preset-cancel]')!;
    cancel.addEventListener('click', () => { if (!busy()) dialog.close(); });
    dialog.addEventListener('cancel', event => { if (busy()) event.preventDefault(); });
    dialog.addEventListener('close', () => {
        dialog.remove();
        if (opener && opener.isConnected) (opener as HTMLElement).focus();
    });
    document.body.append(dialog);
    dialog.showModal();
    if (!form) return;

    const field = (key: string) => form.querySelector<HTMLInputElement>('[name="' + key + '"]')!;
    const name = field('name');
    name.value = preset.label || '';
    field('presetKey').value = preset.presetKey;
    field('presetVersion').value = String(preset.presetVersion);
    field('kind').value = preset.kind || 'block';
    field('category').value = preset.category || 'general';
    const label = form.querySelector('label')!;
    if (existing.length) label.textContent = label.getAttribute('data-alternate');
    const result = form.querySelector('[data-write-result]');
    const status = form.querySelector<HTMLElement>('[data-write-status]')!;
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
            id, projectId, name: name.value.trim(), kind: preset.kind || 'block',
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
    name.focus(); name.select();
}
