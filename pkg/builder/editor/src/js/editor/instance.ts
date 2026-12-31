// 编辑器实例的类型：所有方法模块靠 Object.assign 合成同一个对象，
// `this` 的实际类型只有在这里定义一次，各模块才有共同的收窄依据。
//
// 为什么不给每个方法写 `this: EditorInstance`：object literal 上加
// `& ThisType<EditorInstance>` 就能让整块方法的 `this` 变成实例类型，
// 一处声明胜过一百处标注，也不会出现「某模块漏标 this」的隐性缺口。
//
// 加方法的顺序：先在本接口写签名，再在方法模块里实现。实现与签名不符会
// 在编译期报错，这正是「方法集合一致性」这条规则要的东西。

import type {
    BlockSummary,
    BusinessPreset,
    ComponentSchemas,
    EditorPreset,
    EditorDocument,
    EditorMeta,
    ComponentNode,
} from './contracts.ts';

/** 画布设备预设。 */
export type Device = 'desktop' | 'tablet' | 'mobile';

/** 顶部面板页签。 */
export type EditorTab = string;

/** 侧栏仅允许切换已注册的面板。 */
export type EditorView = 'library' | 'edit' | 'settings' | 'global' | 'history' | 'diagnostics';

/** 保存状态机。 */
export type SaveState = '' | 'saved' | 'dirty' | 'error';

/** 节点在树中的位置：父节点 ID（顶层为空串）+ 兄弟下标。 */
export interface NodeLocation {
    node: ComponentNode;
    siblings: ComponentNode[];
    parent: ComponentNode | null;
    parentId: string;
    index: number;
}

/** 拖放落点。 */
export type DropPlacement = 'before' | 'after' | 'inside';

/** 节点选中选项：画布内直接点击/双击/右键传 scroll: false，避免编辑现场跳动。 */
export interface SelectOptions {
    scroll?: boolean;
    /** Ctrl/Shift 点击：在当前多选集合上增删，而不是替换。 */
    additive?: boolean;
}

/** 多选批量对齐方向。 */
export type BatchAlign = 'left' | 'center' | 'right' | 'top' | 'bottom';

/** 剪贴板内容：节点子树快照。 */
export type Clipboard = {mode: 'copy' | 'cut'; nodes: ComponentNode[]; primary: string} | null;

/** 样式剪贴板：从节点 props 里摘出的样式键值。 */
export type StyleClipboard = import('./style-clipboard.ts').StyleSample | null;

/** 预览状态名（default / 以及站点能力声明的内容态）。 */
export type PreviewState = string;

/** 可插入条目：组件库条目与全局引用条目共用。 */
export interface CanvasInsertItem {
    type: string;
    label?: string;
    hint?: string;
    props: Record<string, unknown>;
}

/** 树遍历回调：叶子需要兄弟数组与下标来定位。 */
export type WalkCallback = (node: ComponentNode, parent: ComponentNode | null, siblings: ComponentNode[], index: number) => void | boolean;

/** 对齐动作（结构型组件的 children ↔ props 数组同步）。 */
export interface AlignAction {
    op: 'insert' | 'remove' | 'move';
    index: number;
    to?: number;
}

/** 槽位选择帧：桥接层上报的槽位事实。 */
export interface SlotFrame {
    slot?: unknown;
    ref?: unknown;
    refKind?: unknown;
    id?: unknown;
    degrade?: unknown;
}

/** 槽位运行态：页面里没有它的节点，只记录引用与可编辑目标。 */
export interface SlotState {
    slot: string;
    ref: string;
    refKind: string;
    nodeId: string;
    degradable: boolean;
}

export interface CanvasController {
    // ---------------- 画布（methods/canvas） ----------------
    textFieldOf(type: string): string | null;
    applyCanvasField(id: string, field: string, value: string): boolean;
    handleCanvasCtx(id: string, op: string, value: string): void;
    presetList(): EditorPreset[];
    presetIdentity(preset: EditorPreset): string;
    openBusinessPreset(preset: BusinessPreset): void;
    cloneBlock(block: BlockSummary): Promise<unknown>;
    renderPalette(): void;
    renderPaletteComponents(): void;
    renderPaletteBlocks(): void;
    slotRoleOf(blockID: string): string;
    globalRefItem(b: BlockSummary): CanvasInsertItem;
    insertBlockClone(b: BlockSummary): void;
    resolveDropItem(type: string, dataTransfer: DataTransfer | null): CanvasInsertItem | undefined;
    makeIdAllocator(): (base: string) => string;
    insertComponent(item: CanvasInsertItem, targetID?: string | null, placement?: DropPlacement | 'left' | 'right'): void;
    insertPreset(preset: EditorPreset): void;
    refreshCanvas(): void;
    flushCanvas(): void;
    submitCanvas(): void;
    fetchCanvasHTML(): Promise<string>;
    patchCanvas(nodeId: string): void;
    bindCanvasDrop(): void;
    highlightInCanvas(id: string, firstInstance?: boolean): void;
    scrollCanvasToNode(id: string): void;
    replayCanvasMotion(): void;
    newId(base: string): string;
    prepareInsertedNodes(nodes: ComponentNode[]): void;
    deepCopyStripMeta(node: ComponentNode): ComponentNode;
    copyNode(): void;
    cutNode(): void;
    pasteInto(parentId: string): void;
    pasteAfter(nodeId: string): void;
    copyStyle(part?: import('./style-clipboard.ts').StylePart): void;
    pasteStyle(): void;
    duplicate(): void;
    deleteSelected(): void;
    batchAlignSelection(mode: BatchAlign): void;
    batchDistributeSelection(axis: 'x' | 'y'): void;
    batchToggleSelectionHidden(): void;
    batchToggleSelectionLocked(): void;
    groupSelection(): void;
    applyBridgeEditorOp(msg: Record<string, unknown>): void;
    applyBridgeGeometryCommit(msg: Record<string, unknown>): void;
    applyBridgeBatchOp(msg: Record<string, unknown>): void;
}

export interface NodeController {
    // ---------------- 节点查找与移动（methods/nodes） ----------------
    walk(list: ComponentNode[], fn: WalkCallback, parent?: ComponentNode | null): boolean;
    findNode(id: string): ComponentNode | null;
    findParent(id: string): ComponentNode | null;
    findLocation(id: string): NodeLocation | null;
    isInsideTarget(node: ComponentNode | null | undefined): boolean;
    syncAlignFromChildren(parent: ComponentNode, action: AlignAction): boolean;
    removeById(id: string): NodeLocation | null;
    containsNode(node: ComponentNode, id: string): boolean;
    maxDepth(node: ComponentNode | null | undefined): number;
    moveNode(sourceID: string, targetID: string, placement: DropPlacement): void;
    showNodeMenu(x: number, y: number, node: ComponentNode): void;
    moveNodeOrder(id: string, dir: number): void;
    normalizeSelection(): string[];
    select(id: string, options?: SelectOptions): void;
    selectMany(ids: string[], primaryId?: string): void;
    exitMultiSelection(): boolean;
    selectSlotFrame(frame: SlotFrame): void;
}

export interface InspectorController {
    // ---------------- 检查器（methods/inspector） ----------------
    invalidateInspector(): void;
    fetchInspectorPanel(node: ComponentNode, panel: Element, done: () => void, reason?: 'tab'): void;
    arrangeInspector(ctx: import('./methods/controls/base.ts').ControlContext): void;
    bindInspector(): void;
    refreshFieldHints(): void;
    applyLinkedFields(changedPath: string): boolean;
    syncInspector(reason?: 'tab'): void;
}

export interface WorkspaceController {
    initWorkspace(): void;
    setMobilePanel(open: boolean): void;
    toggleNavigator(open: boolean): void;
    setPreviewMode(mode: boolean): void;
    syncCanvasState(): void;
}

export interface PanelController {
    // ---------------- 面板与工作区 ----------------
    showPanel(name: EditorView): void;
    showLibraryPanel(): void;
    showEditPanel(): void;
    renderSlotPanel(): void;
    showLibrary(): void;
    showEdit(): void;
}

export interface StateController {
    // ---------------- 视图动作与快照（methods/state） ----------------
    setDevice(d: Device): void;
    bindStateControls(): void;
    renderInsertPlacement(): void;
    renderOrphanDiagnostics(): void;
    renderUI(): void;
    registerPluginPalette(): void;
    snapshot(): void;
    commitPendingHistory(): void;
    undo(): void;
    redo(): void;
    backupKey(): string;
    backupDoc(): void;
    clearBackup(): void;
    maybeOfferBackup(): void;
}

/**
 * 编辑器实例。
 *
 * 字段部分对应 index.js 里的初始状态字面量；方法部分由各方法模块提供。
 * 两部分合起来才是完整实例 —— 任何一侧漏写，`Object.assign` 之后就是运行时
 * 的 undefined，因此这里要求两边都齐全。
 */
export interface EditorInstance extends CanvasController, NodeController, InspectorController, PanelController, StateController, WorkspaceController {
    // ---------------- 状态 ----------------
    pageId: string;
    draftVersion: EditorMeta['version'];
    doc: EditorDocument;

    device: Device;
    previewState: PreviewState;
    tab: EditorTab;
    view: EditorView;
    paletteOpen: Record<string, boolean>;
    libraryFilter: string;
    pendingInsertTarget: { id: string; placement: DropPlacement } | null;
    insertPlacement?: 'root' | DropPlacement;
    _bridgeDocRev?: number;
    _canvasBridgeAlive?: boolean;
    _canvasScroll?: { x: number; y: number } | null;
    _restoringCanvasScroll?: boolean;
    _pendingPatchIds?: Set<string> | null;
    _historyCapture?: import('./history-patch.ts').DocumentCapture | null;
    immersive: boolean;
    navigatorOpen: boolean;
    libraryCategory: string;
    filter: string;
    busy: boolean;
    saveState: SaveState;
    _saveRunning?: Promise<boolean>;
    _draftFailed?: boolean;
    _exitPending?: boolean;

    selectedId: string;
    /** 多选集合；selectedId 仍保持为最后操作的主选节点。 */
    selectedIds: string[];
    selectedSlot: SlotState | null;
    notice: string;
    feedback?: import('./feedback.ts').EditorFeedback;
    clipboard: Clipboard;
    _pendingScrollNodeId?: string;
    styleClipboard: StyleClipboard;

    undoStack: import('./history-patch.ts').HistoryStep[];
    redoStack: import('./history-patch.ts').HistoryStep[];

    /** 编辑器自己的实时元数据（主题设置等会被面板就地更新）。 */
    meta: EditorMeta;
    /** 组件控件表（由应用注入的 #wb-schemas 解析而来）。 */
    componentSchemas: ComponentSchemas;

    // ---------------- 内部计时器与请求句柄 ----------------
    _noticeTimer: ReturnType<typeof setTimeout> | undefined;
    _canvasTimer: ReturnType<typeof setTimeout> | undefined;
    _backupTimer: ReturnType<typeof setTimeout> | undefined;
    _autoSaveTimer?: ReturnType<typeof setTimeout>;
    _patchSeq: number;
    _canvasPatches?: Map<string, number>;
    _geometryPendingPatch?: number;
    _gestureHadPending?: boolean;
    _gestureActive?: boolean;
    _treeRequest: number;
    _inspectorReq: number;
    _inspectorNode: ComponentNode | null;
    _previewStates: PreviewState[];
    _previewStatesRequest?: number;
    _canvasNeedsFull?: boolean;
    _pluginPaletteRegistered: boolean;
    _initError?: string;
    /** 表单字段面板当前展开的条目下标（面板重渲染后恢复展开态）。 */
    _formEditingIndex?: number;

    // ---------------- 基础方法 ----------------
    /** 宿主提供的全局块清单。 */
    blocks(): BlockSummary[];
    readonly canUndo: boolean;
    readonly canRedo: boolean;
    statusText(): string;
    setNotice(text: string): void;

    // ---------------- 结构树（methods/tree） ----------------
    renderTreeFragment(rootUl: Element): void;
    bindTree(rootUl: Element): void;
    localizeTree(rootUl: Element): void;
    renderThemeStructure(rootUl: Element): void;
    markTreeSelection(): void;
    renderTree(): void;
    renameNode(id: string): void;
    toggleHidden(id: string): void;
    toggleLocked(id: string): void;

    // ---------------- 快捷键 ----------------
    onKeydown(e: KeyboardEvent): void;
    init(): void;
    toggleImmersive(): void;

    // ---------------- 保存与发布（methods/api） ----------------
    request(url: string, body: unknown): Promise<Record<string, unknown>>;
    persistDraft(savedDocument: string): Promise<Record<string, unknown>>;
    saveDraft(): Promise<boolean>;
    /** 空闲自动保存调度：重置计时，编辑停顿后走 saveDraft 同一排队链路。 */
    scheduleAutoSave(): void;
    afterSave(data: Record<string, unknown>, savedDocument: string): void;
    publishFlow(): Promise<boolean>;
    buildAndPublish(): void;

    // ---------------- 预览（preview） ----------------
    syncPreviewControls(): void;
    setPreviewState(state: PreviewState): void;
    initPreviewControls(): void;

    // ---------------- 设置与诊断面板（由扩展注入，可能不存在） ----------------
    contextProjectId?(): string | null;
    renderSettingsPanel?(ctx?: Element): void;
    renderGlobalPanel?(ctx?: Element): void;
    renderDiagnosticsPanel?(ctx?: Element): void;
    syncDiagnostics?(): void;
    initMediaPicker?(...args: unknown[]): void;
    loadMediaList?(...args: unknown[]): void;
    loadHistory?(...args: unknown[]): void;
    /**
     * 媒体库选择器（宿主应用注入）：回传资源地址，以及可选的媒体 id 与原始附件对象
     * （附件插入要拿 file_name 当链接文字）。媒体单一入口：任何媒体都从这里选。
     */
    openMediaPicker?(onPick: (url: string, id?: string, item?: unknown) => void): void;
    /**
     * 媒体库选择器（多选，宿主应用注入）：一次挑多张，回传地址与被选附件对象。
     * 「一组图」的字段（图集）用它；宿主没注入时调用方退化成反复单选，不报错。
     */
    openMediaPickerMulti?(onPick: (urls: string[], items?: unknown[]) => void): void;
}

/**
 * 方法模块的声明辅助：挑出本模块负责的成员，并要求实现齐全。
 *
 * 用法（state.ts）：
 *
 *   export const stateMethods: EditorMethods<'setDevice' | 'renderUI'> & ThisType<EditorInstance> = { ... }
 *
 * `ThisType` 让对象字面量里的 `this` 变成 EditorInstance，因此方法体里
 * `this.renderUI()` 这类互调是有类型的；`EditorMethods` 让实现与签名对账。
 */
export type EditorMethods<K extends keyof EditorInstance> = Pick<EditorInstance, K>;

/** 供方法模块统一引用的实例类型别名。 */
export type EditorThis = EditorInstance;
