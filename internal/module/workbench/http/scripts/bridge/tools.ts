import { canvasChrome } from "../../../../../../pkg/builder/editor/src/js/editor/canvas-chrome.js";
import { editorState, eventElement, queryElement } from "./nodes.js";
import { bridgeText, onBridgeMessage, send } from "./channel.js";

// 辅助层只接收经通道认证的十六进制色值，直接写入辅助容器变量，不在站点根节点设置主题或样式变量。
onBridgeMessage(message => {
  if (message.type !== 'wb-tool-palette') return;
  const next: Record<string, string> = {};
  for (const name of ['ink', 'surface', 'muted', 'divider', 'hover', 'action', 'contrast', 'line', 'guide']) {
    const color = message[name];
    if (typeof color !== 'string' || !/^#(?:[0-9a-f]{3}|[0-9a-f]{6})$/i.test(color)) return;
    next[name] = color;
  }
  const root = canvasChrome(document.body);
  for (const name of Object.keys(next)) root.style.setProperty('--wb-' + name, next[name]);
});

export function slotPayloadOf(type: string, slotEl: Element) {
  return {
    type: type,
    slot: slotEl.getAttribute('data-sky-slot') || '',
    ref: slotEl.getAttribute('data-sky-slot-ref') || slotEl.getAttribute('data-sky-ref') || '',
    refKind: slotEl.getAttribute('data-sky-slot-ref-kind') || '',
    degrade: slotEl.getAttribute('data-sky-degrade') || '',
    id: slotEl.getAttribute('data-sky-id') || ''
  };
}
var SLOT_LABELS: Record<string, string> = { header: '页眉', footer: '页脚', announcement: '公告条', popup: '弹窗' };
var slotBar = document.createElement('div');
slotBar.className = 'wb-slot-bar';
slotBar.style.display = 'none';
var slotEditBtn = document.createElement('button');
slotEditBtn.type = 'button';
slotEditBtn.className = 'wb-slot-bar-btn';
slotEditBtn.textContent = '✎ 编辑';
var slotCfgBtn = document.createElement('button');
slotCfgBtn.type = 'button';
slotCfgBtn.className = 'wb-slot-bar-btn is-alt';
slotCfgBtn.textContent = '切换 / 隐藏';
slotBar.appendChild(slotEditBtn);
slotBar.appendChild(slotCfgBtn);
canvasChrome(document.body).appendChild(slotBar);
export var activeBarSlot: Element | null = null;
export function hideSlotBar() {
  activeBarSlot = null;
  slotBar.style.display = 'none';
}
function showSlotBar(slotEl: Element | null) {
  if (!slotEl || editorState.preview) { hideSlotBar(); return; }
  activeBarSlot = slotEl;
  var payload = slotPayloadOf('wb-slot-edit', slotEl);
  var label = SLOT_LABELS[payload.slot] || payload.slot || '槽位';
  slotEditBtn.textContent = '✎ 编辑' + label;
  slotEditBtn.style.display = payload.ref ? '' : 'none';
  var rect = slotEl.getBoundingClientRect();
  slotBar.style.top = Math.round(rect.top + 6) + 'px';
  // 浮条靠右，给触屏预留槽位中央的点击区域，避免浏览器把轻触吸附到旁边的按钮。
  slotBar.style.display = 'inline-flex';
  slotBar.style.left = Math.max(0, Math.min(document.documentElement.clientWidth, rect.right) - slotBar.offsetWidth - 6) + 'px';
}
slotEditBtn.addEventListener('click', function (ev: MouseEvent) {
  ev.preventDefault(); ev.stopPropagation();
  if (!activeBarSlot) return;
  send('wb-slot-edit', slotPayloadOf('wb-slot-edit', activeBarSlot));
});
slotCfgBtn.addEventListener('click', function (ev: MouseEvent) {
  ev.preventDefault(); ev.stopPropagation();
  if (!activeBarSlot) return;
  send('wb-slot-configure', slotPayloadOf('wb-slot-configure', activeBarSlot));
});

// 悬停只描最内层节点：见上面 .wb-hover 的说明。
var hoverEl: HTMLElement | null = null;
export function setHover(el: HTMLElement | null){
  if (hoverEl === el) return;
  if (hoverEl) hoverEl.classList.remove('wb-hover');
  hoverEl = el;
  if (!el || editorState.preview) return;
  // 槽位有自己的紫色悬停；已选中的节点已经有实线轮廓，不要再叠一层点线。
  if (el.hasAttribute('data-sky-slot') || el.classList.contains('wb-selected')) return;
  el.classList.add('wb-hover');
}
document.addEventListener('mouseover', function(ev: MouseEvent){
  var overEl = eventElement(ev.target);
  if (editorState.preview || !overEl) { setHover(null); hideSlotBar(); return; }
  if (!overEl.closest('.wb-slot-bar')) {
    var hoveredSlot = overEl.closest('[data-sky-slot]');
    if (hoveredSlot) showSlotBar(hoveredSlot);
    else hideSlotBar();
  }
  setHover(overEl.closest('[data-sky-id]') as HTMLElement | null);
}, true);
// 子节点之间移入工具条时也会触发 mouseleave，不能在捕获阶段清掉所属槽位。
document.addEventListener('mouseleave', function(){ setHover(null); hideSlotBar(); });

// 「+ 插入组件」浮标：父窗口在选中变化时发 wb-mark-selected，
// 此处把浮标定位到选中元素底部中央；点击上报插入意图，
// 由父窗口根据 AST 判断目标是容器(inside)还是普通元素(after)。
var insertBtn = document.createElement('button');
insertBtn.type = 'button';
insertBtn.className = 'wb-bridge-insert';
insertBtn.textContent = '+ ' + bridgeText('bridge.insert', '插入组件');
insertBtn.style.display = 'none';
canvasChrome(document.body).appendChild(insertBtn);
insertBtn.addEventListener('click', function(ev: MouseEvent){
  ev.preventDefault(); ev.stopPropagation();
  var id = insertBtn.getAttribute('data-target-id') || '';
  if (id) send('wb-insert-here', { id: id });
});

// 轮播类容器的「+ 插入组件」目标：取当前可见那一屏里的节点，而不是整个容器。
//
// 「＋加一屏」只往轮播里追加一个空 core.container，选中仍停在轮播本身；
// 父窗口按 core.container 判定落点，而轮播不是 container，于是组件被插到轮播
// 外面 —— 用户看到的就是「点插入组件没反应」。这里把目标改写成屏内的节点，
// 父窗口按 container 判定就会落进那一屏，不需要改父窗口。
function visibleSlideOwner(container: Element): Element | null {
  var viewport = container.querySelector('[data-viewport]');
  if (!viewport) return null;
  var slides = container.querySelectorAll('.sky-slide');
  if (!slides.length) return null;
  var base = viewport.getBoundingClientRect().left;
  var best: Element | null = null;
  var bestDist = Infinity;
  for (var i = 0; i < slides.length; i++) {
    var d = Math.abs(slides[i].getBoundingClientRect().left - base);
    if (d < bestDist) { bestDist = d; best = slides[i]; }
  }
  return best ? best.querySelector('[data-sky-id]') : null;
}

// 选中节点不变时，断点切换、局部替换和图片加载也会改变插入位置。
let insertAnchor: HTMLElement | null = null;
const insertObserver = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(syncFloatingTools);
insertObserver?.observe(document.documentElement);
const emptyTargets = new Map<HTMLElement,HTMLButtonElement>();
export function emptyOwner(el: Element | null) {
  const id = el?.getAttribute('data-wb-empty-owner');
  return id ? queryElement(id) : null;
}
// 没有自然高度的空栏仍可点选和接收拖放；投放按钮不参与页面排版和滚动范围。
function syncEmptyTargets(){
  const limit = document.documentElement.clientWidth;
  for (const [el,button] of emptyTargets) {
    const box = el.getBoundingClientRect();
    const width = Math.min(96,box.width,limit);
    button.hidden = !width || box.height >= 18 || el === insertAnchor;
    if (button.hidden) continue;
    button.style.width = width + 'px';
    button.style.left = (box.left + (box.width-width)/2) + 'px';
    button.style.top = Math.min(box.top,document.documentElement.scrollHeight-window.scrollY-24) + 'px';
  }
}
export function syncFloatingTools(){
  syncInsertButton();
  syncEmptyTargets();
  if (activeBarSlot) showSlotBar(activeBarSlot.isConnected ? activeBarSlot : null);
}
function syncInsertButton(){
  const id = editorState.selectedId;
  const el = !editorState.preview && id ? queryElement(id) : null;
  if (el !== insertAnchor) {
    if (insertAnchor && !emptyTargets.has(insertAnchor)) insertObserver?.unobserve(insertAnchor);
    insertAnchor = el;
    if (el) insertObserver?.observe(el);
  }
  if (!el || !id || el.hasAttribute('data-sky-slot')) {
    insertBtn.style.display = 'none';
    return;
  }
  const rect = el.getBoundingClientRect();
  insertBtn.style.display = 'block';
  insertBtn.setAttribute('data-target-id',visibleSlideOwner(el)?.getAttribute('data-sky-id') || id);
  const width = insertBtn.offsetWidth;
  const root = document.documentElement;
  const left = Math.max(0,Math.min(rect.left + (rect.width-width)/2,root.clientWidth-width));
  const bottom = root.scrollHeight - window.scrollY;
  const top = Math.min(rect.bottom + (rect.height < 32 ? 12 : 4), bottom - insertBtn.offsetHeight - 2);
  insertBtn.style.left = left + 'px';
  insertBtn.style.top = top + 'px';
}

// 检查器和结构树能直接选到隐藏的面板子树，不能依赖鼠标仍悬停在对应的菜单项。
// 只接管选中路径，保留作者自己打开的抽屉，转入预览时归还原生开关。
const editedMenus = new Map<HTMLElement,HTMLInputElement|null>();
export function syncEditedMenus() {
  const selected = !editorState.preview && editorState.selectedId ? queryElement(editorState.selectedId) : null;
  const path: HTMLElement[] = [];
  for (let panel = selected?.closest<HTMLElement>('[data-panel-key] > .sky-nav-panel'); panel;
       panel = panel.parentElement?.closest<HTMLElement>('[data-panel-key] > .sky-nav-panel')) {
    path.unshift(panel.parentElement!);
  }
  for (const [item,drawer] of editedMenus) {
    if (path.includes(item)) continue;
    delete item.dataset.wbEditPanel;
    item.style.removeProperty('--wb-edit-panel-shift');
    if (drawer?.checked) {
      drawer.checked = false;
      drawer.dispatchEvent(new Event('change',{bubbles:true}));
    }
    editedMenus.delete(item);
  }
  for (const item of path) {
    const nav = item.closest<HTMLElement>('[data-nav-inline]');
    if (!nav) continue;
    item.dataset.wbEditPanel = '';
    if (!editedMenus.has(item)) editedMenus.set(item,null);
    const toggle = nav.querySelector<HTMLInputElement>(':scope > .sky-nav-toggle');
    const burger = nav.querySelector<HTMLElement>(':scope > .sky-nav-burger');
    if (toggle && !toggle.checked && burger?.getClientRects().length) {
      editedMenus.set(item,toggle);
      toggle.checked = true;
      toggle.dispatchEvent(new Event('change',{bubbles:true}));
    }
    // 预览不依赖前台增强脚本。按外层到内层的顺序测量，内层不能沿用外层的视口偏量。
    const panel = item.querySelector<HTMLElement>(':scope > .sky-nav-panel');
    item.style.setProperty('--wb-edit-panel-shift','0px');
    if (panel && getComputedStyle(panel).position === 'absolute') {
      const rect = panel.getBoundingClientRect();
      const offset = Math.max(16 - rect.left, Math.min(0, document.documentElement.clientWidth - 16 - rect.right));
      if (Math.abs(offset) > 0.5) item.style.setProperty('--wb-edit-panel-shift',offset.toFixed(1)+'px');
    }
  }
}

export function reconcileEmptyTargets(empty: ReadonlyMap<HTMLElement, string>): void {
  for (const [el, id] of empty) {
    if (!emptyTargets.has(el)) {
      const button = document.createElement('button');
      button.type = 'button';
      button.className = 'wb-empty-placeholder';
      button.textContent = insertBtn.textContent;
      button.setAttribute('data-wb-empty-owner',id);
      button.hidden = true;
      emptyTargets.set(el,button);
      canvasChrome(document.body).appendChild(button);
      insertObserver?.observe(el);
    }
  }
  for (const [el,button] of emptyTargets) {
    if (empty.has(el)) continue;
    button.remove();
    if (el !== insertAnchor) insertObserver?.unobserve(el);
    emptyTargets.delete(el);
  }
}
