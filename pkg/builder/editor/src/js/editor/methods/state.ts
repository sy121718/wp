import { observeGeometrySnapshot, rebaseGeometryJournal } from '../geometry-journal.js';
import { applyHistoryStep, captureDocument, makeHistoryStepFromCapture, mergeHistoryStep, type DocumentCapture } from '../history-patch.js';
import { invalidateGeometry } from '../geometry-epoch.js';
import { wbText, wbFormat } from '../i18n.js';
import { cancelGeometry, refreshGeometry, installGeometry } from '../geometry-canvas.js';
// editor/methods/state.js — 视图动作 / 组件库 / 快照与草稿备份（docs/09 §3 拆分）。
// 方法以 `this` 互调，由 index.js 用 Object.assign 合并为同一个 workbench 实例。
import { meta, paletteItems, paletteGroups, controlLabel } from '../core.js';
import { alignKeyOf, alignIsPlain, repairOrphanNodes } from '../catalog.js';
import type { EditorInstance, EditorMethods, Device } from '../instance.ts';
import type { EditorDocument, ComponentNode } from '../contracts.ts';

/** 插件组件声明：应用注入的 `meta.plugins` 条目只用到 type。 */
interface PluginItem {
    type: string;
}

/**
 * 运行态实例：恢复备份时脚本会把 selectedId 清成 null（无选中），
 * 节流定时器的清空写 null（与 setTimeout 返回值同语义）。
 */
type StateThis = Omit<EditorInstance, 'selectedId' | '_backupTimer'> & {
    selectedId: string | null;
    _backupTimer: ReturnType<typeof setTimeout> | null;
    insertPlacement: InsertPlacement;
    renderInsertPlacement(): void;
    renderOrphanDiagnostics(): void;
};

/** meta 上应用额外写入的键（EditorMeta 不声明，但运行时存在）。 */
type MetaWithPlugins = typeof meta & { plugins?: PluginItem[] };

/** 插入落点：实例接口未声明，由 state 模块与 canvas 模块各自收窄运行态。 */
export type InsertPlacement = 'root' | 'inside' | 'before' | 'after';

/** 把 snapshot() 留下的占位步用「变更前 → 当前」的浅节点增量 Patch 填充。 */
function commitPendingHistory(self: EditorInstance): void {
    var box = self as unknown as { _historyCapture?: DocumentCapture | null; _pendingPatchIds?: Set<string> | null; _canvasNeedsFull?: boolean };
    if (!box._historyCapture) return;
    var capture = box._historyCapture;
    box._historyCapture = null;
    var step = makeHistoryStepFromCapture(capture, self.doc);
    var top = self.undoStack[self.undoStack.length - 1];
    var previous = self.undoStack.length >= 2 ? self.undoStack[self.undoStack.length - 2] : undefined;
    if (top && top.nodeId === '$pending') {
        if (!step) { self.undoStack.pop(); return; }
        if (mergeHistoryStep(previous, step)) {
            // 同节点、同字段、500ms 内连续编辑合并：当前占位步直接丢弃，前一歩已更新。
            self.undoStack.pop();
            recordDirtyPreview(box, previous!);
            return;
        }
        self.undoStack[self.undoStack.length - 1] = step;
        recordDirtyPreview(box, step);
        return;
    }
    if (step) {
        const last = self.undoStack[self.undoStack.length - 1];
        if (mergeHistoryStep(last, step)) {
            recordDirtyPreview(box, last!);
            return;
        }
        self.undoStack.push(step);
        if (self.undoStack.length > 100) self.undoStack.shift();
        recordDirtyPreview(box, step);
    }
}

function moveHistory(self: StateThis, direction: -1 | 1) {
    // 先落定待提交快照，避免重做覆盖尚未提交的编辑。
    cancelGeometry(self);
    commitPendingHistory(self as unknown as EditorInstance);
    const undo = direction === -1;
    const step = (undo ? self.undoStack : self.redoStack).pop();
    if (!step) return;
    // 历史导航中断连续输入。撤销或重做后对同一字段的新编辑应单独可撤销。
    delete step.at;
    if (undo && self.undoStack.length) delete self.undoStack[self.undoStack.length - 1].at;
    self.invalidateInspector();
    (undo ? self.redoStack : self.undoStack).push(step);
    self.doc = applyHistoryStep(self.doc, step, direction);
    if (self.selectedId && typeof self.findNode === 'function' && !self.findNode(self.selectedId)) {
        self.selectedId = '';
        self.selectedIds = [];
        var editTitle = document.getElementById('wb-edit-title');
        if (editTitle) editTitle.title = editTitle.textContent = wbText('wbSys215', '组件');
        var editSubtitle = document.getElementById('wb-edit-subtitle');
        if (editSubtitle) editSubtitle.title = editSubtitle.textContent = '';
        var selectionLabel = document.getElementById('wb-selection-label');
        if (selectionLabel) selectionLabel.textContent = '';
    }
    rebaseGeometryJournal(self as unknown as EditorInstance);
    recordDirtyPreview(self as unknown as { _pendingPatchIds?: Set<string> | null; _canvasNeedsFull?: boolean }, step);
    // 撤销和重做强制走整页收敛：确保之前拖拽产生的 <style data-node-style> 与绝对定位样式彻底清除，
    // 250ms 防抖会合并连续 Ctrl+Z 的整页刷新。
    (self as unknown as { _canvasNeedsFull?: boolean })._canvasNeedsFull = true;
    self.renderTree(); self.refreshCanvas(); self.syncInspector();
    self.saveState = 'dirty';
    self.notice = '';
    self.backupDoc();
    if (self.scheduleAutoSave) self.scheduleAutoSave();
    self.renderUI();
}

/** 记录可达局部回写的脏节点；结构性变化强制整页兜底。 */
function recordDirtyPreview(
    box: { _pendingPatchIds?: Set<string> | null; _canvasNeedsFull?: boolean },
    step: { structural?: boolean; changes: Array<{ nodeId: string }> },
): void {
    if (step.structural) { box._canvasNeedsFull = true; return; }
    if (!box._pendingPatchIds) box._pendingPatchIds = new Set();
    step.changes.forEach(function (change) { box._pendingPatchIds!.add(change.nodeId); });
}

export const stateMethods: EditorMethods<
    | 'setDevice' | 'renderUI' | 'registerPluginPalette' | 'snapshot' | 'commitPendingHistory' | 'undo' | 'redo'
    | 'bindStateControls' | 'backupKey' | 'backupDoc' | 'clearBackup' | 'maybeOfferBackup'
> &
    ThisType<StateThis> & {
        renderInsertPlacement(): void;
        renderOrphanDiagnostics(): void;
    } = {
    // ---------------- 视图动作 ----------------
    // 设备预设：画布宽度 → iframe 视口宽度，媒体查询自动命中对应断点。
    // bp 仅用于画布外框样式（desktop/tablet/mobile 三档真实断点）。
    setDevice(d) {
        // 重选同一断点仍会恢复手调过的宽度，无需重新读取属性。
        const changed = this.device !== d;
        cancelGeometry(this);
        this.device = d;
        if (changed) this.syncDiagnostics?.();
        refreshGeometry(this);
        var DEF: Record<Device, { w: number; bp: Device }> = {
            desktop: { w: 0, bp: 'desktop' },
            tablet: { w: 768, bp: 'tablet' },
            mobile: { w: 375, bp: 'mobile' }
        };
        var cfg = DEF[d] || DEF.desktop;
        var frame = document.getElementById('wb-canvas-frame');
        if (frame) {
            frame.className = 'wb-canvas-frame is-' + cfg.bp;
            frame.style.width = cfg.w ? cfg.w + 'px' : '';
        }
        (Object.keys(DEF) as Device[]).forEach(function (k) {
            var button = document.getElementById('wb-device-' + k);
            if (button) {
                button.classList.toggle('is-active', k === d);
                button.setAttribute('aria-pressed', k === d ? 'true' : 'false');
            }
        });
        if (typeof document.querySelectorAll === 'function') {
            document.querySelectorAll<HTMLElement>('[data-wb-set-device]').forEach(function (pill) {
                var match = pill.dataset.wbSetDevice === d;
                pill.classList.toggle('is-active', match);
                pill.setAttribute('aria-pressed', match ? 'true' : 'false');
            });
        }
        var label = document.getElementById('wb-device-label');
        if (label) label.textContent = { desktop: wbText('wbSys228', '响应式'), tablet: wbText('wbSys229', '平板 · 768 px'), mobile: wbText('wbSys230', '手机 · 375 px') }[d] || wbText('wbSys228', '响应式');
        // 顶栏切换设备时检查器就地重渲染，响应式控件按新端重读值。
        // 初始化阶段还没有选中节点，必须不触发（否则空面板也会去拉片段）。
        if (changed && this.selectedId && document.getElementById('inspector-panel') && this.syncInspector) {
            this.syncInspector();
        }
    },
    renderUI() {
        var status = document.getElementById('wb-status');
        if (status) {
            const message = this.statusText();
            if (status.textContent !== message) status.textContent = message;
            status.title = message;
            status.dataset.state = this.busy ? 'busy' : this.saveState;
        }
        const emptyCanvas = document.getElementById('wb-empty-canvas');
        if (emptyCanvas) emptyCanvas.hidden = !!this.doc.root.length || !!this.busy;
        var undo = document.getElementById('wb-undo') as HTMLButtonElement | null;
        if (undo) undo.disabled = !this.canUndo;
        var redo = document.getElementById('wb-redo') as HTMLButtonElement | null;
        if (redo) redo.disabled = !this.canRedo;
        var busy = this.busy;
        ['wb-save-draft', 'wb-publish'].forEach(function (id) {
            var button = document.getElementById(id) as HTMLButtonElement | null;
            if (button) button.disabled = !!busy;
        });
        this.renderInsertPlacement();
        this.renderOrphanDiagnostics();
        this.syncDiagnostics?.();
        if (this.syncCanvasState) this.syncCanvasState();
    },
    bindStateControls() {
        const self = this;
        const placement = document.querySelector<HTMLSelectElement>('#wb-insert-placement');
        placement?.addEventListener('change', () => {
            self.insertPlacement = placement.value as InsertPlacement;
            self.showLibraryPanel();
        });
        document.querySelector('[data-wb-repair-orphans]')?.addEventListener('click', () => {
            var result = repairOrphanNodes(self.doc, function (base: string) { return self.newId(base); });
            if (!result.repaired.length) {
                self.feedback?.fail('repair', wbText('wbOrphanNoFix', '无法自动补齐默认条目，请在检查器中手动调整。'));
                return;
            }
            self.snapshot();
            self.doc = result.doc;
            self.saveState = 'dirty';
            self.backupDoc();
            self.renderTree(); self.refreshCanvas(); self.syncInspector(); self.renderUI();
            if (!result.skipped.length) self.feedback?.clear('repair');
            self.setNotice(result.skipped.length
                ? wbFormat(wbText('wbOrphanPart', '已修复 {done} 个节点；{skipped} 个需手动处理。'), { done: result.repaired.length, skipped: result.skipped.length })
                : wbFormat(wbText('wbOrphanDone', '已修复 {count} 个游离节点。'), { count: result.repaired.length }));
        });
    },
    renderInsertPlacement() {
        const select = document.querySelector<HTMLSelectElement>('#wb-insert-placement');
        if (!select) return;
        const note = document.getElementById('wb-insert-note');
        var selectedNode = this.selectedId ? this.findNode(this.selectedId) : null;
        var canInside = !!(selectedNode && typeof this.isInsideTarget === 'function' && this.isInsideTarget(selectedNode));
        var displayName = '';
        if (selectedNode) {
            var rawName = selectedNode.name || controlLabel(String(selectedNode.type || '').replace('core.', '')) || selectedNode.id;
            displayName = rawName.length > 12 ? rawName.slice(0, 12) + '…' : rawName;
        }
        // 原生选项正文由 Jet 提供。只在有选区时覆盖标签，取消选择自动恢复原文。
        Array.from(select.options).forEach(option => {
            if (option.value === 'root') return;
            option.disabled = !selectedNode || (option.value === 'inside' && !canInside);
            if (!selectedNode) option.removeAttribute('label');
            else {
                const pattern = option.value === 'inside' ? wbText('wbInsInNamed', '放进「{name}」里面')
                    : option.value === 'before' ? wbText('wbInsBefNamed', '放到「{name}」上方')
                    : wbText('wbInsAftNamed', '放到「{name}」下方');
                option.label = wbFormat(pattern, { name: displayName });
            }
        });
        if (!selectedNode) this.insertPlacement = 'root';
        else if (this.insertPlacement === 'inside' && !canInside) this.insertPlacement = 'after';
        select.value = this.insertPlacement || 'root';
        if (note) note.hidden = !!selectedNode;
    },
    // 游离节点诊断：结构型组件的 props 数组与 children 数量不一致时，
    // 多出来的子节点保存后会被丢弃（即「游离节点」）。列出 id 与修复动作，
    // 不自动改文档，避免误伤。
    renderOrphanDiagnostics() {
        const box = document.getElementById('wb-orphan-diagnostics');
        if (!box) return;
        var orphans: string[] = [];
        var scan = function (node: ComponentNode) {
            var key = alignKeyOf(node.type);
            var list = key && !alignIsPlain(node.type) ? node.props && node.props[key] : null;
            if (Array.isArray(list)) {
                var kids = node.children || [];
                if (list.length !== kids.length) orphans.push(node.id);
            }
            (node.children || []).forEach(function (child) { scan(child); });
        };
        (this.doc.root || []).forEach(function (node) { scan(node); });
        box.hidden = !orphans.length;
        const ids = box.querySelector('[data-orphan-ids]');
        if (ids) ids.textContent = orphans.join('、');
    },
    // registerPluginPalette 把启用插件组件注入组件库（docs/06 §5）：
    // meta.plugins = [{type,label,hint,props}]，转成 paletteItems 项 +
    // 「插件组件」分组（types 动态），init 时调用一次（幂等防重复注册）。
    registerPluginPalette() {
        // 插件组件目录由宿主在启动前并入完整组件注册（paletteSpec），
        // 工具不另建第二份插件目录。这里只确保插件分类可见。
        if (this._pluginPaletteRegistered) return;
        this._pluginPaletteRegistered = true;
        var plugins = (meta as MetaWithPlugins).plugins;
        if (plugins && plugins.length && paletteGroups.every(function (g) { return g.key !== 'plugins'; })) {
            var types = paletteItems.filter(function (item) { return String(item.type).indexOf('core.') !== 0; })
                .map(function (item) { return item.type; });
            if (types.length) paletteGroups.push({ key: 'plugins', title: wbText('wbSys142', '插件组件'), types: types });
        }
    },
    // ---------------- 快照与提交 ----------------
    snapshot() {
        observeGeometrySnapshot(this as unknown as EditorInstance);
        invalidateGeometry(this);
        commitPendingHistory(this as unknown as EditorInstance);
        (this as unknown as { _historyCapture?: DocumentCapture | null })._historyCapture = captureDocument(this.doc);
        this.undoStack.push({ nodeId: '$pending', beforePatch: null, afterPatch: null, changes: [] });
        if (this.undoStack.length > 100) this.undoStack.shift();
        this.redoStack.length = 0;
        this.saveState = 'dirty';
        this.notice = '';
        this.backupDoc();
        if (this.scheduleAutoSave) this.scheduleAutoSave();
    },
    /** commitPendingHistory 将 snapshot() 留下的待提交快照落定为增量步骤（画布刷新前调用）。 */
    commitPendingHistory() {
        commitPendingHistory(this as unknown as EditorInstance);
    },
    undo() { moveHistory(this, -1); },
    redo() { moveHistory(this, 1); },

    // ---------------- 本地草稿备份（崩溃恢复） ----------------
    // 每次 AST 变更（snapshot/undo/redo）后节流写入 localStorage：
    // 页面误关/崩溃/刷新丢失时可在下次打开时恢复。保存成功即清除。
    backupKey() {
        var targetType = (meta.target && meta.target.type) || meta.saveBase || 'page';
        var entityID = meta.entityId || meta.pageId || 'new';
        var lang = meta.lang || 'default';
        return 'wb:draft:' + targetType + ':' + entityID + ':' + lang;
    },
    backupDoc() {
        var self = this;
        if (this._backupTimer) return; // 节流 500ms
        this._backupTimer = setTimeout(function () {
            self._backupTimer = null;
            try {
                localStorage.setItem(self.backupKey(), JSON.stringify({
                    doc: self.doc,
                    version: self.draftVersion,
                    savedAt: Date.now()
                }));
            } catch (e) { /* 存储满/禁用：静默降级，不影响编辑 */ }
        }, 500);
    },
    clearBackup() {
        if (this._backupTimer) {
            clearTimeout(this._backupTimer);
            this._backupTimer = null;
        }
        try { localStorage.removeItem(this.backupKey()); } catch (e) {}
    },
    // maybeOfferBackup 打开编辑器时检测备份：存在且与当前文档不同则浮层提示恢复。
    maybeOfferBackup() {
        var self = this;
        var raw = null;
        try { raw = localStorage.getItem(this.backupKey()); } catch (e) { return; }
        if (!raw) return;
        var backup = null;
        try { backup = JSON.parse(raw) as { doc?: EditorDocument; version?: number; savedAt?: number } | null; } catch (e) { return; }
        if (!backup || !backup.doc || !Array.isArray(backup.doc.root)) return;
        if (JSON.stringify(backup.doc) === JSON.stringify(this.doc)) return; // 保存后残留，无恢复价值
        var savedAt = backup.savedAt ? new Date(backup.savedAt).toLocaleString() : wbText('wbSys236', '未知时间');
        var stale = typeof backup.version === 'number' && backup.version > 0 && backup.version < Number(this.draftVersion || 0);
        const source = document.querySelector<HTMLTemplateElement>('#wb-backup');
        const banner = source?.content.firstElementChild?.cloneNode(true) as HTMLElement | undefined;
        const msg = banner?.querySelector('span');
        const restore = banner?.querySelector('[data-restore]');
        const discard = banner?.querySelector('[data-discard]');
        if (!banner || !msg || !restore || !discard) return;
        msg.textContent = stale
            ? wbFormat(wbText('wbBackupStale', '检测到未保存的草稿备份（{time}）。服务端已有更新版本（版本 {version}），恢复将回退到备份版本。'), { time: savedAt, version: Number(this.draftVersion || 0) })
            : wbFormat(wbText('wbBackupFound', '检测到未保存的草稿备份（{time}）'), { time: savedAt });
        var applyBackup = function () {
            self.doc = backup!.doc!;
            rebaseGeometryJournal(self as unknown as EditorInstance);
            self.draftVersion = backup!.version || self.draftVersion;
            self.selectedId = null;
            self.saveState = 'dirty';
            self.renderTree(); self.flushCanvas(); self.syncInspector(); self.renderUI();
            if (self.scheduleAutoSave) self.scheduleAutoSave();
            banner.remove();
        };
        restore.addEventListener('click', function () {
            if (!stale) { applyBackup(); return; }
            var prompt = wbFormat(wbText('wbBackupConfirm', '服务端已有更新版本（版本 {version}），恢复备份版本 {backup} 会覆盖当前编辑内容，确定继续？'), { version: Number(self.draftVersion || 0), backup: backup!.version || 0 });
            window.WBUI.confirm(prompt, applyBackup, { title: wbText('wbBackupTitle', '恢复草稿备份') });
        });
        discard.addEventListener('click', function () { self.clearBackup(); banner.remove(); });
        document.body.appendChild(banner);
    },

};
