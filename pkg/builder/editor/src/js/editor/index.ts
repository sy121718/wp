// editor/index.ts — 可视化编辑器入口：组装各功能模块并启动。
//
//   core.ts               共享内核（meta/CSRF/通用控件/宿主适配注入）
//   catalog.ts            组件库算法内核（目录数据由应用注入）
//   methods/state.ts      视图动作、组件库、快照与草稿备份
//   methods/canvas.ts     画布直改、画布联动、剪贴板
//   methods/nodes.ts      节点查找、右键菜单、选择联动
//   methods/tree.ts       结构树
//   methods/inspector.ts  检查器面板与全部控件
//   methods/shortcuts.ts  快捷键与初始化
//   methods/api.ts        保存/发布经宿主适配
//
// 工具不 import 应用模块、不内置应用端点；业务操作全部在注入的 host 上。
import { meta, initialDoc, hostBlocks } from './core.js';
import { wbText } from './i18n.js';
import { createFeedback } from './feedback.js';
import { stateMethods } from './methods/state.js';
import { canvasMethods } from './methods/canvas.js';
import { nodesMethods } from './methods/nodes.js';
import { treeMethods } from './methods/tree.js';
import { inspectorMethods } from './methods/inspector.js';
import { apiMethods } from './methods/api.js';
import { workspaceMethods } from './methods/workspace.js';
import { panelsMethods } from './methods/panels.js';
import { shortcutsMethods } from './methods/shortcuts.js';
import { previewMethods } from './preview.js';
import type { EditorInstance } from './instance.ts';

/**
 * 实例的初始状态与基础方法。
 *
 * 分开声明是为了让 `Object.assign` 的两段各有明确类型：这一段必须满足
 * `EditorInstance` 里「不由方法模块提供」的那部分，缺一个字段编译期就报错。
 */
type InstanceCore = Omit<
    EditorInstance,
    | keyof typeof stateMethods | keyof typeof canvasMethods | keyof typeof nodesMethods
    | keyof typeof treeMethods | keyof typeof inspectorMethods | keyof typeof apiMethods
    | keyof typeof workspaceMethods | keyof typeof panelsMethods | keyof typeof shortcutsMethods
    | keyof typeof previewMethods
>;

/** editor 实例工厂：初始状态 + 各功能模块方法合并。 */
export function workbench(extraMethods?: Record<string, unknown>): EditorInstance {
    var core: InstanceCore & ThisType<EditorInstance> = {
        pageId: meta.pageId,
        draftVersion: meta.version,
        doc: initialDoc,

        device: 'desktop',
        previewState: 'default',
        tab: 'content',
        view: 'library',
        paletteOpen: { basic: true },
        libraryFilter: '',
        pendingInsertTarget: null,
        immersive: false,
        navigatorOpen: false,
        libraryCategory: 'basic',
        filter: '',
        busy: false,
        saveState: '',

        selectedId: '',
        selectedIds: [],
        selectedSlot: null,
        notice: '',
        feedback: createFeedback(),
        clipboard: null,
        styleClipboard: null,

        undoStack: [],
        redoStack: [],

        meta: meta,
        componentSchemas: {},

        _noticeTimer: undefined,
        _canvasTimer: undefined,
        _backupTimer: undefined,
        _patchSeq: 0,
        _treeRequest: 0,
        _inspectorReq: 0,
        _inspectorNode: null,
        _previewStates: [],
        _pluginPaletteRegistered: false,

        blocks() { return hostBlocks(); },
        get canUndo() { return this.undoStack.length > 0; },
        get canRedo() { return this.redoStack.length > 0; },
        statusText() {
            if (this.busy) return wbText('wbStBusy', '处理中…');
            if (this.notice) return this.notice;
            if (this.saveState === 'saved') return wbText('wbStSaved', '已保存');
            if (this.saveState === 'dirty') return wbText('wbStDirty', '有未保存修改');
            if (this.saveState === 'error') return wbText('wbStError', '操作失败');
            return wbText('wbStReady', '就绪');
        },
        setNotice(text: string) {
            var self = this;
            this.notice = text || '';
            this.renderUI();
            clearTimeout(this._noticeTimer);
            if (this.notice) {
                this._noticeTimer = setTimeout(function () { self.notice = ''; self.renderUI(); }, 6000);
            }
        },
    };
    return Object.assign(
        core,
        stateMethods, canvasMethods, nodesMethods,
        treeMethods, inspectorMethods, apiMethods,
        workspaceMethods, panelsMethods, shortcutsMethods, previewMethods, extraMethods || {},
    ) as EditorInstance;
}

// mount 装配并启动编辑器；extraMethods 是应用宿主提供的方法（媒体库、业务面板等）。
// 工具不自动 boot：宿主负责在配置 host / catalog / experience 后显式调用。
export function mount(extraMethods?: Record<string, unknown>): EditorInstance {
    if (window.__wb) return window.__wb;
    var wb = workbench(extraMethods);
    try {
        wb.init();
    } catch (error) {
        wb._initError = (error as Error && (error as Error).stack) || String(error);
        throw error;
    }
    window.__wb = wb;
    // 操作日志：几何拖拽/缩放最近 300 条落在 localStorage，主窗口可直接读取。
    (window as Window & {
        __wbOpLog?: () => unknown[];
        __wbOpLogClear?: () => void;
    }).__wbOpLog = () => {
        try {
            return JSON.parse(localStorage.getItem("go_wp:oplog:v1") || "[]");
        } catch {
            return [];
        }
    };
    (window as Window & { __wbOpLogClear?: () => void }).__wbOpLogClear = () => {
        try {
            localStorage.removeItem("go_wp:oplog:v1");
        } catch {
            /* 隐私模式忽略 */
        }
    };
    // meta 是编辑器自己的实时元数据（主题设置等会被面板就地更新）；
    // 业务侧的对象提供器必须读这一份，而不是重新解析 #wb-meta 数据岛 ——
    // 数据岛是页面加载时的事实，保存后面板再打开会提交旧值。
    wb.meta = meta;
    window.workbench = workbench;
    return wb;
}
