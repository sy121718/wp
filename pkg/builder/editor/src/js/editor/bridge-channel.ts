/**
 * editor/bridge-channel.ts — 父页与画布 iframe（sandbox 不透明源）之间的消息通道。
 *
 * 契约见 docs/editor-preview-isolation.md：
 *   · 信封 {wb:'editor-bridge', v:1, token, type, ...}；
 *   · targetOrigin 一律 '*'（不透明源不匹配任何 origin 字符串，实测父→子用
 *     location.origin 不会送达）；
 *   · 身份只按 event.source 判定：父页要求 event.source === 画布 contentWindow，
 *     画布内桥脚本要求 event.source === window.parent；
 *   · 父页在每次 iframe load 后生成新 token 并以 wb-bridge-init 下发。
 */
export interface BridgeMessage {
    wb: string;
    v: number;
    token?: string;
    type: string;
    [key: string]: unknown;
}

type BridgeHandler = (msg: BridgeMessage) => void;

const PROTOCOL = 'editor-bridge';
const VERSION = 1;
const QUERY_TIMEOUT_MS = 3000;

var bridgeToken = '';
var sequence = 0;
var installed = false;
var handlers: BridgeHandler[] = [];
var pending = new Map<number, { resolve: (value: unknown) => void; reject: (reason: Error) => void; timer: number }>();

export function canvasFrame(): HTMLIFrameElement | null {
    return document.getElementById('wb-canvas') as HTMLIFrameElement | null;
}

function newToken(): string {
    var buf = new Uint8Array(16);
    crypto.getRandomValues(buf);
    return Array.prototype.map.call(buf, function (b: number) { return ('0' + b.toString(16)).slice(-2); }).join('');
}

function envelope(type: string, payload?: Record<string, unknown>): BridgeMessage {
    var msg: Record<string, unknown> = { wb: PROTOCOL, v: VERSION, type: type };
    if (bridgeToken) msg.token = bridgeToken;
    if (payload) Object.keys(payload).forEach(function (k) { msg[k] = payload[k]; });
    return msg as BridgeMessage;
}

/** postToCanvas 向画布发送一条父→子消息；画布尚未就绪时返回 false。 */
export function postToCanvas(type: string, payload?: Record<string, unknown>): boolean {
    var frame = canvasFrame();
    if (!frame || !frame.contentWindow) return false;
    frame.contentWindow.postMessage(envelope(type, payload), '*');
    return true;
}

/** 异步响应只送回原来的画布文档，换页后丢弃旧结果。 */
export function replyToCanvas(request: BridgeMessage, type: string, payload: Record<string, unknown>): void {
    if (bridgeToken && request.token === bridgeToken) postToCanvas(type, payload);
}

var initRetry: number | null = null;
var initRetriesLeft = 0;

function clearInitRetry(): void {
    if (initRetry !== null) { window.clearTimeout(initRetry); initRetry = null; }
}

function postInit(): void {
    var frame = canvasFrame();
    if (!frame || !frame.contentWindow) return;
    frame.contentWindow.postMessage({ wb: PROTOCOL, v: VERSION, token: bridgeToken, type: 'wb-bridge-init' }, '*');
}

/** sendBridgeInit 为本次画布文档重新生成令牌并下发 init（每次 iframe load 调用）。 */
export function sendBridgeInit(onTimeout?: () => void): void {
    var frame = canvasFrame();
    if (!frame || !frame.contentWindow) return;
    clearInitRetry();
    bridgeToken = newToken();
    initRetriesLeft = 10;
    postInit();
    var retry = function (): void {
        initRetry = null;
        if (initRetriesLeft-- <= 0) { onTimeout?.(); return; }
        postInit();
        initRetry = window.setTimeout(retry, 300);
    };
    initRetry = window.setTimeout(retry, 300);
}

/** 只投递编辑辅助层需要的语义色，独立于文档同步、版本号与撤销历史。 */
function sendToolPalette(): void {
    if (!bridgeToken) return;
    const css = getComputedStyle(document.documentElement);
    const read = (name: string) => css.getPropertyValue(name).trim();
    postToCanvas('wb-tool-palette', {
        ink: read('--sky-c-text'), surface: read('--sky-c-bg-elev'),
        muted: read('--sky-c-text-mute'), divider: read('--sky-c-border'),
        hover: read('--sky-c-bg-hover'), action: read('--sky-c-primary'),
        contrast: read('--ui-on-primary'), line: read('--ui-overlay-line'),
        guide: read('--ui-overlay-guide')
    });
}

/** onCanvasMessage 订阅通过校验的画布→父页消息（含所有业务类型与查询应答之外的消息）。 */
export function onCanvasMessage(handler: BridgeHandler): void {
    handlers.push(handler);
}

function dispatch(msg: BridgeMessage): void {
    handlers.forEach(function (h) {
        try { h(msg); } catch (err) { console.error('画布消息处理失败', err); }
    });
}

function settleQuery(d: BridgeMessage): boolean {
    if (d.type !== 'wb-query-result') return false;
    var reqId = typeof d.reqId === 'number' ? d.reqId : -1;
    var slot = pending.get(reqId);
    if (!slot) return true;
    pending.delete(reqId);
    clearTimeout(slot.timer);
    if (d.ok) slot.resolve(d.value);
    else slot.reject(new Error(typeof d.error === 'string' ? d.error : '画布查询失败'));
    return true;
}

function acceptMessage(ev: MessageEvent): BridgeMessage | null {
    var frame = canvasFrame();
    if (!frame || !frame.contentWindow || ev.source !== frame.contentWindow) return null;
    var raw = ev.data as Record<string, unknown> | null;
    if (!raw || typeof raw !== 'object') return null;
    if (raw.wb !== PROTOCOL || raw.v !== VERSION || typeof raw.type !== 'string') return null;
    if (raw.type === 'wb-bridge-hello') return null;
    if (raw.type === 'wb-bridge-ready') {
        if (raw.token !== bridgeToken) return null;
        clearInitRetry();
        return raw as BridgeMessage;
    }
    if (!bridgeToken || raw.token !== bridgeToken) return null;
    return raw as BridgeMessage;
}

/** installBridgeChannel 挂载一次全局 message 监听；校验来源、信封与令牌后分发。 */
export function installBridgeChannel(): void {
    if (installed) return;
    installed = true;
    window.addEventListener('wb:theme-change', sendToolPalette);
    window.addEventListener('message', function (ev: MessageEvent) {
        var frame = canvasFrame();
        if (!frame || !frame.contentWindow || ev.source !== frame.contentWindow) return;
        var raw = ev.data as Record<string, unknown> | null;
        if (!raw || raw.wb !== PROTOCOL || raw.v !== VERSION) return;
        if (raw.type === 'wb-bridge-hello') {
            // 桥脚本就绪（含父页监听安装较晚时的补握手）：重新生成令牌并下发 init。
            sendBridgeInit();
            return;
        }
        var msg = acceptMessage(ev);
        if (!msg) return;
        if (msg.type === 'wb-bridge-ready') sendToolPalette();
        if (settleQuery(msg)) return;
        dispatch(msg);
    });
}

/** requestCanvas 向画布发起 wb-query 并等待 wb-query-result。 */
export function requestCanvas<T = unknown>(op: string, args?: Record<string, unknown>, timeoutMs = QUERY_TIMEOUT_MS): Promise<T> {
    return new Promise<T>(function (resolve, reject) {
        var reqId = ++sequence;
        var timer = window.setTimeout(function () {
            pending.delete(reqId);
            reject(new Error('画布查询超时：' + op));
        }, timeoutMs);
        pending.set(reqId, { resolve: resolve as (value: unknown) => void, reject: reject, timer: timer });
        if (!postToCanvas('wb-query', { reqId: reqId, op: op, args: args || {} })) {
            pending.delete(reqId);
            clearTimeout(timer);
            reject(new Error('画布尚未就绪：' + op));
        }
    });
}

/** waitCanvasNode 轮询节点是否落入画布（替代父页直接 MutationObserver iframe 文档）。 */
export async function waitCanvasNode(id: string, timeoutMs = 2000): Promise<boolean> {
    var deadline = Date.now() + timeoutMs;
    while (Date.now() < deadline) {
        try {
            if (await requestCanvas<boolean>('exists', { id: id }, 500)) return true;
        } catch (_) { /* 画布正在加载，继续等待 */ }
        await new Promise<void>(function (resolve) { setTimeout(resolve, 100); });
    }
    return false;
}
