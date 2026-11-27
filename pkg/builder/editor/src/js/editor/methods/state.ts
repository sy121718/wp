import { observeGeometrySnapshot, rebaseGeometryJournal } from '../geometry-journal.js';
import { invalidateGeometry } from '../geometry-epoch.js';
import { cancelGeometry, refreshGeometry, installGeometry } from '../geometry-canvas.js';
// editor/methods/state.js — 视图动作 / 组件库 / 快照与草稿备份（docs/09 §3 拆分）。
// 方法以 `this` 互调，由 index.js 用 Object.assign 合并为同一个 workbench 实例。
import { meta, paletteItems, paletteGroups } from '../core.js';
import type { EditorInstance, EditorMethods, Device } from '../instance.js';
import type { EditorDocument } from '../contracts.js';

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
};

/** meta 上应用额外写入的键（EditorMeta 不声明，但运行时存在）。 */
type MetaWithPlugins = typeof meta & { plugins?: PluginItem[] };

export const stateMethods: EditorMethods<
    | 'setDevice' | 'renderUI' | 'registerPluginPalette' | 'snapshot' | 'undo' | 'redo'
    | 'backupKey' | 'backupDoc' | 'clearBackup' | 'maybeOfferBackup'
> &
    ThisType<StateThis> = {
    // ---------------- 视图动作 ----------------
    // 设备预设：画布宽度 → iframe 视口宽度，媒体查询自动命中对应断点。
    // bp 仅用于画布外框样式（desktop/tablet/mobile 三档真实断点）。
    setDevice(d) {
 cancelGeometry(this);
        this.device = d;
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
        var label = document.getElementById('wb-device-label');
        if (label) label.textContent = { desktop: '响应式', tablet: '平板 · 768 px', mobile: '手机 · 375 px' }[d] || '响应式';
        // 顶栏切换设备时检查器就地重渲染，响应式控件按新端重读值。
        // 初始化阶段还没有选中节点，必须不触发（否则空面板也会去拉片段）。
        if (this.selectedId && document.getElementById('inspector-panel') && this.syncInspector) {
            this.syncInspector();
        }
    },
    renderUI() {
        var status = document.getElementById('wb-status');
        if (status) { status.textContent = this.statusText(); status.dataset.state = this.busy ? 'busy' : this.saveState; }
        var undo = document.getElementById('wb-undo') as HTMLButtonElement | null;
        if (undo) undo.disabled = !this.canUndo;
        var redo = document.getElementById('wb-redo') as HTMLButtonElement | null;
        if (redo) redo.disabled = !this.canRedo;
        var busy = this.busy;
        ['wb-save-draft', 'wb-publish'].forEach(function (id) {
            var button = document.getElementById(id) as HTMLButtonElement | null;
            if (button) button.disabled = !!busy;
        });
        if (this.syncCanvasState) this.syncCanvasState();
    },

    // ---------------- 组件库与插入 ----------------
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
            if (types.length) paletteGroups.push({ key: 'plugins', title: '插件组件', types: types });
        }
    },
    // ---------------- 快照与提交 ----------------
    snapshot() {
        observeGeometrySnapshot(this as unknown as EditorInstance);
        invalidateGeometry(this);
        this.undoStack.push(JSON.stringify(this.doc));
        if (this.undoStack.length > 100) this.undoStack.shift();
        this.redoStack.length = 0;
        this.saveState = 'dirty';
        this.notice = '';
        this.backupDoc();
    },
    undo() {

 cancelGeometry(this);
        var prev = this.undoStack.pop();
        if (!prev) return;
        this.invalidateInspector();
        this.redoStack.push(JSON.stringify(this.doc));
        this.doc = JSON.parse(prev) as EditorDocument;
 rebaseGeometryJournal(this as unknown as EditorInstance);
        this.renderTree(); this.refreshCanvas(); this.syncInspector();
        this.saveState = 'dirty';
        this.notice = '';
        this.backupDoc();
        this.renderUI();
    },
    redo() {

 cancelGeometry(this);
        var next = this.redoStack.pop();
        if (!next) return;
        this.invalidateInspector();
        this.undoStack.push(JSON.stringify(this.doc));
        this.doc = JSON.parse(next) as EditorDocument;
 rebaseGeometryJournal(this as unknown as EditorInstance);
        this.renderTree(); this.refreshCanvas(); this.syncInspector();
        this.saveState = 'dirty';
        this.notice = '';
        this.backupDoc();
        this.renderUI();
    },

    // ---------------- 本地草稿备份（崩溃恢复） ----------------
    // 每次 AST 变更（snapshot/undo/redo）后节流写入 localStorage：
    // 页面误关/崩溃/刷新丢失时可在下次打开时恢复。保存成功即清除。
    backupKey() {
        return 'wb-backup-' + meta.pageId + '-' + (meta.saveBase || 'page');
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
        var savedAt = backup.savedAt ? new Date(backup.savedAt).toLocaleString() : '未知时间';
        var banner = document.createElement('div');
        banner.className = 'wb-backup-banner';
        var msg = document.createElement('span');
        msg.textContent = '检测到未保存的草稿备份（' + savedAt + '）';
        banner.appendChild(msg);
        var restore = document.createElement('button');
        restore.type = 'button'; restore.className = 'wb-btn wb-btn-primary wb-btn-sm';
        restore.textContent = '恢复备份';
        restore.addEventListener('click', function () {

            self.doc = backup!.doc!;
 rebaseGeometryJournal(self as unknown as EditorInstance);
            self.draftVersion = backup!.version || self.draftVersion;
            self.selectedId = null;
            self.saveState = 'dirty';
            self.renderTree(); self.flushCanvas(); self.syncInspector(); self.renderUI();
            banner.remove();
        });
        var discard = document.createElement('button');
        discard.type = 'button'; discard.className = 'wb-btn wb-btn-ghost wb-btn-sm';
        discard.textContent = '丢弃';
        discard.addEventListener('click', function () { self.clearBackup(); banner.remove(); });
        banner.appendChild(restore);
        banner.appendChild(discard);
        document.body.appendChild(banner);
    },

};
