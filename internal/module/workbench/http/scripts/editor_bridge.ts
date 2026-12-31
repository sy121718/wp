/**
 * editor_bridge.ts — 画布 iframe 内的编辑器桥接脚本（仅编辑器预览注入）。
 *
 * 职责：节点选择标记还原、点击选中上报、选中高亮、容器/元素下方「+ 插入组件」浮标、
 * 拖放落点指示线样式。
 *
 * 为什么是独立文件而不是 Go 字符串常量：它曾是 workbench_page.go 里 387 行的
 * 反引号常量，没有语法高亮、没有 lint、没有任何行为测试（只有 4 处 strings.Contains
 * 守着几个字符串）。挪出来之后它可以被 node 解析检查、可以写独立测试。
 *
 * 运行环境：预览文档 iframe 带 sandbox="allow-scripts"（不透明源），父页无法直接
 * 访问本脚本所在文档。与父窗口的全部交互走 postMessage，契约见
 * docs/editor-preview-isolation.md：信封 {wb, v, token, type}，两端口令
 * targetOrigin="*"，身份只按 event.source 判定。
 *
 * 文案由服务端写入 <script type="application/json" id="wb-bridge-i18n">，
 * 本脚本只读这份 JSON；缺项时用调用处的中文兜底。
 */

import {
  configureBridgeGeometry,
  installBridgeGeometry,
  cancelBridgeGeometry,
  refreshBridgeGeometry,
  applyBridgeGeometryPreview,
  syncBridgeGeometryDocument,
} from "../../../../../pkg/builder/editor/src/js/editor/bridge-geometry.js";
import { gridPicker, gridChoice, gridOf, gridCount, layoutLabels } from "../../../../../pkg/builder/editor/src/js/editor/grid-layout.js";
import type { LayoutLabels } from "../../../../../pkg/builder/editor/src/js/editor/grid-layout.ts";
import { installColumnHandles, showGridPreview } from "../../../../../pkg/builder/editor/src/js/editor/geometry-columns.js";
import { inspectCanvas } from "../../../../../pkg/builder/editor/src/js/editor/canvas-performance.js";
import type { ComponentNode, EditorDocument } from "../../../../../pkg/builder/editor/src/js/editor/contracts";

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
interface BridgeState {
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

/**
 * 拖放上下文：dragover 时记录落点，drop 时按它决定插入位置。
 * 由两段逻辑共同维护 —— 拖走时为 null，落下时读取。
 */
interface DropContext {
    targetID: string | null;
    placement: string;
    inMiddle: boolean;
    hasChildren: boolean;
}

/** 快捷条的候选落位：视口内可用性与与选中元素的相交面积。 */
interface QuickBarSlot {
    left: number;
    top: number;
    inView: boolean;
    overlap: number;
}

/** 把事件的 target 收窄成可查询的元素。 */
function eventElement(target: EventTarget | null): Element | null {
    return target instanceof Element ? target : null;
}

(function(){

  var WB_BRIDGE_W = 'editor-bridge', WB_BRIDGE_V = 1, bridgeToken = '';
  var bridgeOutbox: Array<{ type: string; payload?: Record<string, unknown> }> = [];
  var lastRulerState: Record<string, unknown> | null = null;
  var WB_BRIDGE_TEXT: Record<string, string> = {};
  try {
    var i18nEl = document.getElementById('wb-bridge-i18n');
    if (i18nEl && i18nEl.textContent) WB_BRIDGE_TEXT = JSON.parse(i18nEl.textContent) as Record<string, string>;
  } catch (_) { WB_BRIDGE_TEXT = {}; }
  function bridgeText(key: string, fallback: string): string {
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
  function send(type: string, payload?: Record<string, unknown>): void {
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

  // 编译器把节点 ID 编入 sky-c-* CSS 类；编辑器桥接层将其还原为选择标记。
  //
  // 前缀长度一律取 WB_SKY_PREFIX.length，不写死数字：这里曾是 slice(5)，
  // 而 'sky-c-' 是 6 个字符 —— 每个节点的 data-sky-id 都多出一个前导 "-"，
  // 于是画布发回父窗口的每一条消息（选中 / 直改文本 / 右键操作 / 拖放重排 /
  // 就地插入）带的都是 findNode 查不到的 id：双击能进入编辑态，失焦后
  // 回写被静默丢弃（文字弹回），点选也毫无反应。
  var editorState: BridgeState = { nodes: [], preview: false };
  const updateColumns=installColumnHandles();
  // 列表卡片和循环复用同一节点 ID。当前点击的实例同时用于选择框、几何测量、插入和就地编辑。
  let hitInstance:HTMLElement|null=null;
  function selectedInstance(id:string):HTMLElement|null {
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
  function locateNode(nodes:ComponentNode[],id:string):ComponentNode | undefined {
    for (const node of nodes) {
      if (node.id===id) return node;
      const child=node.children && locateNode(node.children,id);
      if(child)return child;
    }
  }
  function syncColumnHandles(){
    const selected=editorState.selectedId && !editorState.preview && !editorState.busy && (editorState.selectedIds?.length || 0)<2 ? queryElement(editorState.selectedId) : null;
    const grid=selected?.closest<HTMLElement>('[data-wb-grid="true"]') || null;
    updateColumns(grid,{device:editorState.device||'desktop',docRev:editorState.docRev||0,labels:editorState.layoutLabels||layoutLabels(),send});
  }
  var WB_SKY_PREFIX = 'sky-c-';
  // 画布内联图标：iframe 不加载后台的图标库，菜单与快捷条只带这一小份 Lucide 常量。
  // 与 /static/js/icons.js 同源（24×24、stroke 宽度 2），保证两个界面的线条风格一致。
  var ICON_SVG: Record<string, string> = {
    palette: '<path d="M12 3a9 9 0 1 0 0 18c2 0 3-1 2-3s0-4 3-4h1c5 0 5-11-6-11Z"/><circle cx="7" cy="12" r=".6"/><circle cx="10" cy="8" r=".6"/><circle cx="15" cy="8" r=".6"/>',
    layers: '<path d="m12 3 10 5-10 5L2 8Z M2 12l10 5 10-5 M2 16l10 5 10-5"/>',
    box: '<rect x="3" y="3" width="18" height="18" rx="2"/><path d="M12 3v18"/>',
    maximize: '<path d="M3 9V3h6M15 3h6v6M21 15v6h-6M9 21H3v-6"/>',
    ruler: '<path d="M3 6h18v12H3zM7 6v5M12 6v3M17 6v5"/>',
    move: '<path d="M12 2v20M2 12h20M12 2l-3 3M12 2l3 3M12 22l-3-3M12 22l3-3M2 12l3 3M2 12l3-3M22 12l-3-3M22 12l-3 3"/>',
    pencil: '<path d="M21.174 6.812a1 1 0 0 0-3.986-3.987L3.842 16.174a2 2 0 0 0-.5.83l-1.321 4.352a.5.5 0 0 0 .623.622l4.353-1.32a2 2 0 0 0 .83-.497z"/><path d="m15 5 4 4"/>',
    copy: '<rect width="14" height="14" x="8" y="8" rx="2" ry="2"/><path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2"/>',
    // 与 copy 区分：右键菜单里「复制到剪贴板」和「创建副本」相邻，同图标会误点。
    'copy-plus': '<rect width="14" height="14" x="8" y="8" rx="2" ry="2"/><path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2"/><path d="M15 12v6"/><path d="M12 15h6"/>',
    scissors: '<circle cx="6" cy="6" r="3"/><path d="M8.12 8.12 12 12"/><path d="M20 4 8.12 15.88"/><circle cx="6" cy="18" r="3"/><path d="M14.8 14.8 20 20"/>',
    clipboard: '<path d="M11 14h10"/><path d="M16 4h2a2 2 0 0 1 2 2v1.344"/><path d="m17 18 4-4-4-4"/><path d="M8 4H6a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h12a2 2 0 0 0 1.793-1.113"/><rect x="8" y="2" width="8" height="4" rx="1"/>',
    'arrow-up': '<path d="m5 12 7-7 7 7"/><path d="M12 19V5"/>',
    'arrow-down': '<path d="M12 5v14"/><path d="m19 12-7 7-7-7"/>',
    sparkles: '<path d="M11.017 2.814a1 1 0 0 1 1.966 0l1.051 5.558a2 2 0 0 0 1.594 1.594l5.558 1.051a1 1 0 0 1 0 1.966l-5.558 1.051a2 2 0 0 0-1.594 1.594l-1.051 5.558a1 1 0 0 1-1.966 0l-1.051-5.558a2 2 0 0 0-1.594-1.594l-5.558-1.051a1 1 0 0 1 0-1.966l5.558-1.051a2 2 0 0 0 1.594-1.594z"/><path d="M20 2v4"/><path d="M22 4h-4"/><circle cx="4" cy="20" r="2"/>',
    pointer: '<path d="M14 4.1 12 6"/><path d="m5.1 8-2.9-.8"/><path d="m6 12-1.9 2"/><path d="M7.2 2.2 8 5.1"/><path d="M9.037 9.69a.498.498 0 0 1 .653-.653l11 4.5a.5.5 0 0 1-.074.949l-4.349 1.041a1 1 0 0 0-.74.739l-1.04 4.35a.5.5 0 0 1-.95.074z"/>',
    trash: '<path d="M10 11v6"/><path d="M14 11v6"/><path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6"/><path d="M3 6h18"/><path d="M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/>',
    expand: '<path d="m15 15 6 6"/><path d="m15 9 6-6"/><path d="M21 16v5h-5"/><path d="M21 8V3h-5"/><path d="M3 16v5h5"/><path d="m3 21 6-6"/><path d="M3 8V3h5"/><path d="M9 9 3 3"/>',
    'align-left': '<path d="M21 6H3"/><path d="M15 12H3"/><path d="M17 18H3"/>',
    'align-center': '<path d="M21 6H3"/><path d="M17 12H7"/><path d="M19 18H5"/>',
    'align-right': '<path d="M21 6H3"/><path d="M21 12H9"/><path d="M21 18H7"/>'
  };
  function iconSvg(name: string): string {
    return '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" ' +
      'stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' + (ICON_SVG[name] || '') + '</svg>';
  }
  document.querySelectorAll('[class]').forEach(function(el){
    el.classList.forEach(function(cls){
      if (cls.indexOf(WB_SKY_PREFIX) !== 0) return;
      el.setAttribute('data-sky-id', cls.slice(WB_SKY_PREFIX.length));
    });
  });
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

  // 画布内元素可直接拖动重排：与大纲树/组件库共用同一数据键。
  // 拖放落点在本桥接内计算（iframe 每次刷新必然重新注入，
  // 不依赖父窗口绑定时序），通过 wb-canvas-drop 消息交父窗口执行 AST 变更。
  var dropCtx: DropContext | null = null;
  function lockedTarget(el: Element | null): boolean {
    if (!el?.closest('[data-wb-locked="true"]')) return false;
    send('wb-editor-op', { op: 'rejected', cause: 'locked' });
    return true;
  }
  function clearDropMarks(){
    showGridPreview();
    document.querySelectorAll('.wb-drop-before,.wb-drop-after,.wb-drop-inside').forEach(function(el){
      el.classList.remove('wb-drop-before','wb-drop-after','wb-drop-inside');
    });
  }
  document.addEventListener('dragstart', function(ev: DragEvent){
    var el = eventElement(ev.target);
    if (editorState.preview || !el || lockedTarget(el)) { ev.preventDefault(); return; }
    // 槽位子树（页眉 / 页脚）不属于本页 AST：拖它只会得到一次无人响应 moveNode。
    if (el.closest('[data-sky-slot]')) return;
    var target = el.closest('[data-sky-id]') as HTMLElement | null;
    if(!target || !ev.dataTransfer) return;
    ev.dataTransfer.effectAllowed = 'move';
    ev.dataTransfer.setData('application/x-wb-node', target.getAttribute('data-sky-id') || '');
    target.style.opacity = '0.4';
    setTimeout(function(){ target!.style.opacity = ''; }, 0);
  }, true);
  document.addEventListener('dragover', function(ev: DragEvent){
    var el = eventElement(ev.target);
    dropCtx=null;
    clearDropMarks();
    if (editorState.preview || !el || el.closest('[data-wb-locked="true"]')) return;
    // 槽位子树不接收落点：往里插组件等于往「站点结构里那份块」插，而这里改的是本页文档。
    if (el.closest('[data-sky-slot]')) { clearDropMarks(); dropCtx = null; return; }
    var target = emptyOwner(el) || el.closest('[data-sky-id]');
    clearDropMarks();
    if(!target) return;
    ev.preventDefault();
    var rect = target.getBoundingClientRect();
    var offset = ev.clientY - rect.top;
    var inMiddle = offset > rect.height * .3 && offset < rect.height * .7;
    var placement = inMiddle ? 'inside' : (offset < rect.height / 2 ? 'before' : 'after');
    const x=ev.clientX-rect.left;
    const edge=Math.min(72,rect.width*.22);
    const empty=target.classList.contains('wb-empty-container');
    const parent=target.parentElement?.closest<HTMLElement>('[data-sky-id]');
    if (empty) { placement='inside'; inMiddle=true; }
    else if(inMiddle && (x<edge || x>rect.width-edge) && (!parent || parent.dataset.wbContainer==='true') &&
          !ev.dataTransfer?.types.includes('application/x-wb-preset') && !['absolute','fixed'].includes(getComputedStyle(target).position)) {
      placement=x<edge?'left':'right';
      inMiddle=false;
      const gridParent=parent?.closest<HTMLElement>('[data-wb-split-parent="true"]');
      const node=gridParent && editorState.doc && locateNode(editorState.doc.root,gridParent.dataset.skyId||'');
      const grid=gridOf(node);
      const count=grid ? (grid.split==='auto'? Math.min(3,(node?.children?.length||0)+1):gridCount(grid,editorState.device||'desktop')):2;
      showGridPreview(gridParent||target,String(count||2),editorState.layoutLabels||layoutLabels(),x<edge?'left':'right');
    }
    if(placement!=='left' && placement!=='right') target.classList.add('wb-drop-' + placement);
    dropCtx = { targetID: target.getAttribute('data-sky-id'), placement: placement, inMiddle: inMiddle, hasChildren: target.children.length > 0 };
  });
  document.addEventListener('dragleave', function(ev: DragEvent){
    if (!ev.relatedTarget) { clearDropMarks(); dropCtx = null; }
  });
  document.addEventListener('drop', function(ev: DragEvent){
    if (editorState.preview) return;
    ev.preventDefault();
    clearDropMarks();
    if (!ev.dataTransfer || eventElement(ev.target)?.closest('[data-sky-slot]') || lockedTarget(eventElement(ev.target))) return;
    var ctx: DropContext = dropCtx || { targetID: null, placement: '', inMiddle: false, hasChildren: false };
    dropCtx = null;
    var componentType = ev.dataTransfer.getData('application/x-wb-component');
    var presetID = ev.dataTransfer.getData('application/x-wb-preset');
    if (componentType || presetID) {
      // 组件库 / 预设拖入：落点已在本桥接的 dragover 里算好，交父窗口执行 AST 插入。
      send('wb-drop-component', {
        itemType: componentType,
        presetID: presetID,
        blockID: ev.dataTransfer.getData('application/x-wb-block') || '',
        targetID: ctx.targetID || '',
        placement: ctx.placement || 'after',
        inMiddle: !!ctx.inMiddle,
        hasChildren: !!ctx.hasChildren
      });
      return;
    }
    var nodeID = ev.dataTransfer.getData('application/x-wb-node');
    if (!nodeID) return;
    send('wb-canvas-drop', {
      nodeID: nodeID,
      targetID: ctx.targetID || '',
      placement: ctx.placement || 'after',
      inMiddle: !!ctx.inMiddle,
      hasChildren: !!ctx.hasChildren
    });
  });

  // 画布编辑器状态的视觉契约：组件 border 贴着盒模型边缘、由作者的颜色与粗细决定；
  // 辅助层只接收经通道认证的色值，不在站点根节点设置主题或样式变量。
  const toolStyle = document.createElement('style');
  document.head.appendChild(toolStyle);
  window.addEventListener('message', function (event) {
    const message = bridgeMessage(event);
    if (!message || message.type !== 'wb-tool-palette') return;
    const values: string[] = [];
    for (const name of ['ink', 'surface', 'muted', 'divider', 'hover', 'action', 'contrast', 'line', 'guide']) {
      const color = message[name];
      if (typeof color !== 'string' || !/^#(?:[0-9a-f]{3}|[0-9a-f]{6})$/i.test(color)) return;
      values.push(`--wb-${name}:${color}`);
    }
    toolStyle.textContent = `
      .wb-grid-preview,.wb-bridge-insert,.wb-slot-bar,.wb-ctx-menu,[data-wb-geometry],[data-wb-layout-tool],[data-wb-geometry-toolbar],
      [data-wb-geometry-move-badge],[data-wb-geometry-readout],[data-wb-geometry-handle],
      [data-wb-batch-toolbar],[data-wb-guides],[data-wb-marquee] {${values.join(';')}}
      [data-sky-id].wb-hover,[data-sky-id].wb-editing,[data-sky-id].wb-drop-inside,
      html:not([data-wb-preview]) .wb-empty-container:not(.wb-selected) {outline-color:${message.line} !important}
      .wb-slot,.wb-slot:hover {outline-color:${message.guide} !important}
      [data-sky-id].wb-drop-before {box-shadow:0 -3px ${message.line}}
      [data-sky-id].wb-drop-after {box-shadow:0 3px ${message.line}}`;
  });

  //
  // 为什么必须在外侧：outline-offset:-1px/-2px 的轮廓正好压住元素边界，与 border 同形同宽。
  // 于是用户看到的是「边框宽度设 0 还留一圈黑线」「设了 89px 蓝边框，最外圈那条黑线还在」——
  // 那圈线从来不由作者的边框属性控制，它是选中态。放到外侧、换主色、再加四角方点，
  // 用户才能一眼读出「这是编辑器的选择框，不是我设的边」。
  //
  // 编辑标记不消费站点的 --sky-c-primary：作者可能把主色用作内容边框，不能混作编辑状态。
  var style = document.createElement('style');
  style.textContent = [
    '[data-sky-id]{cursor:pointer;}',
    'html.wb-geometry-sort [data-sky-id]{cursor:grab;}',
    // 悬停用点线 + 更低透明度，并且只落在**最内层**节点上（JS 见下方 mouseover）：
    // 纯 CSS :hover 会把整条祖先链都描一圈，视觉上就是「每层都有边框」。
    '[data-sky-id].wb-hover{outline:1px dashed currentColor;outline-offset:2px;}',
    '.wb-bridge-insert{',
    '  position:fixed;z-index:99998;box-sizing:border-box;max-width:100%;overflow:clip;',
    '  padding:4px 12px;font-size:12px;line-height:1.6;white-space:nowrap;',
    '  color:var(--wb-contrast,#fff);background:var(--wb-action,#161617);border:none;border-radius:999px;cursor:pointer;',
    '  box-shadow:0 2px 10px rgba(24,24,27,.4);',
    '}',
    '.wb-bridge-insert:hover{filter:brightness(.85);}',
    // 拖放落点：before/after 是贴着元素外侧的 3px 色条，inside 是外侧虚线框。
    '[data-sky-id].wb-drop-inside{outline:2px dashed currentColor;outline-offset:2px;}',
    // 槽位使用参考线色，与普通节点区分。
    // 选择器用 .wb-slot 而非 [data-sky-slot]，因为槽位框架（data-sky-slot-frame）也带这个类。
    '.wb-slot{outline:1px dashed currentColor;outline-offset:2px;}',
    '.wb-slot:hover{outline:2px dashed currentColor;}',
    '.wb-slot[data-sky-degrade]{min-height:44px;box-sizing:border-box;}',
    '.wb-slot-bar{position:fixed;z-index:99999;display:inline-flex;align-items:center;gap:4px;padding:3px 6px;background:var(--wb-action,#161617);color:var(--wb-contrast,#fff);border-radius:6px;box-shadow:0 4px 14px rgba(0,0,0,.2);font:12px/1.4 system-ui,-apple-system,sans-serif;}',
    '.wb-slot-bar-btn{border:0;background:transparent;color:inherit;font:inherit;padding:2px 4px;border-radius:4px;cursor:pointer;white-space:nowrap;}',
    '.wb-slot-bar-btn:hover{background:rgba(255,255,255,.18);}',
    '.wb-slot-bar-btn.is-alt{opacity:.9;border-left:1px solid rgba(255,255,255,.25);padding-left:8px;border-radius:0 4px 4px 0;}',
    '.sky-preview-notice{display:none!important;}',
  ].join('');
  document.head.appendChild(style);

  function slotPayloadOf(type: string, slotEl: Element) {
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
  document.body.appendChild(slotBar);
  var activeBarSlot: Element | null = null;
  function hideSlotBar() {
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
  function setHover(el: HTMLElement | null){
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

  // 画布内放行的组件交互控件：点击它们交给组件脚本（翻页 / 切档 / 圆点跳转），
  // 桥接只上报选中、不阻断事件。
  //
  // 名单从「逐个组件登记」泛化为「语义交互元素全放行」：开关、分段、滑块、
  // 勾选、打分、标签输入、折叠面板、详情弹层……各自都是 button/summary/input/
  // label 或带 ARIA 控件角色。按组件登记必然漏 —— 漏掉的组件在编辑器里
  // 一律表现为「点了没反应」，而发布页又好使，最难自查。链接仍不放行：
  // 画布里点链接不应跳走，只选中。
  var CANVAS_INTERACTIVE = '[data-prev],[data-next],[data-goto],[data-slide-to],' +
    '.gallery-prev,.gallery-next,.gallery-dot,.sky-slider-dot,.sky-ifc-dot,' +
    '.sky-tabs > .sky-tabs-nav > label,.sky-tabs > .sky-tabs-nav > input,.sky-accordion > .sky-accordion-item > summary,' +
    'button,summary,label,input,select,textarea,' +
    '[role="switch"],[role="tab"],[role="radio"],[role="checkbox"],[role="slider"],[role="button"]';

  // 编辑态切换选区或点选普通节点时释放滞留焦点，避免 preventDefault 阻断 blur 后旧按钮常驻异色焦点框。
  function clearStaleFocus(keepEl?: Element | null): void {
    if (editorState.preview) return;
    var active = document.activeElement;
    if (!(active instanceof HTMLElement) || active === document.body || active === document.documentElement) return;
    if (active.isContentEditable) return;
    if (keepEl && keepEl.contains(active)) return;
    active.blur();
  }

  document.addEventListener('click', function(ev: MouseEvent){
    if (editorState.preview) return;
    // 槽位优先：点页眉 / 页脚（含它们内部的内容）走的不是「选中本页节点」，
    // 而是「这段 DOM 属于站点结构」——父窗口据此打开槽位面板。
    var hit = eventElement(ev.target);
    var clickEl = emptyOwner(hit) || hit;
    if (clickEl?.closest('.wb-slot-bar-btn')) return;
    if (clickEl?.closest('.wb-slot-bar') && activeBarSlot) {
      clearStaleFocus();
      ev.preventDefault(); ev.stopPropagation();
      send('wb-slot-select', slotPayloadOf('wb-slot-select',activeBarSlot));
      return;
    }
    if (clickEl?.closest("[data-wb-geometry],[data-wb-layout-tool],[data-wb-ruler],[data-wb-guides]")) return;
    // 组件交互控件（轮播箭头 / 圆点 / 图册翻页）把事件还给组件脚本。
    // 这里在 capture 阶段：一旦 preventDefault + stopPropagation，元素自身的 click
    // 监听永远收不到 —— 画布里的箭头就会「点了没反应」（用户报的那个现象）。
    // 仍然上报选中，作者点箭头时面板照常切到该轮播。
    var interactive = clickEl ? clickEl.closest(CANVAS_INTERACTIVE) : null;
    if (interactive) {
      var owner = clickEl!.closest('[data-sky-id]');
      if (owner) send('wb-select', { id: owner.getAttribute('data-sky-id'), shiftKey: ev.shiftKey, ctrlKey: ev.ctrlKey, metaKey: ev.metaKey });
      // 鼠标点击非输入控件（按钮/标签等）后释放焦点，保留表单输入与键盘操作焦点。
      if (ev.detail > 0 && !interactive.matches('input,select,textarea,[contenteditable]')) {
        setTimeout(function () {
          if (!editorState.preview && document.activeElement === interactive && interactive instanceof HTMLElement && !interactive.isContentEditable) {
            interactive.blur();
          }
        }, 0);
      }
      return;
    }
    var slotEl = clickEl ? clickEl.closest('[data-sky-slot]') : null;
    if (slotEl) {
      clearStaleFocus();
      ev.preventDefault(); ev.stopPropagation();
      send('wb-slot-select', {
        slot: slotEl.getAttribute('data-sky-slot') || '',
        ref: slotEl.getAttribute('data-sky-slot-ref') || slotEl.getAttribute('data-sky-ref') || '',
        refKind: slotEl.getAttribute('data-sky-slot-ref-kind') || '',
        degrade: slotEl.getAttribute('data-sky-degrade') || '',
        id: slotEl.getAttribute('data-sky-id') || ''
      });
      return;
    }
    var target = clickEl ? clickEl.closest('[data-sky-id]') : null;
    if(!target) {
      clearStaleFocus();
      return;
    }
    clearStaleFocus();
    ev.preventDefault(); ev.stopPropagation();
    if (lockedTarget(target)) return;
    if(target.classList.contains('wb-empty-container')){
      send('wb-select',{id:target.getAttribute('data-sky-id')});
      send('wb-insert-here',{id:target.getAttribute('data-sky-id')});
      return;
    }
    send('wb-select', { id: target.getAttribute('data-sky-id'), shiftKey: ev.shiftKey, ctrlKey: ev.ctrlKey, metaKey: ev.metaKey });
  }, true);

  // 画布是编辑现场：表单控件现在能获得焦点与点击，但提交必须拦下 ——
  // 真提交会把 iframe 导航走，编辑器直接白屏。发布页没有这条拦截。
  document.addEventListener('submit', function(ev: Event){
    if (editorState.preview) return;
    ev.preventDefault();
  }, true);

  // 「+ 插入组件」浮标：父窗口在选中变化时发 wb-mark-selected，
  // 此处把浮标定位到选中元素底部中央；点击上报插入意图，
  // 由父窗口根据 AST 判断目标是容器(inside)还是普通元素(after)。
  var insertBtn = document.createElement('button');
  insertBtn.type = 'button';
  insertBtn.className = 'wb-bridge-insert';
  insertBtn.textContent = '+ ' + bridgeText('bridge.insert', '插入组件');
  insertBtn.style.display = 'none';
  document.body.appendChild(insertBtn);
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
  function emptyOwner(el: Element | null) {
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
  function syncFloatingTools(){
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
  function syncEditedMenus() {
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

  window.addEventListener('message', function(ev: MessageEvent){
    var d = bridgeMessage(ev);
    if (!d) return;
    if(d.type==='wb-editor-refresh'){applyEditorState();return;}
    if (d.type === 'wb-mark-selected' && !editorState.preview) {
      document.querySelectorAll('[data-sky-id].wb-selected').forEach(function (old) {
        old.classList.remove('wb-selected');
      });
      if (d.firstInstance || editorState.selectedId !== d.id) restoreMotion();
      if (d.firstInstance) hitInstance=null;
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

  // ========== 画布直改三件套（对标 Figma/Elementor 就地编辑） ==========

  // 0) 表格字段就地编辑：caption / 表头 / 单元格由组件模板标记 data-wb-field，
  //    手势与文本组件一致（双击进入、失焦/回车保存、Esc 放弃），但回写的是字段路径，
  //    因此发 wb-edit-field 而不是 wb-edit-text。空格子也要能进：没有文本节点时补 <br> 占位。
  function normalizeFieldText(v: string | null): string {
    // 产物里的标题/单元格是单行文本：换行只会在渲染时被压成空格，这里提前归一。
    return (v || '').replace(/\s+/g, ' ').trim();
  }
  function startFieldEdit(target: HTMLElement, owner: HTMLElement): void {
    if (target.isContentEditable) return;
    var field = target.getAttribute('data-wb-field') || '';
    var ownerId = owner.getAttribute('data-sky-id') || '';
    if (!field || !ownerId) return;
    var originalHTML = target.innerHTML;
    var originalText = normalizeFieldText(target.textContent);
    var selection = window.getSelection();
    var originalRange = selection && selection.rangeCount ? selection.getRangeAt(0).cloneRange() : null;
    var finished = false;
    target.setAttribute('contenteditable', 'plaintext-only');
    target.setAttribute('draggable', 'false');
    // 空文本节点不给光标：补一个 <br> 占位，取消时按 originalHTML 还原、保存时按 textContent 取值。
    if (!target.textContent) target.innerHTML = '<br>';
    target.focus();
    var range = document.createRange();
    range.selectNodeContents(target);
    var sel = window.getSelection();
    if (sel) { sel.removeAllRanges(); sel.addRange(range); }
    target.classList.add('wb-editing');
    function finish(save: boolean){
      if (finished) return;
      finished = true;
      target.removeAttribute('contenteditable');
      target.classList.remove('wb-editing');
      target.removeEventListener('blur', onBlur);
      target.removeEventListener('keydown', onKey);
      target.setAttribute('draggable', 'true');
      var next = normalizeFieldText(target.textContent);
      if (save && next !== originalText) {
        send('wb-edit-field', { id: ownerId, field: field, value: next });
      } else {
        target.innerHTML = originalHTML;
        if (originalRange && selection) { try { selection.removeAllRanges(); selection.addRange(originalRange); } catch (_) {} }
      }
      // 保存后父窗口会重绘画布；取消时文本回到原样，角标都要跟着回位。
    }
    function onBlur(){ finish(true); }
    function onKey(e: KeyboardEvent){
      if (e.isComposing) return;
      if (e.key === 'Enter' && !e.shiftKey) { e.preventDefault(); target.blur(); }
      if (e.key === 'Escape') { e.preventDefault(); finish(false); }
    }
    target.addEventListener('blur', onBlur);
    target.addEventListener('keydown', onKey);
  }

  // 「编辑文本」入口（右键菜单 / 快捷条）：优先落在节点内部的字段标记上。
  // 表格节点外层是滚动容器（不在文本叶节点白名单里），直接对它派发双击只会静默无反应；
  // 有 data-wb-field 子元素时改的是那段文字（标题优先，其次第一个单元格）。
  function enterTextEdit(id: string): void {
    var el = queryElement(id);
    if (!el) return;
    var host = el.matches('[data-wb-field]') ? el : el.querySelector('[data-wb-field]');
    (host || el).dispatchEvent(new MouseEvent('dblclick', {bubbles: true}));
  }

  // 1) 双击就地编辑：文本类组件（heading/text/button/card 等）双击 →
  //    contenteditable 就地编辑 → 失焦/回车回写 AST（wb-edit-text 消息）。
  document.addEventListener('dblclick', function(ev: MouseEvent){
    var dblEl = eventElement(ev.target);
    if (editorState.preview || !dblEl || lockedTarget(dblEl)) return;
    // 双击槽位（页眉 / 页脚 / 公告条）直达对应结构模板编辑（类 Elementor）。
    var dblSlot = dblEl.closest('[data-sky-slot]');
    if (dblSlot) {
      ev.preventDefault(); ev.stopPropagation();
      send('wb-slot-edit', slotPayloadOf('wb-slot-edit', dblSlot));
      return;
    }
    var found = dblEl.closest('[data-sky-id]') as HTMLElement | null;
    if(!found) return;
    var nodeFact = editorState.nodes.find(function (node) { return node.id === found!.dataset.skyId; });
    if (nodeFact && !nodeFact.locked && ['core.productList','core.articleList'].includes(nodeFact.type)) {
      ev.preventDefault();ev.stopPropagation();
      send('wb-ctx',{id:nodeFact.id,op:'edit-card'});
      return;
    }
    if (nodeFact && nodeFact.type === 'core.text' && !nodeFact.locked) {
      ev.preventDefault(); ev.stopPropagation();
      send('wb-open-text-panel', { id: nodeFact.id });
      return;
    }
    // 表格里的标题/表头/单元格带 data-wb-field：它们不是「一段 text prop」，
    // 回写要按字段路径发生（caption / header:i / cell:r:c），所以先于文本叶节点判定，
    // 且字段元素的最近 sky 节点必须就是命中的节点（嵌套表格、槽位不被误认）。
    var fieldEl = dblEl.closest('[data-wb-field]') as HTMLElement | null;
    if (fieldEl && fieldEl.closest('[data-sky-id]') === found) {
      ev.preventDefault(); ev.stopPropagation();
      startFieldEdit(fieldEl, found);
      return;
    }
    // 只对文本叶节点直改，容器或复合组件不能被压成一段文字。
    var textTarget = /^(H[1-6]|P|A|BUTTON|BLOCKQUOTE|SPAN)$/.test(found.tagName) ? found : found.querySelector<HTMLElement>('.sky-heading-main');
    if (!textTarget || found.querySelector('[data-sky-id]')) return;
    // 收窄后固定为 const：下面的 finish/onBlur/onKey 闭包会再次读它，
    // 闭包内 TS 不会保留 `var` 的收窄结果。
    const target = textTarget;
    ev.preventDefault(); ev.stopPropagation();
    // 已在编辑中不重复进入。
    if (target.isContentEditable) return;
    var originalHTML = target.innerHTML;
    var originalText = target.textContent;
    var selection = window.getSelection();
    var originalRange = selection && selection.rangeCount ? selection.getRangeAt(0).cloneRange() : null;
    var finished = false;
    target.setAttribute('contenteditable', 'plaintext-only');
    target.setAttribute('draggable', 'false');
    target.focus();
    // 全选文本（就地替换习惯）。
    var range = document.createRange();
    range.selectNodeContents(target);
    var sel = window.getSelection();
    if (sel) { sel.removeAllRanges(); sel.addRange(range); }
    target.classList.add('wb-editing');
    function finish(save: boolean){
      if (finished) return;
      finished = true;
      target.removeAttribute('contenteditable');
      target.classList.remove('wb-editing');
      target.removeEventListener('blur', onBlur);
      target.removeEventListener('keydown', onKey);
      target.setAttribute('draggable', 'true');
      if (save && target.textContent !== originalText) {
        send('wb-edit-text', { id: found!.getAttribute('data-sky-id'), text: target.textContent });
      } else {
        target.innerHTML = originalHTML;
        if (originalRange && selection) { try { selection.removeAllRanges(); selection.addRange(originalRange); } catch (_) {} }
      }
    }
    // 就地编辑改了文本宽度，选中框要跟着长。
    function onBlur(){ finish(true); }
    function onKey(e: KeyboardEvent){
      if (e.isComposing) return;
      if (e.key === 'Enter' && !e.shiftKey) { e.preventDefault(); target.blur(); }
      if (e.key === 'Escape') { e.preventDefault(); finish(false); }
    }
    target.addEventListener('blur', onBlur);
    target.addEventListener('keydown', onKey);
  });

  // 2) 画布右键菜单：编辑/复制/粘贴到内部/删除/上移/下移/隐藏 + 动效快捷项。
  var ctxMenu: HTMLElement | null = null;
  function closeCtxMenu(){ if (ctxMenu) { ctxMenu.remove(); ctxMenu = null; send('wb-context-menu', { open: false }); showGridPreview(); } }
  document.addEventListener('keydown',ev=>{if(ctxMenu && ev.key==='Escape'){ev.preventDefault();ev.stopImmediatePropagation();closeCtxMenu();}},true);
  document.addEventListener('contextmenu', function(ev: MouseEvent){
    var ctxEl = eventElement(ev.target);
    if (!ctxEl) return;
    if (editorState.preview || lockedTarget(ctxEl)) return;
    var slotHit = ctxEl.closest('.wb-slot-bar') ? activeBarSlot : ctxEl.closest('[data-sky-slot]');
    closeCtxMenu();
    if (slotHit) {
      // 槽位没有「复制 / 删除 / 上下移」这类本页操作：它只有「去改那个块」。
      ev.preventDefault(); ev.stopPropagation();
      send('wb-slot-select', {
        slot: slotHit.getAttribute('data-sky-slot') || '',
        ref: slotHit.getAttribute('data-sky-slot-ref') || slotHit.getAttribute('data-sky-ref') || '',
        refKind: slotHit.getAttribute('data-sky-slot-ref-kind') || '',
        degrade: slotHit.getAttribute('data-sky-degrade') || '',
        id: slotHit.getAttribute('data-sky-id') || ''
      });
      return;
    }
    var target = emptyOwner(ctxEl) || ctxEl.closest('[data-sky-id]');
    if(!target) return; // 画布空白处不拦截（浏览器原生菜单）。
    ev.preventDefault(); ev.stopPropagation();
    var id = target.getAttribute('data-sky-id');
    const multi=!!id && (editorState.selectedIds?.length||0)>1 && editorState.selectedIds?.includes(id);
    if (!multi) send('wb-select', { id: id });
    ctxMenu = document.createElement('div');
    ctxMenu.className = 'wb-ctx-menu';
    function item(icon: string, label: string, action: () => void){
      var b = document.createElement('button');
      b.type = 'button';
      // 空图标（效果子项）也占一个图标位，让子项文字与上面各级左对齐。
      var ico = document.createElement('span'); ico.className = 'wb-ctx-ico';
      if (icon) { ico.innerHTML = iconSvg(icon); }
      b.appendChild(ico);
      var text = document.createElement('span'); text.textContent = label;
      b.appendChild(text);
      b.addEventListener('click', function(e: MouseEvent){ e.stopPropagation(); closeCtxMenu(); action(); });
      ctxMenu!.appendChild(b);
    }
    function separator(){ var s = document.createElement('div'); s.className='wb-ctx-sep'; ctxMenu!.appendChild(s); }
    function sendCtx(msg: Record<string, unknown>){ send(typeof msg.type === 'string' ? msg.type : 'wb-ctx', msg); }
    function submenu(
      icon: string,
      label: string,
      build: (add: (icon: string, label: string, action: () => void) => void) => void,
    ){
      var wrap = document.createElement('div'); wrap.className = 'wb-ctx-sub-wrap';
      var b = document.createElement('button'); b.type = 'button'; b.className = 'wb-ctx-parent';
      var ico = document.createElement('span'); ico.className = 'wb-ctx-ico';
      if (icon) ico.innerHTML = iconSvg(icon);
      b.appendChild(ico);
      var text = document.createElement('span'); text.textContent = label; b.appendChild(text);
      var sub = document.createElement('div'); sub.className = 'wb-ctx-sub';
      function open(){
        ctxMenu?.querySelectorAll('.wb-ctx-sub-wrap.is-open').forEach(other=>other.classList.remove('is-open'));
        wrap.classList.add('is-open');
        const r=wrap.getBoundingClientRect();
        sub.style.left=Math.max(4,Math.min(innerWidth-sub.offsetWidth-4,r.right+sub.offsetWidth>innerWidth-4?r.left-sub.offsetWidth:r.right))+'px';
        sub.style.top=Math.max(4,Math.min(innerHeight-sub.offsetHeight-4,r.top))+'px';
      }
      b.addEventListener('click', function(e: MouseEvent){
        e.stopPropagation();
        if (wrap.classList.contains('is-open')) wrap.classList.remove('is-open'); else open();
      });
      b.addEventListener('pointerenter', event=>{if(event.pointerType==='mouse')open();});
      b.addEventListener('keydown', event=>{if(event.key==='ArrowRight'){event.preventDefault();open();sub.querySelector('button')?.focus();}});
      wrap.addEventListener('pointerleave', function(){ wrap.classList.remove('is-open'); });
      build(function(icon2: string, label2: string, action2: () => void){
        var sb = document.createElement('button'); sb.type = 'button';
        var si = document.createElement('span'); si.className = 'wb-ctx-ico';
        if (icon2) si.innerHTML = iconSvg(icon2);
        sb.appendChild(si);
        var st = document.createElement('span'); st.textContent = label2; sb.appendChild(st);
        sb.addEventListener('click', function(e: MouseEvent){ e.stopPropagation(); closeCtxMenu(); action2(); });
        sub.appendChild(sb);
      });
      wrap.appendChild(b); wrap.appendChild(sub); ctxMenu!.appendChild(wrap);
    }
    const action=(op:string,value='')=>()=>sendCtx({type:'wb-ctx',id,op,value});
    const facts=editorState.nodes.find(node=>node.id===id);
    const labels=editorState.layoutLabels || layoutLabels();
    const parent=target.parentElement?.closest<HTMLElement>('[data-sky-id]');
    const insideGrid=parent && parent.dataset.wbSplitParent==='true';
    const isContainer=facts?.type==='core.container';
    const isList=facts?.type==='core.articleList' || facts?.type==='core.productList';
    const canPaste=isContainer || ['core.dialog','core.bottomsheet','core.slider','core.tabs','core.accordion','core.marquee','core.cardstack','core.slot','core.collectionLoop'].includes(facts?.type || '');
    if (multi || isContainer) {
      const title=document.createElement('div');
      title.className='wb-ctx-group';
      title.textContent=multi?labels.batch:labels.split;
      const grid=gridOf(editorState.doc && locateNode(editorState.doc.root,id || ''));
      const selected=grid && !multi ? gridChoice(grid,editorState.device||'desktop') : '';
      ctxMenu.append(title,gridPicker(labels,selected,code=>{
        closeCtxMenu();
        action(multi?'arrange-selection':'split',code)();
      },multi?undefined:code=>showGridPreview(target!,code,labels)));
      separator();
    }
    if (multi) {
      const batch=(op:string,opts?:Record<string,string>)=>()=>send('wb-batch-op',{op,...opts});
      item('copy-plus',labels.copy,action('duplicate'));
      submenu('scissors',labels.tools,add=>{
        add('copy',bridgeText('bridge.copy','复制'),action('copy'));
        add('scissors',bridgeText('bridge.cut','剪切'),action('cut'));
        if(editorState.canPasteStyle)add('palette',labels.pasteStyle,action('paste-style'));
        add('trash',bridgeText('bridge.delete','删除'),action('delete'));
      });
      submenu('arrow-up',labels.arrange,add=>{
        add('arrow-up',bridgeText('bridge.moveUp','上移'),action('move-up'));
        add('arrow-down',bridgeText('bridge.moveDown','下移'),action('move-down'));
      });
      item('box',labels.group,batch('group'));
      item('align-left',labels.row,action('arrange-selection','row'));
      item('align-center',labels.stack,action('arrange-selection','stack'));
      item('',labels.groupX,batch('distribute',{axis:'x'}));
      item('',labels.groupY,batch('distribute',{axis:'y'}));
      item('',labels.lock,batch('toggle-locked'));
      item('',labels.hide,batch('toggle-hidden'));
    } else {
      if (isList) item('pencil',labels.card,action('edit-card'));
      if (facts?.type==='core.text' || facts?.type==='core.heading' || target.querySelector('[data-wb-field]')) {
        item('pencil',bridgeText('bridge.editText','编辑文本'),()=>enterTextEdit(id || ''));
      }
      if (insideGrid && isContainer) {
        submenu('box',labels.columns,add=>{
          add('',labels.addLeft,action('column-left'));
          add('',labels.addRight,action('column-right'));
          add('',labels.merge,action('merge-column'));
        });
      }
      item('palette',labels.style,action('style'));
      submenu('sparkles',labels.motion,add=>{
        add('sparkles',labels.motion,action('motion'));
        add('copy',labels.copyMotion,action('copy-motion'));
        add('pointer',bridgeText('bridge.hoverLift','悬浮上浮'),action('hover','lift'));
      });
      submenu('scissors',labels.tools,add=>{
        add('copy',bridgeText('bridge.copy','复制'),action('copy'));
        add('scissors',bridgeText('bridge.cut','剪切'),action('cut'));
        if(canPaste)add('clipboard',bridgeText('bridge.pasteInside','粘贴到内部'),action('paste-inside'));
        add('palette',labels.copyStyle,action('copy-style'));
        if(editorState.canPasteStyle)add('palette',labels.pasteStyle,action('paste-style'));
      });
      item('copy-plus',labels.copy,action('duplicate'));
      separator();
      submenu('arrow-up',labels.arrange,add=>{
        add('arrow-up',bridgeText('bridge.moveUp','上移'),action('move-up'));
        add('arrow-down',bridgeText('bridge.moveDown','下移'),action('move-down'));
        add('box',labels.wrap,action('wrap-container'));
        add('move',labels.mode,action('geometry-mode'));
        add('arrow-up',labels.sort,action('sort-visual'));
      });
      submenu('align-center',labels.align,add=>{
        add('align-left',labels.start,action('align-left'));
        add('align-center',labels.middle,action('align-center'));
        add('align-right',labels.end,action('align-right'));
      });
      submenu('layers',labels.select,add=>{
        if(parent)add('',labels.parent,action('select-parent'));
        if(target!.querySelector('[data-sky-id]'))add('',labels.inside,action('select-inside'));
        add('',labels.inherit,action('reset-geometry'));
      });
      submenu('expand',labels.size,add=>{
        add('maximize',labels.fit,()=>document.dispatchEvent(new CustomEvent('wb-fit-content',{detail:{id}})));
        add('expand',labels.wide,action('fit-full-width'));
        add('ruler',labels.unit,action('geometry-unit'));
        add('maximize',labels.ratio,action('geometry-ratio'));
      });
      separator();
      item('trash',bridgeText('bridge.delete','删除'),action('delete'));
    }
    document.body.appendChild(ctxMenu);
    send('wb-context-menu', { open: true });
    const bounds=ctxMenu.getBoundingClientRect();
    ctxMenu.style.left=Math.max(4,Math.min(ev.clientX,innerWidth-bounds.width-4))+'px';
    ctxMenu.style.top=Math.max(4,Math.min(ev.clientY,innerHeight-bounds.height-4))+'px';

  });
  document.addEventListener('click', function(ev: MouseEvent){
    if (ctxMenu && !ctxMenu.contains(ev.target as Node)) closeCtxMenu();
  }, true);

  // 选择框与工具条由公共几何控制器统一管理。

  // 直改样式（右键菜单/快捷条/编辑态）。
  var directStyle = document.createElement('style');
  directStyle.textContent = [
    '[data-sky-id].wb-editing{outline:2px solid currentColor !important;outline-offset:2px;cursor:text;}',
    '.wb-ctx-menu{position:fixed;z-index:100090;max-height:calc(100vh - 10px);overflow:auto;min-width:160px;background:var(--wb-surface,#fff);',
    '  border:1px solid var(--wb-divider,#e5e7eb);border-radius:8px;box-shadow:0 8px 24px rgba(0,0,0,.14);',
    '  padding:4px;font-size:13px;color:var(--wb-ink,#1a1d21);}',
    '.wb-ctx-menu button{display:flex;align-items:center;gap:8px;width:100%;text-align:left;padding:6px 10px;',
    '  border:none;background:none;cursor:pointer;border-radius:6px;font-size:13px;color:inherit;}',
    '.wb-ctx-menu button:hover{background:var(--wb-hover,#eceef1);}',
    '.wb-ctx-ico{display:inline-flex;flex:none;width:15px;height:15px;color:var(--wb-muted,#6b7280);}',
    '.wb-ctx-ico svg{width:15px;height:15px;display:block;}',
    '.wb-ctx-sep{height:1px;background:var(--wb-divider,#e5e7eb);margin:4px 0;}',
    '.wb-ctx-sub-wrap{position:relative;}',
    '.wb-ctx-parent::after{content:"›";margin-left:auto;color:var(--wb-muted,#9ca3af);font-size:14px;line-height:1;}',
    '.wb-ctx-sub{position:fixed;max-height:calc(100vh - 8px);overflow:auto;display:none;min-width:170px;background:var(--wb-surface,#fff);',
    '  border:1px solid var(--wb-divider,#e5e7eb);border-radius:8px;box-shadow:0 8px 24px rgba(0,0,0,.14);padding:4px;z-index:100000;}',
    '.wb-ctx-sub-wrap.is-open>.wb-ctx-sub{display:block;}',
    '.wb-ctx-group{display:flex;align-items:center;gap:6px;padding:6px 10px 2px;font-size:11px;color:var(--wb-muted,#6b7280);font-weight:600;}',
    '.wb-ctx-group svg{width:13px;height:13px;flex:none;}',
  ].join('');
  document.head.appendChild(directStyle);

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
  window.addEventListener('message', function (ev: MessageEvent) {
    var d = bridgeMessage(ev);
    if (!d || d.type !== 'wb-patch') return;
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
      var reinit = (window as unknown as { __WB_REINIT_ENHANCE__?: () => void }).__WB_REINIT_ENHANCE__;
      if (typeof reinit === 'function') reinit();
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
    document.querySelectorAll('[class]').forEach(function (element: Element) {
      element.classList.forEach(function (cls) {
        if (cls.indexOf(WB_SKY_PREFIX) === 0) (element as HTMLElement).dataset.skyId = cls.slice(WB_SKY_PREFIX.length);
      });
    });
    const grids=new Map<string,boolean>();
    function readGrids(nodes:ComponentNode[]){
      for (const node of nodes) {
        const grid=gridOf(node);
        if (grid)grids.set(node.id,!!grid.split);
        if(node.children)readGrids(node.children);
      }
    }
    readGrids(editorState.doc?.root||[]);
    const empty = new Set<HTMLElement>();
    (editorState.nodes as BridgeNode[]).forEach(function (node: BridgeNode) {
      const instances=document.querySelectorAll('[data-sky-id="' + node.id + '"]');
      const current=selectedInstance(node.id) || instances[0];
      instances.forEach(function (element) {
        var el = element as HTMLElement;
        el.dataset.wbGrid=String(grids.has(node.id));
        el.dataset.wbSplitParent=String(grids.get(node.id)===true);
        el.dataset.wbContainer=String(node.type==='core.container');
        el.dataset.wbLocked = String(node.locked);
        el.dataset.wbHidden = String(node.hidden);
        el.draggable = !editorState.preview && !node.locked;
        element.classList.toggle('wb-empty-container', node.type === 'core.container' && !element.querySelector('[data-sky-id]') && !element.textContent.trim());
        if (!editorState.preview && !node.locked && el.classList.contains('wb-empty-container') && !el.closest('[data-wb-locked="true"],[data-sky-slot]')) {
          empty.add(el);
          if (!emptyTargets.has(el)) {
            const button = document.createElement('button');
            button.type = 'button';
            button.className = 'wb-empty-placeholder';
            button.textContent = insertBtn.textContent;
            button.setAttribute('data-wb-empty-owner',node.id);
            button.hidden = true;
            emptyTargets.set(el,button);
            document.body.appendChild(button);
            insertObserver?.observe(el);
          }
        }
        var selectedSet = Array.isArray(editorState.selectedIds) && editorState.selectedIds.length
          ? editorState.selectedIds
          : (editorState.selectedId ? [editorState.selectedId] : []);
        element.classList.toggle('wb-selected', element===current && !editorState.preview && selectedSet.indexOf(node.id) >= 0);
        element.classList.toggle('wb-selected-primary', element===current && !editorState.preview && node.id === editorState.selectedId);
      });
    });
    for (const [el,button] of emptyTargets) {
      if (empty.has(el)) continue;
      button.remove();
      if (el !== insertAnchor) insertObserver?.unobserve(el);
      emptyTargets.delete(el);
    }
    syncEditedMenus();
    syncColumnHandles();
    syncFloatingTools();
    if (editorState.preview) { hideSlotBar(); closeCtxMenu(); clearDropMarks(); setHover(null); }
  }
  var stateStyle = document.createElement('style');
  stateStyle.textContent = [
    // 只覆盖正在编辑的同级面板。保留原生复选框与焦点状态，不让兄弟项的悬停盖住选区。
    '.sky-nav-list:has(> [data-wb-edit-panel]) > :not([data-wb-edit-panel]) > .sky-nav-panel{display:none!important;}',
    '[data-wb-edit-panel] > .sky-nav-panel{display:block!important;translate:var(--wb-edit-panel-shift) 0!important;}',
    // 画布内重播动效用的临时类：只在选中 / 局部刷新后挂 2.4s，不写进发布产物。
    '.wb-anim-replay,.wb-anim-replay *{animation-fill-mode:both!important;}',
    'html:not([data-wb-preview]) [data-wb-hidden="true"]{display:block!important;opacity:.35;}',
    // 空容器占位：同样画在外侧；选中时让位给 .wb-selected 的实线轮廓（这条选择器权重更高）。
    'html:not([data-wb-preview]) .wb-empty-container:not(.wb-selected){outline:1px dashed currentColor;outline-offset:2px;}',
    '.wb-empty-placeholder{position:fixed;z-index:99997;height:24px;overflow:clip;white-space:nowrap;border:1px dashed currentColor;border-radius:4px;background:var(--wb-surface,#fff);color:var(--wb-muted,#656565);font:12px system-ui;cursor:pointer;}',
    'html:not([data-wb-preview]) .wb-empty-container::after{content:"+ ' + bridgeText('bridge.insert', '插入组件') + '";position:absolute;inset:0;display:grid;place-items:center;overflow:clip;white-space:nowrap;font:12px system-ui;color:#888;pointer-events:none;}',
    'html:not([data-wb-preview]) :is([data-sky-id],[data-sky-id] :is(button,a,.btn)):focus:not(:focus-visible){outline:none;}',
    '[data-wb-preview] [data-sky-id],[data-wb-preview] [data-sky-slot]{outline:none!important;cursor:revert!important;}',
    '[data-wb-preview] .wb-bridge-insert,[data-wb-preview] .wb-ctx-menu,[data-wb-preview] .wb-slot-bar{display:none!important;}'
  ].join('');
  document.head.appendChild(stateStyle);
  window.addEventListener('message', function (event) {
    var d = bridgeMessage(event);
    if (!d || d.type !== 'wb-editor-state') return;
    var state = d as unknown as BridgeState;
    // 父窗口同步只带主选；主选仍在当前多选集合内则保留多选，否则退回单选。
    if (!Array.isArray(state.selectedIds)) {
      var previousIds = Array.isArray(editorState.selectedIds) ? editorState.selectedIds : [];
      state.selectedIds = state.selectedId && previousIds.indexOf(state.selectedId) >= 0
        ? previousIds.slice()
        : (state.selectedId ? [state.selectedId] : []);
    }
    if (state.preview || state.selectedId !== editorState.selectedId || state.device !== editorState.device ||
        state.docRev !== editorState.docRev) restoreMotion();
    editorState = state;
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
  function scheduleBridgeScrollReport() {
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

  // ===== 画布查询协议：父页不再直接访问本文档 =====
  function queryElement(id: string): HTMLElement | null {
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
  function scrollNodeIntoView(id: string): boolean {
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
  function runCanvasQuery(op: string, args: Record<string, unknown>): unknown {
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
    if (op === 'scroll-to-node') return { scrolled: scrollNodeIntoView(String(args.id || '')) };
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

  window.addEventListener('message', function (ev: MessageEvent) {
    var d = bridgeMessage(ev);
    if (!d) return;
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
    if (d.type === 'wb-catalog-result' && typeof d.reqId === 'number') {
      const complete = catalogReads.get(d.reqId);
      catalogReads.delete(d.reqId);
      complete?.(d.data);
      return;
    }
    if (d.type !== 'wb-query') return;
    var reqId = d.reqId;
    var op = typeof d.op === 'string' ? d.op : '';
    var args = (d.args && typeof d.args === 'object') ? d.args as Record<string, unknown> : {};
    try {
      send('wb-query-result', { reqId: reqId, ok: true, value: runCanvasQuery(op, args) });
    } catch (e) {
      send('wb-query-result', { reqId: reqId, ok: false, error: e instanceof Error ? e.message : String(e) });
    }
  });

  postRaw('wb-bridge-hello');

  // 拖放落点指示：父窗口 bindCanvasDrop 在 dragover 时给目标加类，
  // 这里只负责样式；drop/dragleave 时父窗口负责移除。
})();

// （构建触发占位：校验画布交互放行名单。）
