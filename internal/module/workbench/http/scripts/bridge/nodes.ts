import { onBridgeMessage, send } from "./channel.js";
import { type ComponentNode, type EditorDocument } from "../../../../../../pkg/builder/editor/src/js/editor/contracts.js";
import { layoutLabels, type LayoutLabels } from "../../../../../../pkg/builder/editor/src/js/editor/grid-layout.js";
import { installColumnHandles } from "../../../../../../pkg/builder/editor/src/js/editor/geometry-columns.js";
import { inspectCanvas } from "../../../../../../pkg/builder/editor/src/js/editor/canvas-performance.js";

/** 画布节点事实：由父窗口在每次文档变更后推下来。 */
interface BridgeNode {
    id: string;
    name: string;
    locked: boolean;
    hidden: boolean;
    type: string;
    anchorId?: string;
    text?: string;
    bindingField?: string;
    bindingFallback?: string;
}

/** 桥接内维护的画布状态：节点清单与是否处于预览模式（预览模式下一律不拦截交互）。 */
export interface BridgeState {
    nodes: BridgeNode[];
    preview: boolean;
    selectedId?: string;
    selectedIds?: string[];
    layoutLabels?: LayoutLabels;
    canPasteStyle?: boolean;
    device?: 'desktop'|'tablet'|'mobile';
    doc?: EditorDocument;
    busy?: boolean;
    docRev?: number;
}
/** 把事件的 target 收窄成可查询的元素。 */
export function eventElement(target: EventTarget | null): Element | null {
    return target instanceof Element ? target : null;
}

// 编译器把节点 ID 编入 sky-c-* CSS 类；编辑器桥接层将其还原为选择标记。
//
// 前缀长度一律取 WB_SKY_PREFIX.length，不写死数字：这里曾是 slice(5)，
// 而 'sky-c-' 是 6 个字符 —— 每个节点的 data-sky-id 都多出一个前导 "-"，
// 于是画布发回父窗口的每一条消息（选中 / 直改文本 / 右键操作 / 拖放重排 /
// 就地插入）带的都是 findNode 查不到的 id：双击能进入编辑态，失焦后
// 回写被静默丢弃（文字弹回），点选也毫无反应。
export let editorState: BridgeState = { nodes: [], preview: false };
const updateColumns=installColumnHandles();
// 列表卡片和循环复用同一节点 ID。当前点击的实例同时用于选择框、几何测量、插入和就地编辑。
let hitInstance:HTMLElement|null=null;
export function selectedInstance(id:string):HTMLElement|null {
  for(let el=hitInstance;el?.isConnected;el=el.parentElement) {
    if(el.dataset.skyId===id) return el;
  }
  return null;
}
function rememberInstance(e:Event){
  const el=eventElement(e.target)?.closest<HTMLElement>('[data-sky-id]');
  if(el) hitInstance=el;
}
document.addEventListener('pointerdown',rememberInstance,true);
document.addEventListener('contextmenu',rememberInstance,true);
document.addEventListener('click',rememberInstance,true);
export function locateNode(nodes:ComponentNode[],id:string):ComponentNode | undefined {
  for (const node of nodes) {
    if (node.id===id) return node;
    const child=node.children && locateNode(node.children,id);
    if(child)return child;
  }
}
export function syncColumnHandles(){
  const selected=editorState.selectedId && !editorState.preview && !editorState.busy && (editorState.selectedIds?.length || 0)<2 ? queryElement(editorState.selectedId) : null;
  const grid=selected?.closest<HTMLElement>('[data-wb-grid="true"]') || null;
  updateColumns(grid,{device:editorState.device||'desktop',docRev:editorState.docRev||0,labels:editorState.layoutLabels||layoutLabels(),send});
}
const WB_SKY_PREFIX = 'sky-c-';

export function resetInstance(): void { hitInstance = null; }
export function replaceState(next: BridgeState): void { editorState = next; }
export function markCanvasNodes(): void {
  document.querySelectorAll('[class]').forEach(function(el){
    el.classList.forEach(function(cls){
      if (cls.indexOf(WB_SKY_PREFIX) !== 0) return;
      el.setAttribute('data-sky-id', cls.slice(WB_SKY_PREFIX.length));
    });
  });
}
markCanvasNodes();
// 画布节点只由编译器产出的 .sky-c-<id> 与显式 data-sky-id 识别，不对任意内部 DOM id 自动打标。
document.querySelectorAll('[data-sky-id]').forEach(function(el){ el.setAttribute('draggable', 'true'); });

// 画布标记：站点增强脚本据此区分「编辑态」与「发布态」。
// 桥接脚本只在 editor=1 的预览里注入，发布产物没有这一段，所以标记天然只在画布出现。
(window as unknown as { __WB_CANVAS__?: boolean }).__WB_CANVAS__ = true;

// 画布内增强脚本的三分法（改行为前先读这段，别再逐组件猜）：
//   跑      —— 纯导航/视觉、不影响文档数据：轮播箭头与圆点、键盘翻页、lightbox、
//              图集与表格的滚动。它们由下面的 CANVAS_INTERACTIVE 放行。
//   不跑    —— 会自己驱动页面或持续改写 DOM：autoplay（作者编辑时自己翻页）、
//              countdown（每秒重渲染，而作者要看的是静态排版）。做法就是剥掉触发属性。
//   有条件跑 —— counter 数字滚动、container 背景视差、入场动画：进画面触发一次就停在
//              终态，作者正好确认效果，所以照常跑，这里不做处理。
// 剥掉触发属性后，组件脚本读到的是「没有配置」，页面停在静态初始值。
// 必须在增强脚本的 DOMContentLoaded 回调之前执行 —— 本脚本是解析期同步执行的，
// 早于该回调，所以这里剥除是有效的。
['data-autoplay', 'data-countdown'].forEach(function(attr){
  document.querySelectorAll('[' + attr + ']').forEach(function(el){ el.removeAttribute(attr); });
});

// 结构槽位（页眉 / 页脚）在画布里是**只读边界**，不是可编辑节点。
//
// 它的 data-sky-id（__layout_header）在页面 AST 里并不存在 —— 槽位是编译期注入的，
// 画布按 AST 查不到它，于是拖动 / 双击改文本 / 右键菜单对它全是「消息发出去没人认」
// 的静默失败。这里把它单独标出来：不可拖，点击上报 wb-slot-select，
// 由父窗口打开槽位面板（点进去编辑的是**全局块**，与 WP 的 header 模板同一范式）。
document.querySelectorAll('[data-sky-slot], [data-sky-slot-frame]').forEach(function(el){
  el.setAttribute('draggable', 'false');
  el.classList.add('wb-slot');
});

// ===== 画布查询协议：父页不再直接访问本文档 =====
export function queryElement(id: string): HTMLElement | null {
  if (!id) return null;
  return selectedInstance(id) || (document.querySelector('.sky-c-' + id) || document.querySelector('[data-sky-id="' + id.replace(/"/g, '') + '"]')) as HTMLElement | null;
}
function queryRect(el: HTMLElement): Record<string, number> {
  var r = el.getBoundingClientRect();
  return { x: r.left, y: r.top, width: r.width, height: r.height, top: r.top, left: r.left, right: r.right, bottom: r.bottom };
}
// 只测页面的页眉，画布工具条、几何浮层和普通吸顶侧栏都不占用页面定位空间。
function headerInset(el: HTMLElement, rect: DOMRect, viewportH: number): number {
  let inset = 0;
  for (const header of document.querySelectorAll<HTMLElement>('header, [role="banner"], [data-sky-header], [data-sky-slot="header"]')) {
    if (header.contains(el) || el.contains(header)) continue;
    const style = getComputedStyle(header);
    if (style.position !== 'sticky' && style.position !== 'fixed') continue;
    if (style.visibility === 'hidden' || style.opacity === '0') continue;
    const box = header.getBoundingClientRect();
    if (!box.height || !box.width || box.bottom <= 0 || box.left >= rect.right || box.right <= rect.left) continue;
    // 页眉上方可能还有公告栏。未吸顶时按 CSS top 推算吸顶后的底边，不能把公告栏的高度也加进去。
    const sticky = style.position === 'sticky';
    const top = sticky ? parseFloat(style.top) : box.top;
    if (!Number.isFinite(top) || top >= viewportH / 2 || (sticky && box.top > top && box.top > rect.top)) continue;
    const bottom = sticky ? top + box.height : box.bottom;
    if (bottom < viewportH) inset = Math.max(inset, bottom);
  }
  return inset;
}
function scrollNodeIntoView(id: string, scheduleBridgeScrollReport: () => void): boolean {
  var el = queryElement(id);
  if (!el || typeof el.getBoundingClientRect !== 'function') return false;
  if (getComputedStyle(el).position === 'fixed') return false;
  var rect = el.getBoundingClientRect();
  if (rect.width <= 0 && rect.height <= 0) return false;
  var docEl = document.documentElement;
  var viewportH = (docEl && docEl.clientHeight) || window.innerHeight || 0;
  var viewportW = (docEl && docEl.clientWidth) || window.innerWidth || 0;
  if (viewportH <= 0) return false;
  var scrollY = Number.isFinite(window.scrollY) ? window.scrollY : ((docEl && docEl.scrollTop) || 0);
  var scrollX = Number.isFinite(window.scrollX) ? window.scrollX : ((docEl && docEl.scrollLeft) || 0);
  var inset = headerInset(el, rect, viewportH);
  var usableH = viewportH - inset;
  var marginY = Math.min(24, Math.floor(usableH * 0.1));
  var nextTop = scrollY;
  if (rect.height >= usableH - marginY * 2) {
    // 已在大容器中间时不跳回起点；顶部还在视口内但被页眉压住时才退让。
    if (rect.bottom <= inset + marginY || rect.top >= viewportH - marginY || (rect.top >= 0 && rect.top < inset)) {
      nextTop = Math.max(0, Math.round(scrollY + rect.top - inset - marginY));
    }
  } else if (rect.top < inset || rect.bottom > viewportH) {
    nextTop = Math.max(0, Math.round(scrollY + rect.top - inset - (usableH - rect.height) / 2));
  }
  var nextLeft = scrollX;
  if (viewportW > 0) {
    var marginX = Math.min(24, Math.floor(viewportW * 0.1));
    if (rect.width >= viewportW - marginX * 2) {
      if (rect.right <= marginX || rect.left >= viewportW - marginX) nextLeft = Math.max(0, Math.round(scrollX + rect.left - marginX));
    } else if (rect.left < 0 || rect.right > viewportW) {
      nextLeft = Math.max(0, Math.round(scrollX + rect.left - (viewportW - rect.width) / 2));
    }
  }
  if (nextTop === scrollY && nextLeft === scrollX) return false;
  var reduced = typeof window.matchMedia === 'function' && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  window.scrollTo({ top: nextTop, left: nextLeft, behavior: reduced ? 'auto' : 'smooth' });
  scheduleBridgeScrollReport();
  return true;
}
function computedColorOf(id: string, path: string): string {
  var el = queryElement(id);
  if (!el) return '';
  var key = String(path || '').split('.').pop() || '';
  key = key.toLowerCase();
  var kind = '';
  if (key.indexOf('background') === 0 || key === 'bg' || key === 'bgcolor') kind = 'bg';
  else if (key.indexOf('border') === 0) kind = 'border-color';
  else if (key === 'color' || key === 'textcolor' || key === 'fill' || key === 'stroke') kind = 'color';
  if (!kind) return '';
  if (kind === 'color') { try { return getComputedStyle(el).color || ''; } catch (_) { return ''; } }
  if (kind === 'border-color') {
    var cur: Element | null = el;
    while (cur) {
      var s = getComputedStyle(cur);
      if (s.borderTopWidth && parseFloat(s.borderTopWidth) > 0) {
        if (s.borderTopColor && s.borderTopColor !== 'rgba(0, 0, 0, 0)') return s.borderTopColor;
      }
      cur = cur.parentElement;
    }
    return '';
  }
  var n: Element | null = el;
  while (n) {
    var bg = getComputedStyle(n).backgroundColor;
    if (bg && bg !== 'transparent' && bg !== 'rgba(0, 0, 0, 0)') return bg;
    n = n.parentElement;
  }
  return '';
}
function bridgeAnchorIDOf(raw: unknown): string {
  var s = String(raw == null ? '' : raw).trim().replace(/^#/, '');
  if (/^[A-Za-z][A-Za-z0-9_-]{0,63}$/.test(s)) return s;
  var seg = s.replace(/[?#].*$/, '').split('/').filter(function (t) { return !!t; }).pop() || '';
  seg = seg.replace(/[^A-Za-z0-9_-]/g, '');
  if (/^[A-Za-z][A-Za-z0-9_-]{0,63}$/.test(seg)) return seg;
  return '';
}
function headingTargetsFromState(): Array<{ id: string; title: string }> {
  var out: Array<{ id: string; title: string }> = [];
  (editorState.nodes || []).forEach(function (node) {
    if (node.type !== 'core.heading' || node.hidden) return;
    if (node.locked && !node.anchorId) return;
    var el = document.getElementsByClassName('sky-c-' + node.id)[0] as HTMLElement | undefined;
    var raw = node.bindingField ? ((el && el.textContent) || node.bindingFallback || '') : (node.text || '');
    var title = String(raw || '').trim();
    if (!title || (el && el.getClientRects().length === 0)) return;
    if (node.anchorId && bridgeAnchorIDOf(node.anchorId) !== node.anchorId) return;
    out.push({ id: node.id, title: title });
  });
  return out;
}
function runCanvasQuery(op: string, args: Record<string, unknown>, scheduleBridgeScrollReport: () => void): unknown {
  if (op === 'performance') return inspectCanvas(editorState.nodes, editorState.docRev);
  if (op === 'exists') return !!queryElement(String(args.id || ''));
  if (op === 'node-rect') {
    var el = queryElement(String(args.id || ''));
    if (!el) return { exists: false };
    return {
      exists: true,
      rect: queryRect(el),
      viewport: { width: window.innerWidth, height: window.innerHeight },
      scroll: { x: window.scrollX, y: window.scrollY },
      position: getComputedStyle(el).position
    };
  }
  if (op === 'visual-order') {
    var ids = Array.isArray(args.ids) ? (args.ids as unknown[]).map(String) : [];
    return ids.slice().sort(function (a, b) {
      var ea = queryElement(a), eb = queryElement(b);
      var ra = ea ? ea.getBoundingClientRect() : null, rb = eb ? eb.getBoundingClientRect() : null;
      var ta = ra ? ra.top : Number.POSITIVE_INFINITY, tb = rb ? rb.top : Number.POSITIVE_INFINITY;
      if (ta !== tb) return ta - tb;
      var la = ra ? ra.left : Number.POSITIVE_INFINITY, lb = rb ? rb.left : Number.POSITIVE_INFINITY;
      return la - lb;
    });
  }
  if (op === 'scroll-to-node') return { scrolled: scrollNodeIntoView(String(args.id || ''), scheduleBridgeScrollReport) };
  if (op === 'heading-targets') return headingTargetsFromState();
  if (op === 'has-id') return !!document.getElementById(String(args.id || ''));
  if (op === 'computed-color') return computedColorOf(String(args.id || ''), String(args.path || ''));
  if (op === 'preview-states') {
    var site = window as unknown as {
      WPSitePreview?: { active?: boolean };
      WPSiteData?: { supportedPreviewStates?: () => string[] };
    };
    var helper = site.WPSitePreview, data = site.WPSiteData;
    return helper && helper.active && data && typeof data.supportedPreviewStates === 'function' ? data.supportedPreviewStates() : [];
  }
  if (op === 'ready-state') return document.readyState;
  if (op === 'viewport-width') return document.documentElement.clientWidth;
  if (op === 'batch-measure') {
    var ids = Array.isArray(args.ids) ? (args.ids as unknown[]).map(String) : [];
    var items: Array<{ id: string; rect: { x: number; y: number; width: number; height: number } }> = [];
    ids.forEach(function (id) {
      var el = queryElement(id);
      if (!el || !el.isConnected) return;
      var r = el.getBoundingClientRect();
      if (r.width <= 0 || r.height <= 0) return;
      items.push({ id: id, rect: { x: r.left + window.scrollX, y: r.top + window.scrollY, width: r.width, height: r.height } });
    });
    var parentEl = args.parentId ? queryElement(String(args.parentId)) : null;
    var origin = { x: 0, y: 0 };
    var parentStatic = false;
    if (parentEl) {
      var pr = parentEl.getBoundingClientRect();
      origin = {
        x: pr.left + window.scrollX + parentEl.clientLeft - parentEl.scrollLeft,
        y: pr.top + window.scrollY + parentEl.clientTop - parentEl.scrollTop
      };
      parentStatic = getComputedStyle(parentEl).position === 'static';
    }
    return { items: items, origin: origin, parentStatic: parentStatic };
  }
  throw new Error('unknown canvas query: ' + op);
}

export function installQueries(scheduleBridgeScrollReport: () => void): void {
  onBridgeMessage(d => {
    if (d.type !== 'wb-query') return;
    var reqId = d.reqId;
    var op = typeof d.op === 'string' ? d.op : '';
    var args = (d.args && typeof d.args === 'object') ? d.args as Record<string, unknown> : {};
    try {
      send('wb-query-result', { reqId: reqId, ok: true, value: runCanvasQuery(op, args, scheduleBridgeScrollReport) });
    } catch (e) {
      send('wb-query-result', { reqId: reqId, ok: false, error: e instanceof Error ? e.message : String(e) });
    }
  });
}
