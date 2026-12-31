import { effective } from "../../../../../../pkg/builder/editor/src/js/editor/geometry.js";
import { canvasBreakpoint } from "../../../../../../pkg/builder/editor/src/js/editor/geometry-viewport.js";
import { bridgeText, send, onBridgeMessage } from "./channel.js";
import { type BridgeState, editorState, selectedInstance, queryElement, syncColumnHandles, resetInstance, replaceState, markCanvasNodes } from "./nodes.js";
import { syncEditedMenus, syncFloatingTools, setHover, hideSlotBar, reconcileEmptyTargets } from "./tools.js";
import { clearDropMarks, clearStaleFocus } from "./interaction.js";
import { closeCtxMenu } from "./menu.js";
import { type ComponentNode, type EditorDocument } from "../../../../../../pkg/builder/editor/src/js/editor/contracts.js";
import { installBridgeGeometry, cancelBridgeGeometry, refreshBridgeGeometry, applyBridgeGeometryPreview, syncBridgeGeometryDocument } from "../../../../../../pkg/builder/editor/src/js/editor/bridge-geometry.js";
import { gridOf } from "../../../../../../pkg/builder/editor/src/js/editor/grid-layout.js";

// 只采集浏览器已匹配的 CSS 动画。短暂补齐 fill 让已结束的 backwards/none
// 重新出现在 getAnimations 中。原动画的时间线、播放状态、行内样式都保持不变。
const reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)');
type Playback = {
  scope: 'node' | 'page';
  copies: Animation[];
  longest: Animation;
  duration: number;
  paused: boolean;
  timer?: number;
};
let playback: Playback | undefined;

function motionState(status?: string) {
  const p = playback;
  const progress = p ? Math.min(1, Number(p.longest.currentTime) / p.duration) : (status === 'finished' ? 1 : 0);
  send('wb-motion-state', {
    scope: p?.scope, progress,
    status: status || (p ? p.paused ? 'paused' : 'playing' : 'idle')
  });
}

function restoreMotion(status?: string) {
  if (playback) {
    window.clearInterval(playback.timer);
    playback.copies.forEach(copy => copy.cancel());
    playback = undefined;
    motionState(status);
  }
}
reducedMotion.addEventListener('change', () => restoreMotion(reducedMotion.matches ? 'reduced' : 'idle'));
window.addEventListener('pagehide', () => restoreMotion());

function captureMotion(scope: Playback['scope']): Playback | undefined {
  const root = scope === 'page' ? document.body : queryElement(editorState.selectedId || '');
  if (!root || root.closest('[data-sky-slot]') || !root.getAnimations || typeof CSSAnimation === 'undefined') return;
  const copies: Animation[] = [];
  let result: Playback | undefined;
  let sources: Animation[];
  root.classList.add('wb-anim-replay');
  try {
    sources = root.getAnimations({ subtree: true });
  } finally {
    root.classList.remove('wb-anim-replay');
  }
  // 读取浏览器恢复后的 fill，避免后面的延迟轨道在首帧提前覆盖前一轨道。
  root.getAnimations();
  for (const source of sources) {
    // 不接管过渡、组件脚本或被作者暂停的交互动效。
    if (!(source instanceof CSSAnimation) || source.playState === 'paused' || !(source.effect instanceof KeyframeEffect)) continue;
    const target = source.effect.target;
    if (!target?.closest('[data-sky-id]') || target.closest('[data-sky-slot]')) continue;
    const effect = new KeyframeEffect(source.effect);
    const timing = effect.getTiming();
    const duration = typeof timing.duration === 'number' && timing.duration > 0 ? timing.duration
      : source.timeline !== document.timeline ? 1000 : 0;
    if (!duration) continue;
    // 自动时长的滚动轨道映射为一秒，循环轨道演示一个周期。
    effect.updateTiming({ duration, iterations: timing.iterations === Infinity ? 1 : timing.iterations });
    const end = Number(effect.getComputedTiming().endTime);
    if (!Number.isFinite(end) || end <= 0) continue;
    const copy = new Animation(effect, document.timeline);
    copy.id = 'wb-motion-preview';
    copies.push(copy);
    if (!result || end > result.duration) result = { scope, copies, longest: copy, duration: end, paused: true };
  }
  return result;
}

function replayAnimations(d: Record<string, unknown>) {
  const action = d.action || 'play';
  if (action === 'reset') { if (playback) restoreMotion(); else motionState(); return; }
  if (action === 'status') { motionState(); return; }
  if (reducedMotion.matches) { motionState('reduced'); return; }
  const scope = d.scope === 'page' ? 'page' : 'node';
  if (action === 'play' || action === 'seek') {
    if (action === 'seek' && !Number.isFinite(d.progress)) return;
    if (action === 'play' || playback?.scope !== scope) {
      restoreMotion();
      playback = captureMotion(scope);
      if (!playback) { motionState('empty'); return; }
    }
  }
  const p = playback;
  if (!p || p.scope !== scope) return;
  if (action === 'pause' || action === 'seek') {
    window.clearInterval(p.timer);
    p.paused = true;
    for (const copy of p.copies) {
      copy.pause();
      if (action === 'seek') copy.currentTime = Math.max(0, Math.min(1, Number(d.progress))) * p.duration;
    }
  } else if (action === 'play' || action === 'resume') {
    if (!p.paused) return;
    const time = Number(p.longest.currentTime) || 0;
    if (time >= p.duration) { restoreMotion('finished'); return; }
    p.paused = false;
    for (const copy of p.copies) {
      // 已完成的短轨道调用 play() 会重头开始，保持其末帧。
      if (time < Number(copy.effect?.getComputedTiming().endTime)) copy.play();
    }
    p.timer = window.setInterval(() => {
      if (p.longest.playState === 'finished' || Number(p.longest.currentTime) >= p.duration) restoreMotion('finished');
      else motionState();
    }, 100);
  }
  motionState();
}

onBridgeMessage(d => {
  if(d.type==='wb-editor-refresh'){applyEditorState();return;}
  if (d.type === 'wb-mark-selected' && !editorState.preview) {
    document.querySelectorAll('[data-sky-id].wb-selected').forEach(function (old) {
      old.classList.remove('wb-selected');
    });
    if (d.firstInstance || editorState.selectedId !== d.id) restoreMotion();
    if (d.firstInstance) resetInstance();
    var markedIds: string[] = Array.isArray(d.selectedIds)
      ? (d.selectedIds as string[]).slice()
      : (d.id ? [String(d.id)] : []);
    if (d.id && markedIds.indexOf(String(d.id)) < 0) markedIds.push(String(d.id));
    editorState.selectedId = String(d.id || '');
    editorState.selectedIds = markedIds;
    syncEditedMenus();
    syncColumnHandles();
    markedIds.forEach(function (markedId: string) {
      var marked = queryElement(markedId);
      if (marked) marked.classList.add('wb-selected');
    });
    if (d.id) setHover(null);
    clearStaleFocus(d.id ? queryElement(String(d.id)) : null);
    syncFloatingTools();
  }
  // 父窗口切换「动效」页签时请求重播：见 replayAnimations 的说明。
  if (d.type === 'wb-replay-anim' && !editorState.preview) {
    replayAnimations(d);
  }
});

// 节点样式的生命周期：每个节点一个 <style data-node-style="<id>">。
// 节点删除时把它一起删掉，否则残留规则会继续命中后来新建的同名节点。
function syncNodeStyles(styles: unknown, removedId: string, pruneMissing?: boolean): void {
  var live = document.getElementById('wb-live-css');
  var keepIds: Record<string, boolean> = {};
  if (Array.isArray(styles)) {
    styles.forEach(function (entry) {
      if (!entry || typeof entry.id !== 'string' || typeof entry.css !== 'string') return;
      keepIds[entry.id] = true;
      var sel = 'style[data-node-style="' + entry.id + '"]';
      var st = document.querySelector(sel) as HTMLStyleElement | null;
      if (!st) {
        st = document.createElement('style');
        st.setAttribute('data-node-style', entry.id);
        if (live && live.parentNode === document.head) {
          document.head.insertBefore(st, live);
        } else {
          document.head.appendChild(st);
        }
      }
      if (st.textContent !== entry.css) st.textContent = entry.css;
    });
  }
  if (pruneMissing && Array.isArray(styles)) {
    document.querySelectorAll('style[data-node-style]').forEach(function (st) {
      var sid = st.getAttribute('data-node-style') || '';
      if (sid && !keepIds[sid]) st.remove();
    });
  }
  if (removedId) {
    var gone = document.querySelector('style[data-node-style="' + removedId + '"]');
    if (gone) gone.remove();
  }
}

// 局部刷新（父窗口 wb-patch）：只替换目标节点的 DOM 与它的节点样式，不重载 iframe。
onBridgeMessage(d => {
  if (d.type !== 'wb-patch') return;
  restoreMotion();
  var nodeId = typeof d.id === 'string' ? d.id : '';
  let fresh: Element | null = null;
  if (nodeId && !d.removed && typeof d.html === 'string' && d.html) {
    const tmp = document.createElement('div');
    tmp.innerHTML = d.html;
    fresh = tmp.firstElementChild;
    // 按整页裁剪的公共样式与脚本不在节点补丁中。首次出现对应控件时由宿主补齐后再替换。
    for (const selector of ['.btn', '.form-input,.form-select,.form-textarea,.checkbox,.radio,.wb-stepper,.wb-seg', '.pagination-pages', '.sky-pointer', '[data-ip-waveglass]', '[data-interactivepad]']) {
      if (selector === '[data-ip-waveglass]' && document.documentElement.dataset.skyWaveglassBound) continue;
      if (selector === '.sky-pointer' && document.documentElement.dataset.skyPointerBound) continue;
      if (fresh && (fresh.matches(selector) || fresh.querySelector(selector)) && !document.querySelector(selector)) {
        send('wb-patch-miss', { id: nodeId });
        return;
      }
    }
  }
  cancelBridgeGeometry();
  // 整页样式先落盘：紧接着的局部替换要按新动画定义重播，顺序反了会读到旧关键帧。
  if (typeof d.css === 'string') {
    var st = document.getElementById('wb-live-css');
    if (!st) { st = document.createElement('style'); st.id = 'wb-live-css'; }
    st.textContent = d.css;
    // 始终置于 <head> 末尾，确保后续单节点或全量样式补丁不被早先创建的 data-node-style 压制。
    document.head.appendChild(st);
  }
  var el = nodeId ? document.querySelector('[data-sky-id="' + nodeId + '"]') : null;
  // 节点已被删除：只清样式，不动 DOM（DOM 由随后的整页刷新收敛）。
  if (d.removed || !el) {
    syncNodeStyles(d.styles, nodeId, !!d.fullStyles);
    if (!d.removed && nodeId) send('wb-patch-miss', { id: nodeId });
    return;
  }
  if (fresh) {
    syncNodeStyles(d.styles, '', !!d.fullStyles);
    // 旧节点上的控件实例先显式销毁：增强用 data-*-bound 幂等守卫，但定时器、
    // 观察者、事件监听不跟着 DOM 一起消失，替换前必须给它们一个收尾机会。
    el.dispatchEvent(new CustomEvent('wb:node-dispose', { bubbles: true }));
    fresh.setAttribute('data-sky-id', nodeId);
    fresh.setAttribute('draggable', 'true');
    if (el.classList.contains('wb-selected')) fresh.classList.add('wb-selected');
    // 画布滚动位置与选中态挂在 iframe 的 document 上，替换单个节点不会动它们。
    el.replaceWith(fresh);
    applyEditorState();
    // 局部替换的元素没有执行过期脚本：把整页增强初始化重跑一遍，
    // 新元素上的开关 / 分段 / 滑块才有绑定。增强函数自带幂等守卫。
    document.dispatchEvent(new CustomEvent('wb:content-ready', { detail: { el: fresh, immediate: true } }));
    // 新节点子树重扫一遍（画布内的控件走同一套 scan 约定），并广播就绪事件。
    var scan = (window as unknown as { WBUI?: { scan?: (root: Element) => void } }).WBUI;
    if (scan && typeof scan.scan === 'function') {
      try { scan.scan(fresh); } catch (_) { /* 画布里的控件扫描失败不影响替换结果 */ }
    }
    fresh.dispatchEvent(new CustomEvent('wb:node-ready', { bubbles: true }));
    if (d.model && typeof d.model === 'object') {
      syncBridgeGeometryDocument(d.model as unknown as EditorDocument);
    }
    // 作者刚在面板里改了动效，局部刷新后当场重播一次，改完就能看到。
  }
});

// 局部替换后重新映射整棵子树，选择、空容器和继承锁定都跟随同一份文档。
function applyEditorState() {
  document.documentElement.toggleAttribute('data-wb-preview', !!editorState.preview);
  markCanvasNodes();
  const viewport = canvasBreakpoint(window.innerWidth);
  const emptySpacers = new Set<string>();
  const hiddenTabs = new Set<string>();
  const grids=new Map<string,boolean>();
  function readNodeLayout(nodes:ComponentNode[]){
    for (const node of nodes) {
      if (node.type === 'core.tabs' && node.props?.navStyle === 'hidden') hiddenTabs.add(node.id);
      if (node.type === 'core.spacer') {
        const advanced = node.props?.advanced as Record<string, unknown> | undefined;
        if (!effective(advanced?.height, viewport) && !effective(advanced?.minHeight, viewport)) emptySpacers.add(node.id);
      }
      const grid=gridOf(node);
      if (grid)grids.set(node.id,!!grid.split);
      if(node.children)readNodeLayout(node.children);
    }
  }
  readNodeLayout(editorState.doc?.root||[]);
  const empty = new Map<HTMLElement, string>();
  editorState.nodes.forEach(function (node) {
    const instances=document.querySelectorAll('[data-sky-id="' + node.id + '"]');
    const current=selectedInstance(node.id) || instances[0];
    instances.forEach(function (element) {
      var el = element as HTMLElement;
      el.toggleAttribute('data-wb-show-nav', !editorState.preview && hiddenTabs.has(node.id));
      el.toggleAttribute('data-wb-spacer-hit', !editorState.preview && emptySpacers.has(node.id));
      el.dataset.wbGrid=String(grids.has(node.id));
      el.dataset.wbSplitParent=String(grids.get(node.id)===true);
      el.dataset.wbContainer=String(node.type==='core.container');
      el.dataset.wbLocked = String(node.locked);
      el.dataset.wbHidden = String(node.hidden);
      el.draggable = !editorState.preview && !node.locked;
      const isEmpty = node.type === 'core.container' && !element.querySelector('[data-sky-id]') && !element.textContent.trim();
      element.classList.toggle('wb-empty-container', isEmpty);
      if (isEmpty) el.dataset.wbEmptyLabel = '+ ' + bridgeText('bridge.insert', '插入组件');
      else delete el.dataset.wbEmptyLabel;
      if (!editorState.preview && !node.locked && isEmpty && !el.closest('[data-wb-locked="true"],[data-sky-slot]')) {
        empty.set(el, node.id);
      }
      var selectedSet = Array.isArray(editorState.selectedIds) && editorState.selectedIds.length
        ? editorState.selectedIds
        : (editorState.selectedId ? [editorState.selectedId] : []);
      element.classList.toggle('wb-selected', element===current && !editorState.preview && selectedSet.indexOf(node.id) >= 0);
    });
  });
  reconcileEmptyTargets(empty);
  syncEditedMenus();
  syncColumnHandles();
  syncFloatingTools();
  if (editorState.preview) { hideSlotBar(); closeCtxMenu(); clearDropMarks(); setHover(null); }
}
onBridgeMessage(d => {
  if (d.type !== 'wb-editor-state') return;
  if (!Array.isArray(d.nodes)) return;
  const state = d as unknown as BridgeState;
  // 父窗口同步只带主选；主选仍在当前多选集合内则保留多选，否则退回单选。
  if (!Array.isArray(state.selectedIds)) {
    var previousIds = Array.isArray(editorState.selectedIds) ? editorState.selectedIds : [];
    state.selectedIds = state.selectedId && previousIds.indexOf(state.selectedId) >= 0
      ? previousIds.slice()
      : (state.selectedId ? [state.selectedId] : []);
  }
  if (state.preview || state.selectedId !== editorState.selectedId || state.device !== editorState.device ||
      state.docRev !== editorState.docRev) restoreMotion();
  replaceState(state);
  applyEditorState();
  var model = (d.doc && typeof d.doc === 'object') ? d.doc as unknown as EditorDocument : null;
  installBridgeGeometry({
    selectedInstance,
    layoutLabels: state.layoutLabels,
    doc: model,
    device: (d.device === 'tablet' || d.device === 'mobile' ? d.device : 'desktop') as 'desktop' | 'tablet' | 'mobile',
    selectedId: String(d.selectedId || ''),
    selectedIds: Array.isArray(d.selectedIds) ? (d.selectedIds as unknown[]).map(String) : [],
    immersive: !!(d.immersive || d.preview),
    busy: !!d.busy,
    docRev: typeof d.docRev === 'number' ? d.docRev : 0,
  });
});
var scrollReportRaf = 0;
function reportBridgeScroll() {
  syncFloatingTools();
  var docEl = document.documentElement;
  var x = Number.isFinite(window.scrollX) ? window.scrollX : ((docEl && docEl.scrollLeft) || 0);
  var y = Number.isFinite(window.scrollY) ? window.scrollY : ((docEl && docEl.scrollTop) || 0);
  send('wb-scroll', { x: Math.round(x), y: Math.round(y) });
}
export function scheduleBridgeScrollReport() {
  if (scrollReportRaf) return;
  if (typeof requestAnimationFrame === 'function') {
    scrollReportRaf = requestAnimationFrame(function () {
      scrollReportRaf = 0;
      reportBridgeScroll();
    });
    return;
  }
  reportBridgeScroll();
}
window.addEventListener('scroll', scheduleBridgeScrollReport, { passive: true });
document.addEventListener('scroll', scheduleBridgeScrollReport, { capture: true, passive: true });
window.addEventListener('resize', () => {
  // 断点切换后可用轨道可能已经改变，不能继续显示旧副本。
  restoreMotion();
  applyEditorState();
});
document.addEventListener('wb-geometry-restored', syncFloatingTools);

onBridgeMessage(d => {
  if (d.type === 'wb-restore-scroll') {
    var targetX = Number(d.x);
    var targetY = Number(d.y);
    window.scrollTo({
      left: Number.isFinite(targetX) && targetX > 0 ? Math.round(targetX) : 0,
      top: Number.isFinite(targetY) && targetY > 0 ? Math.round(targetY) : 0,
      behavior: 'auto'
    });
    applyEditorState();
    if (typeof Event === 'function') window.dispatchEvent(new Event('scroll'));
    reportBridgeScroll();
    return;
  }
  if (d.type === 'wb-geometry-command') {
    window.dispatchEvent(new CustomEvent('wb-geometry-command', { detail: { op: d.op, id: d.id, value: d.value } }));
    return;
  }
  if (d.type === 'wb-geometry-cancel') { cancelBridgeGeometry(); return; }
  if (d.type === 'wb-geometry-refresh') { refreshBridgeGeometry(); return; }
  if (d.type === 'wb-present-geometry') {
    try {
      var html = typeof d.html === 'string' ? d.html : '';
      var parsedModel = (d.model && typeof d.model === 'object') ? d.model as unknown as EditorDocument : null;
      if (!html || !parsedModel) throw new Error('缺少几何预览数据');
      restoreMotion();
      applyBridgeGeometryPreview(html, parsedModel);
    } catch (e) {
      // 局部呈现失败退回整页刷新（父页按 node 重新提交预览）。
      send('wb-editor-op', { op: 'refresh-canvas' });
    }
    return;
  }
});
