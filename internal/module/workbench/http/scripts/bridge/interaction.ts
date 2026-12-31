import { gridCount, gridOf, layoutLabels } from "../../../../../../pkg/builder/editor/src/js/editor/grid-layout.js";
import { showGridPreview } from "../../../../../../pkg/builder/editor/src/js/editor/geometry-columns.js";
import { send, bridgeText } from "./channel.js";
import { editorState, eventElement, queryElement, locateNode } from "./nodes.js";
import { activeBarSlot, emptyOwner, slotPayloadOf } from "./tools.js";
import { canvasChrome } from "../../../../../../pkg/builder/editor/src/js/editor/canvas-chrome.js";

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
// 画布内元素可直接拖动重排：与大纲树/组件库共用同一数据键。
// 拖放落点在本桥接内计算（iframe 每次刷新必然重新注入，
// 不依赖父窗口绑定时序），通过 wb-canvas-drop 消息交父窗口执行 AST 变更。
var dropCtx: DropContext | null = null;
export function lockedTarget(el: Element | null): boolean {
  if (!el?.closest('[data-wb-locked="true"]')) return false;
  send('wb-editor-op', { op: 'rejected', cause: 'locked' });
  return true;
}
var dropIndicator = document.createElement('div');
dropIndicator.className = 'wb-drop-indicator';
dropIndicator.setAttribute('aria-hidden', 'true');
canvasChrome(document.body).appendChild(dropIndicator);
function showDropIndicator(target: Element, placement: string): void {
  var rect = target.getBoundingClientRect();
  dropIndicator.style.left = Math.round(rect.left) + 'px';
  dropIndicator.style.width = Math.max(0, Math.round(rect.width)) + 'px';
  dropIndicator.style.top = Math.round((placement === 'before' ? rect.top : rect.bottom) - 1.5) + 'px';
  dropIndicator.style.display = 'block';
}
export function clearDropMarks(){
  showGridPreview();
  dropIndicator.style.display = 'none';
  document.querySelectorAll('.wb-drop-inside').forEach(function(el){
    el.classList.remove('wb-drop-inside');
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
  if (placement === 'inside') target.classList.add('wb-drop-inside');
  else if (placement === 'before' || placement === 'after') showDropIndicator(target, placement);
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
export function clearStaleFocus(keepEl?: Element | null): void {
  if (editorState.preview) return;
  var active = document.activeElement;
  if (!(active instanceof HTMLElement) || active === document.body || active === document.documentElement) return;
  if (active.isContentEditable || active.matches('input,select,textarea')) return;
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
export function enterTextEdit(id: string): void {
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
