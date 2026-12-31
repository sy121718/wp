import { configureBridgeGeometry } from "../../../../../../pkg/builder/editor/src/js/editor/bridge-geometry.js";

var WB_BRIDGE_W = 'editor-bridge', WB_BRIDGE_V = 1, bridgeToken = '';
var bridgeOutbox: Array<{ type: string; payload?: Record<string, unknown> }> = [];
var lastRulerState: Record<string, unknown> | null = null;
var WB_BRIDGE_TEXT: Record<string, string> = {};
try {
  var i18nEl = document.getElementById('wb-bridge-i18n');
  if (i18nEl && i18nEl.textContent) WB_BRIDGE_TEXT = JSON.parse(i18nEl.textContent) as Record<string, string>;
} catch (_) { WB_BRIDGE_TEXT = {}; }
export function bridgeText(key: string, fallback: string): string {
  var v = WB_BRIDGE_TEXT[key];
  return typeof v === 'string' && v ? v : fallback;
}
function bridgeEnvelope(type: string, payload?: Record<string, unknown>): Record<string, unknown> {
  var msg: Record<string, unknown> = { wb: WB_BRIDGE_W, v: WB_BRIDGE_V, type: type };
  if (bridgeToken) msg.token = bridgeToken;
  if (payload) Object.keys(payload).forEach(function (k) { msg[k] = payload[k]; });
  return msg;
}
function postRaw(type: string, payload?: Record<string, unknown>): void {
  parent.postMessage(bridgeEnvelope(type, payload), '*');
}
export function send(type: string, payload?: Record<string, unknown>): void {
  if (!bridgeToken) { bridgeOutbox.push({ type: type, payload: payload }); return; }
  postRaw(type, payload);
}
configureBridgeGeometry(function (op: string, payload?: Record<string, unknown>) {
  if (op === 'geometry-commit') { send('wb-geometry-commit', payload); return; }
  if (op === 'batch-op') { send('wb-batch-op', payload); return; }
  send('wb-editor-op', Object.assign({ op: op }, payload || {}));
});
// 几何层把标尺刻度状态（滚动、视口尺寸、步长、显隐）交给父页，在画布外侧留白渲染。
window.addEventListener('wb-ruler-state', function (ev: Event) {
  var detail = (ev as CustomEvent<Record<string, unknown>>).detail;
  if (!detail || typeof detail !== 'object') return;
  lastRulerState = detail;
  send('wb-ruler-state', detail);
});
function bridgeMessage(ev: MessageEvent): Record<string, unknown> | null {
  if (ev.source !== parent) return null;
  var d = ev.data as Record<string, unknown> | null;
  if (!d || d.wb !== WB_BRIDGE_W || d.v !== WB_BRIDGE_V || typeof d.type !== 'string') return null;
  if (d.type === 'wb-bridge-init') {
    var tok = typeof d.token === 'string' ? d.token : '';
    if (!tok) return null;
    if (bridgeToken !== tok) {
      bridgeToken = tok;
      postRaw('wb-bridge-ready', { token: tok });
      while (bridgeOutbox.length) { var item = bridgeOutbox.shift()!; postRaw(item.type, item.payload); }
      // 令牌轮换会丢弃旧信封的标尺状态：重发最近一次状态，父页标尺不必等待下一次滚动。
      if (lastRulerState) postRaw('wb-ruler-state', lastRulerState);
    }
    return null;
  }
  if (d.type === 'wb-bridge-ready' || d.type === 'wb-bridge-hello') return null;
  if (!bridgeToken || d.token !== bridgeToken) return null;
  return d;
}

// 不透明源不能携带后台身份。只向已握手的宿主发送目录参数，不传地址或请求头。
let catalogSequence = 0;
const catalogReads = new Map<number, (data: unknown) => void>();
if (window.parent !== window) {
  (window as Window & {WBPreviewCatalog?: (query: string) => Promise<unknown>}).WBPreviewCatalog = query =>
    new Promise((resolve, reject) => {
      const reqId = ++catalogSequence;
      const timer = window.setTimeout(() => {
        catalogReads.delete(reqId);
        reject(new Error());
      }, 15000);
      catalogReads.set(reqId, data => {
        window.clearTimeout(timer);
        if (data) resolve(data);
        else reject(new Error());
      });
      send('wb-catalog-read', { reqId, query });
    });
}


// 每个信封只验一次来源、版本与令牌，握手完成后再分派业务消息。
type Listener = (message: Record<string, unknown>) => void;
const listeners = new Set<Listener>();
export function onBridgeMessage(listener: Listener): void {
  listeners.add(listener);
}

export function startBridge(): void {
  window.addEventListener('message', (event: MessageEvent) => {
    const d = bridgeMessage(event);
    if (!d) return;
    if (d.type === 'wb-catalog-result' && typeof d.reqId === 'number') {
      const complete = catalogReads.get(d.reqId);
      catalogReads.delete(d.reqId);
      complete?.(d.data);
      return;
    }
    for (const listener of listeners) listener(d);
  });
  postRaw('wb-bridge-hello');
}
