import { bridgeText, send } from "./channel.js";
import { editorState, eventElement, locateNode } from "./nodes.js";
import { activeBarSlot, emptyOwner } from "./tools.js";
import { lockedTarget, enterTextEdit } from "./interaction.js";
import { canvasChrome } from "../../../../../../pkg/builder/editor/src/js/editor/canvas-chrome.js";
import { gridPicker, gridChoice, gridOf, layoutLabels } from "../../../../../../pkg/builder/editor/src/js/editor/grid-layout.js";
import { showGridPreview } from "../../../../../../pkg/builder/editor/src/js/editor/geometry-columns.js";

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
// 2) 画布右键菜单：编辑/复制/粘贴到内部/删除/上移/下移/隐藏 + 动效快捷项。
var ctxMenu: HTMLElement | null = null;
export function closeCtxMenu(){ if (ctxMenu) { ctxMenu.remove(); ctxMenu = null; send('wb-context-menu', { open: false }); showGridPreview(); } }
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
  canvasChrome(document.body).appendChild(ctxMenu);
  send('wb-context-menu', { open: true });
  const bounds=ctxMenu.getBoundingClientRect();
  ctxMenu.style.left=Math.max(4,Math.min(ev.clientX,innerWidth-bounds.width-4))+'px';
  ctxMenu.style.top=Math.max(4,Math.min(ev.clientY,innerHeight-bounds.height-4))+'px';

});
document.addEventListener('click', function(ev: MouseEvent){
  if (ctxMenu && !ctxMenu.contains(ev.target as Node)) closeCtxMenu();
}, true);
