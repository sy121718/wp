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
    setInsertPlacement(placement: InsertPlacement): void;
    getInsertPlacement(): InsertPlacement;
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
    | 'backupKey' | 'backupDoc' | 'clearBackup' | 'maybeOfferBackup'
> &
    ThisType<StateThis> & {
        setInsertPlacement(placement: InsertPlacement): void;
        getInsertPlacement(): InsertPlacement;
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
    // 在组件库提示行旁渲染落点选择器：默认放到页面末尾，选中组件后动态展示目标名。
    // 关闭 4 项固定下拉的搜索框（data-wb-search="0"），保持原生 select 供键盘与测试操作。
    renderInsertPlacement() {
        var hint = document.getElementById('wb-library-hint');
        if (!hint) return;
        var self = this;
        var box = document.getElementById('wb-insert-box');
        var select = document.getElementById('wb-insert-placement') as HTMLSelectElement | null;
        var note = document.getElementById('wb-insert-note');
        if (!select || !box) {
            box = document.createElement('div');
            box.id = 'wb-insert-box';
            box.className = 'wb-insert-box';
            var row = document.createElement('div');
            row.className = 'wb-insert-row';
            var label = document.createElement('label');
            label.className = 'wb-insert-label';
            label.htmlFor = 'wb-insert-placement';
            label.textContent = wbText('wbSys231', '添加位置');
            select = document.createElement('select');
            select.id = 'wb-insert-placement';
            select.className = 'wb-insert-placement form-select form-select--compact';
            select.setAttribute('data-wb-search', '0');
            select.setAttribute('aria-label', wbText('wbSys231', '添加位置'));
            [
                ['root', wbText('wbSys232', '放到页面末尾')],
                ['inside', wbText('wbSys233', '放进所选容器里')],
                ['before', wbText('wbSys234', '放到所选组件上方')],
                ['after', wbText('wbSys235', '放到所选组件下方')],
            ].forEach(function (pair) {
                var option = document.createElement('option');
                option.value = pair[0];
                option.textContent = pair[1];
                select!.appendChild(option);
            });
            select.addEventListener('change', function () {
                self.setInsertPlacement((select as HTMLSelectElement).value as InsertPlacement);
                self.showLibraryPanel();
            });
            note = document.createElement('p');
            note.id = 'wb-insert-note';
            note.className = 'wb-insert-note';
            note.textContent = wbText('wbInsPickHint', '点选画布组件后，可插到其上方/下方或容器内');
            row.appendChild(label);
            row.appendChild(select);
            box.appendChild(row);
            box.appendChild(note);
            hint.parentNode!.insertBefore(box, hint.nextSibling);
        }
        var selectedNode = this.selectedId ? this.findNode(this.selectedId) : null;
        var canInside = !!(selectedNode && typeof this.isInsideTarget === 'function' && this.isInsideTarget(selectedNode));
        var displayName = '';
        if (selectedNode) {
            var rawName = selectedNode.name || controlLabel(String(selectedNode.type || '').replace('core.', '')) || selectedNode.id;
            displayName = rawName.length > 12 ? rawName.slice(0, 12) + '…' : rawName;
        }
        Array.from(select.options).forEach(function (option) {
            if (option.value === 'root') {
                option.textContent = wbText('wbSys232', '放到页面末尾');
                option.disabled = false;
            } else if (option.value === 'inside') {
                option.textContent = selectedNode
                    ? wbFormat(wbText('wbInsInNamed', '放进「{name}」里面'), { name: displayName })
                    : wbText('wbSys233', '放进所选容器里');
                option.disabled = !selectedNode || !canInside;
            } else if (option.value === 'before') {
                option.textContent = selectedNode
                    ? wbFormat(wbText('wbInsBefNamed', '放到「{name}」上方'), { name: displayName })
                    : wbText('wbSys234', '放到所选组件上方');
                option.disabled = !selectedNode;
            } else if (option.value === 'after') {
                option.textContent = selectedNode
                    ? wbFormat(wbText('wbInsAftNamed', '放到「{name}」下方'), { name: displayName })
                    : wbText('wbSys235', '放到所选组件下方');
                option.disabled = !selectedNode;
            }
        });
        var placement = this.getInsertPlacement();
        if (placement === 'inside' && selectedNode && !canInside) {
            placement = 'after';
            this.setInsertPlacement(placement);
        }
        select.value = placement;
        if (note) note.hidden = !!selectedNode;
        var wbSelect = window.WBUI?.select;
        if (wbSelect && typeof wbSelect.sync === 'function') wbSelect.sync(select);
    },
    // 游离节点诊断：结构型组件的 props 数组与 children 数量不一致时，
    // 多出来的子节点保存后会被丢弃（即「游离节点」）。列出 id 与修复动作，
    // 不自动改文档，避免误伤。
    renderOrphanDiagnostics() {
        var panel = document.getElementById('wb-diagnostics-body');
        if (!panel) return;
        var box = document.getElementById('wb-orphan-diagnostics');
        if (!box) {
            box = document.createElement('div');
            box.id = 'wb-orphan-diagnostics';
            panel.parentNode!.insertBefore(box, panel.nextSibling);
        }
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
        if (!orphans.length) {
            box.textContent = '';
            box.hidden = true;
            return;
        }
        box.hidden = false;
        box.textContent = '';
        var text = document.createElement('span');
        text.textContent = wbText('wbOrphanTip', '游离节点（children 与内容数组不一致，保存会丢失）：') + orphans.join('、') + '。';
        box.appendChild(text);
        var self = this;
        var repair = document.createElement('button');
        repair.type = 'button';
        repair.className = 'wb-btn wb-btn-primary wb-btn-sm';
        repair.setAttribute('data-wb-repair-orphans', '');
        repair.textContent = wbText('wbOrphanFix', '一键修复');
        repair.addEventListener('click', function () {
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
        box.appendChild(repair);
    },

    // ---------------- 组件库与插入 ----------------
    // 插入落点：默认「根级」，不再隐式跟随选中容器。可选 root/inside/before/after。
    // 落在选中节点前后时目标若不存在（已删除）自动回退根级，避免游离节点。
    setInsertPlacement(placement: InsertPlacement) {
        this.insertPlacement = placement;
        this.renderUI();
    },
    // getInsertPlacement 读取当前落点；实例工厂未初始化时按默认根级，
    // 避免改动 index.ts 也能得到确定的默认行为。
    getInsertPlacement(): InsertPlacement {
        return this.insertPlacement || 'root';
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
        var banner = document.createElement('div');
        banner.className = 'wb-backup-banner';
        var msg = document.createElement('span');
        msg.textContent = stale
            ? wbFormat(wbText('wbBackupStale', '检测到未保存的草稿备份（{time}）。服务端已有更新版本（版本 {version}），恢复将回退到备份版本。'), { time: savedAt, version: Number(this.draftVersion || 0) })
            : wbFormat(wbText('wbBackupFound', '检测到未保存的草稿备份（{time}）'), { time: savedAt });
        banner.appendChild(msg);
        var restore = document.createElement('button');
        restore.type = 'button'; restore.className = 'wb-btn wb-btn-primary wb-btn-sm';
        restore.textContent = wbText('wbBackupRestore', '恢复备份');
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
        var discard = document.createElement('button');
        discard.type = 'button'; discard.className = 'wb-btn wb-btn-ghost wb-btn-sm';
        discard.textContent = wbText('wbBackupDiscard', '丢弃');
        discard.addEventListener('click', function () { self.clearBackup(); banner.remove(); });
        banner.appendChild(restore);
        banner.appendChild(discard);
        document.body.appendChild(banner);
    },

};
