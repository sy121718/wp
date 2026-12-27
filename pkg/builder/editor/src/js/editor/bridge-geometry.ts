/**
 * editor/bridge-geometry.ts — 几何编辑层在画布 iframe（sandbox 不透明源）内的宿主适配。
 *
 * 由画布桥脚本（editor_bridge.ts）打包引入：
 *   · 父页在 wb-editor-state 里同步 doc / device / 选中 / immersive / busy；
 *   · 几何控制器（geometry-canvas.ts）在本模块注册的虚拟画布帧上安装，直接操作
 *     画布自己的 DOM（测量、拖动、缩放、参考线），不再需要父页跨文档访问；
 *   · 模型写操作（snapshot / renderUI / select / duplicate …）经 dispatch 回父页执行；
 *   · 几何提交（commitGeometryEdit / submitGeometryCommit）经 __wbRemoteCommit 回父页，
 *     由父页做测量校验、日志与落地（见 geometry-inspector.ts 的 remote 分支）。
 */
import { installGeometry, cancelGeometry, refreshGeometry } from "./geometry-canvas.js";
import { applyGeometryPreview } from "./geometry-present.js";
import { alignKeyOf, alignIsPlain } from "./catalog.js";
import { registerCanvasFrame } from "./canvas-frame.js";
import type { EditorInstance, Device } from "./instance.ts";
import type { ComponentNode, EditorDocument } from "./contracts.ts";

export interface BridgeGeometryState {
    selectedInstance?: (id:string)=>HTMLElement|null;
    layoutLabels?: import('./grid-layout.ts').LayoutLabels;
    doc: EditorDocument | null;
    device: Device;
    selectedId: string;
    selectedIds: string[];
    immersive: boolean;
    busy: boolean;
    docRev: number;
}

type Dispatch = (op: string, payload?: Record<string, unknown>) => void;

var dispatch: Dispatch = function () {};
var state: BridgeGeometryState = {
    doc: null,
    device: "desktop",
    selectedId: "",
    selectedIds: [],
    immersive: false,
    busy: false,
    docRev: 0,
};
var installed = false;
var saveState = "saved";
var lastNotice = "";

/** configureBridgeGeometry 由桥脚本注入发送函数（信封 + 令牌）。 */
export function configureBridgeGeometry(send: Dispatch): void {
    dispatch = send;
}

function findNodeIn(list: ComponentNode[] | null | undefined, id: string): ComponentNode | null {
    for (const node of list || []) {
        if (node.id === id) return node;
        const child = findNodeIn(node.children, id);
        if (child) return child;
    }
    return null;
}

function findParentIn(list: ComponentNode[] | null | undefined, id: string): ComponentNode | null {
    for (const node of list || []) {
        if ((node.children || []).some((c) => c.id === id)) return node;
        const found = findParentIn(node.children, id);
        if (found) return found;
    }
    return null;
}

const adapters = new WeakMap<object, EditorInstance>();

function adapter(): EditorInstance {
    const key = state as unknown as object;
    const existing = adapters.get(key);
    if (existing) return existing;
    const self = {
        __wbRemote: true,
        __wbRemoteCommit(kind: string, payload: Record<string, unknown>) {
            dispatch("geometry-commit", { kind: kind, ...payload });
        },
        __wbRemoteBatch(op: string, payload: Record<string, unknown>) {
            dispatch("batch-op", { op: op, ...payload });
        },
        __wbRemoteGesture(phase: "begin" | "cancel", keep?: boolean) {
            dispatch(phase === "begin" ? "geometry-gesture-begin" : "geometry-gesture-cancel", { keep: !!keep });
        },
        get doc() { return state.doc; },
        get device() { return state.device; },
        get selectedId() { return state.selectedId; },
        get selectedIds() { return state.selectedIds; },
        get immersive() { return state.immersive; },
        get busy() { return state.busy; },
        get view() { return "edit"; },
        get saveState() { return saveState; },
        set saveState(v: string) { saveState = v; dispatch("save-state", { value: v }); },
        feedback: {
            reject(cause: import('./feedback.ts').CanvasRejection) { dispatch('rejected', { cause }); },
        },
        get notice() { return lastNotice; },
        set notice(v: string) { lastNotice = String(v || ""); dispatch("notice", { text: lastNotice }); },
        get tab() { return ""; },
        set tab(v: string) { dispatch("tab", { tab: String(v) }); },
        rulerVisible: true,
        _canvasTimer: undefined,
        _patchSeq: 0,
        _geometryPendingPatch: undefined,
        findNode(id: string) { return findNodeIn(state.doc ? state.doc.root : [], id); },
        findParent(id: string) { return findParentIn(state.doc ? state.doc.root : [], id); },
        isInsideTarget(node: ComponentNode | null | undefined): boolean {
            if (!node) return false;
            if ([
                "core.container", "core.dialog", "core.bottomsheet", "core.slider",
                "core.marquee", "core.cardstack", "core.slot", "core.collectionLoop",
                "core.tabs", "core.accordion",
            ].includes(node.type)) return true;
            return !!alignKeyOf(node.type) && !alignIsPlain(node.type);
        },
        normalizeSelection() { return state.selectedIds.slice(); },
        snapshot() { dispatch("snapshot", {}); },
        backupDoc() { dispatch("backup-doc", { editor: state.doc ? state.doc.editor : null }); },
        renderUI() { dispatch("render-ui", {}); },
        renderTree() { dispatch("render-tree", {}); },
        syncInspector() { dispatch("sync-inspector", {}); },
        select(id: string, opts?: { scroll?: boolean }) { dispatch("select", { id: id, scroll: !!(opts && opts.scroll) }); },
        selectMany(ids: string[], primary?: string) { dispatch("select-many", { ids: ids, primary: primary || "" }); },
        duplicate() { dispatch("duplicate", {}); },
        deleteSelected() { dispatch("delete-selected", {}); },
        showEditPanel() { dispatch("show-edit-panel", {}); },
        showEdit() { dispatch("show-edit", {}); },
        refreshCanvas() { dispatch("refresh-canvas", {}); },
        patchCanvas(id: string) { dispatch("patch-canvas", { id: id }); },
        flushCanvas() { dispatch("flush-canvas", {}); },
        invalidateInspector() { dispatch("invalidate-inspector", {}); },
        onKeydown(e: KeyboardEvent) {
            dispatch("keydown", { key: e.key, shiftKey: !!e.shiftKey, ctrlKey: !!e.ctrlKey, metaKey: !!e.metaKey, altKey: !!e.altKey, fromCanvas: true });
        },
    };
    const typed = self as unknown as EditorInstance;
    adapters.set(key, typed);
    return typed;
}

let virtualFrame: HTMLIFrameElement | null = null;

/** canvasFrameVirtual 是 iframe 内视角的画布帧：文档与窗口就是当前 iframe 本身。 */
export function canvasFrameVirtual(): HTMLIFrameElement {
    if (virtualFrame) return virtualFrame;
    const doc = document;
    const win = window;
    // outer 文档角色：几何控制器把工具条/标尺/参考线挂在它上面；iframe 内没有父页的
    // #wb-inspector/.wb-main/画布包裹层，查询返回 null，事件监听改为由 doc 承担（
    // 避免把 pointermove/pointerup 在同一个 document 上重复注册）。
    const outer = {
        createElement: (tag: string) => doc.createElement(tag),
        body: doc.body,
        querySelector: () => null,
        getElementById: () => null,
        addEventListener: (type: string, fn: EventListenerOrEventListenerObject, opts?: boolean | AddEventListenerOptions) =>
            doc.addEventListener(type, fn, opts),
        removeEventListener: (type: string, fn: EventListenerOrEventListenerObject, opts?: boolean | EventListenerOptions) =>
            doc.removeEventListener(type, fn, opts),
    };
    const datasetStore: Record<string, string> = {};
    const datasetProxy = new Proxy(datasetStore, {
        set(target, prop, value) {
            target[String(prop)] = String(value);
            dispatch("canvas-dataset", { key: String(prop), value: String(value) });
            return true;
        },
        deleteProperty(target, prop) {
            delete target[String(prop)];
            dispatch("canvas-dataset-delete", { key: String(prop) });
            return true;
        },
    });
    const frame = {
        contentDocument: doc,
        contentWindow: win,
        ownerDocument: outer,
        parentElement: { style: {} },
        dataset: datasetProxy,
        get clientWidth() { return win.innerWidth; },
        get clientHeight() { return win.innerHeight; },
        getBoundingClientRect: () => ({
            x: 0, y: 0, left: 0, top: 0,
            right: win.innerWidth, bottom: win.innerHeight,
            width: win.innerWidth, height: win.innerHeight,
        }),
        addEventListener: (type: string, fn: EventListenerOrEventListenerObject, opts?: boolean | AddEventListenerOptions) =>
            win.addEventListener(type, fn, opts),
        removeEventListener: (type: string, fn: EventListenerOrEventListenerObject, opts?: boolean | EventListenerOptions) =>
            win.removeEventListener(type, fn, opts),
    };
    virtualFrame = frame as unknown as HTMLIFrameElement;
    registerCanvasFrame(virtualFrame);
    return virtualFrame;
}

/** installBridgeGeometry 每次 wb-editor-state 到达时调用：首次安装几何控制器，之后刷新。 */
export function installBridgeGeometry(next: BridgeGeometryState): void {
    // postMessage 每次都会反序列化出新对象；文档内容未变时保留原引用，
    // 避免非文档更新（如 notice/选中同步）导致进行中的手势因 doc !== g.model 被取消。
    if (!state.doc || !next.doc || JSON.stringify(state.doc) !== JSON.stringify(next.doc)) {
        state.doc = next.doc;
    }
    state.device = next.device;
    state.selectedId = next.selectedId;
    state.selectedIds = next.selectedIds;
    state.immersive = next.immersive;
    state.busy = next.busy;
    state.docRev = next.docRev;
    if (!installed) {
        if (!next.doc) return;
        installed = true;
        installGeometry(adapter(), canvasFrameVirtual(), next.layoutLabels, next.selectedInstance);
        return;
    }
    refreshGeometry(adapter());
}

export function cancelBridgeGeometry(): void {
    if (installed) {
        cancelGeometry(adapter());
        refreshGeometry(adapter());
    }
}

export function refreshBridgeGeometry(): void {
    if (installed) refreshGeometry(adapter());
}

export function syncBridgeGeometryDocument(model: EditorDocument): void {
    // 诊断数据集（与旧父页 dataset 对齐）：经代理同步回父页 #wb-canvas.dataset。
    try { (canvasFrameVirtual().dataset as Record<string, string>).geometryDocument = JSON.stringify(model); } catch (_) { /* 忽略 */ }
    refreshGeometry(adapter());
}

export function applyBridgeGeometryPreview(html: string, model: EditorDocument): void {
    applyGeometryPreview(document, html, model);
    syncBridgeGeometryDocument(model);
}

export function bridgeGeometryDocRev(): number {
    return state.docRev;
}
