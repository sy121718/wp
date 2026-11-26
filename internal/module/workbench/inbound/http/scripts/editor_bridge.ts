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
 * 与 Go 侧的契约（两处都必须成立）：
 *   1. 脚本体里用 {{name}} 作为译文的占位符，由 editorBridgeScriptFor 替换；
 *      词条登记在 workbench_page.go 的 editorBridgeTexts。新增占位符忘记登记 →
 *      注入时原样留在产物里（{{...}} 会被浏览器当普通文本，脚本语法仍合法但文案错）。
 *   2. 译文按**单引号 JS 字面量**转义（jsSingleQuoted）—— 词条是运营可改的数据，
 *      一个撇号就能打断整个脚本，而断掉的后果是画布上「点了没反应」。
 */

/** 画布节点事实：由父窗口在每次文档变更后推下来。 */
interface BridgeNode {
    id: string;
    name: string;
    locked: boolean;
    hidden: boolean;
    type: string;
}

/** 桥接内维护的画布状态：节点清单与是否处于预览模式（预览模式下一律不拦截交互）。 */
interface BridgeState {
    nodes: BridgeNode[];
    preview: boolean;
    selectedId?: string;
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

/** 把事件的 target 收窄成可查询的元素。 */
function eventElement(target: EventTarget | null): Element | null {
    return target instanceof Element ? target : null;
}

(function(){


  // 编译器把节点 ID 编入 sky-c-* CSS 类；编辑器桥接层将其还原为选择标记。
  //
  // 前缀长度一律取 WB_SKY_PREFIX.length，不写死数字：这里曾是 slice(5)，
  // 而 'sky-c-' 是 6 个字符 —— 每个节点的 data-sky-id 都多出一个前导 "-"，
  // 于是画布发回父窗口的每一条消息（选中 / 直改文本 / 右键操作 / 拖放重排 /
  // 就地插入）带的都是 findNode 查不到的 id：双击能进入编辑态，失焦后
  // 回写被静默丢弃（文字弹回），点选也毫无反应。
  var editorState: BridgeState = { nodes: [], preview: false };
  var WB_SKY_PREFIX = 'sky-c-';
  // 画布内联图标：iframe 不加载后台的图标库，菜单与快捷条只带这一小份 Lucide 常量。
  // 与 /static/js/icons.js 同源（24×24、stroke 宽度 2），保证两个界面的线条风格一致。
  var ICON_SVG: Record<string, string> = {
    pencil: '<path d="M21.174 6.812a1 1 0 0 0-3.986-3.987L3.842 16.174a2 2 0 0 0-.5.83l-1.321 4.352a.5.5 0 0 0 .623.622l4.353-1.32a2 2 0 0 0 .83-.497z"/><path d="m15 5 4 4"/>',
    copy: '<rect width="14" height="14" x="8" y="8" rx="2" ry="2"/><path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2"/>',
    scissors: '<circle cx="6" cy="6" r="3"/><path d="M8.12 8.12 12 12"/><path d="M20 4 8.12 15.88"/><circle cx="6" cy="18" r="3"/><path d="M14.8 14.8 20 20"/>',
    clipboard: '<path d="M11 14h10"/><path d="M16 4h2a2 2 0 0 1 2 2v1.344"/><path d="m17 18 4-4-4-4"/><path d="M8 4H6a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h12a2 2 0 0 0 1.793-1.113"/><rect x="8" y="2" width="8" height="4" rx="1"/>',
    'arrow-up': '<path d="m5 12 7-7 7 7"/><path d="M12 19V5"/>',
    'arrow-down': '<path d="M12 5v14"/><path d="m19 12-7 7-7-7"/>',
    sparkles: '<path d="M11.017 2.814a1 1 0 0 1 1.966 0l1.051 5.558a2 2 0 0 0 1.594 1.594l5.558 1.051a1 1 0 0 1 0 1.966l-5.558 1.051a2 2 0 0 0-1.594 1.594l-1.051 5.558a1 1 0 0 1-1.966 0l-1.051-5.558a2 2 0 0 0-1.594-1.594l-5.558-1.051a1 1 0 0 1 0-1.966l5.558-1.051a2 2 0 0 0 1.594-1.594z"/><path d="M20 2v4"/><path d="M22 4h-4"/><circle cx="4" cy="20" r="2"/>',
    pointer: '<path d="M14 4.1 12 6"/><path d="m5.1 8-2.9-.8"/><path d="m6 12-1.9 2"/><path d="M7.2 2.2 8 5.1"/><path d="M9.037 9.69a.498.498 0 0 1 .653-.653l11 4.5a.5.5 0 0 1-.074.949l-4.349 1.041a1 1 0 0 0-.74.739l-1.04 4.35a.5.5 0 0 1-.95.074z"/>',
    trash: '<path d="M10 11v6"/><path d="M14 11v6"/><path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6"/><path d="M3 6h18"/><path d="M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/>'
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
  document.querySelectorAll('[id]').forEach(function(el){
    if (!el.getAttribute('data-sky-id')) el.setAttribute('data-sky-id', el.id);
  });
  document.querySelectorAll('[data-sky-id]').forEach(function(el){ el.setAttribute('draggable', 'true'); });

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
  function clearDropMarks(){
    document.querySelectorAll('.wb-drop-before,.wb-drop-after,.wb-drop-inside').forEach(function(el){
      el.classList.remove('wb-drop-before','wb-drop-after','wb-drop-inside');
    });
  }
  document.addEventListener('dragstart', function(ev: DragEvent){
    var el = eventElement(ev.target);
    if (editorState.preview || !el || el.closest('[data-wb-locked="true"]')) { ev.preventDefault(); return; }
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
    if (editorState.preview || !el || el.closest('[data-wb-locked="true"]')) return;
    // 槽位子树不接收落点：往里插组件等于往「站点结构里那份块」插，而这里改的是本页文档。
    if (el.closest('[data-sky-slot]')) { clearDropMarks(); dropCtx = null; return; }
    var target = el.closest('[data-sky-id]');
    clearDropMarks();
    if(!target) return;
    ev.preventDefault();
    var rect = target.getBoundingClientRect();
    var offset = ev.clientY - rect.top;
    var inMiddle = offset > rect.height * .3 && offset < rect.height * .7;
    var placement = inMiddle ? 'inside' : (offset < rect.height / 2 ? 'before' : 'after');
    // 容器判定由父窗口按 AST 进行；桥接按「有子元素且中带」粗略显示内部虚线。
    target.classList.add(placement === 'inside' ? 'wb-drop-inside' : (placement === 'before' ? 'wb-drop-before' : 'wb-drop-after'));
    dropCtx = { targetID: target.getAttribute('data-sky-id'), placement: placement, inMiddle: inMiddle, hasChildren: target.children.length > 0 };
  });
  document.addEventListener('dragleave', function(ev: DragEvent){
    if (!ev.relatedTarget) { clearDropMarks(); dropCtx = null; }
  });
  document.addEventListener('drop', function(ev: DragEvent){
    if (editorState.preview) return;
    ev.preventDefault();
    clearDropMarks();
    if (!ev.dataTransfer) return;
    var componentType = ev.dataTransfer.getData('application/x-wb-component');
    if (componentType) {
      // 组件库拖入：DataTransfer 归父窗口所有，交父窗口 bindCanvasDrop 处理。
      return;
    }
    var nodeID = ev.dataTransfer.getData('application/x-wb-node');
    if (!nodeID) return;
    var ctx: DropContext = dropCtx || { targetID: null, placement: '', inMiddle: false, hasChildren: false };
    dropCtx = null;
    parent.postMessage({
      type: 'wb-canvas-drop',
      nodeID: nodeID,
      targetID: ctx.targetID || '',
      placement: ctx.placement || 'after',
      inMiddle: !!ctx.inMiddle,
      hasChildren: !!ctx.hasChildren
    }, location.origin);
  });

  var style = document.createElement('style');
  style.textContent = [
    '[data-sky-id]:hover{outline:1px solid rgba(24,24,27,.4);outline-offset:-1px;cursor:pointer;}',
    '[data-sky-id].wb-selected{outline:2px solid #18181b;outline-offset:-2px;}',
    '.wb-bridge-insert{',
    '  position:absolute;z-index:99998;left:50%;transform:translateX(-50%);',
    '  padding:4px 12px;font-size:12px;line-height:1.6;white-space:nowrap;',
    '  color:#fff;background:#18181b;border:none;border-radius:999px;cursor:pointer;',
    '  box-shadow:0 2px 10px rgba(24,24,27,.4);',
    '}',
    '.wb-bridge-insert:hover{background:#38383d;}',
    '[data-sky-id].wb-drop-before{box-shadow:0 -3px 0 0 #18181b;}',
    '[data-sky-id].wb-drop-after{box-shadow:0 3px 0 0 #18181b;}',
    '[data-sky-id].wb-drop-inside{outline:2px dashed #18181b;outline-offset:-2px;}',
    // 结构槽位：紫色虚线边界，与普通组件的蓝色区分开 —— 它不是本页的节点。
    '[data-sky-slot].wb-slot{outline:1px dashed rgba(124,58,237,.5);outline-offset:-1px;}',
    '[data-sky-slot].wb-slot:hover{outline:2px dashed #7c3aed;}',
    '[data-sky-slot].wb-selected{outline:2px solid #7c3aed;outline-offset:-2px;}'
  ].join('');
  document.head.appendChild(style);

  document.addEventListener('click', function(ev: MouseEvent){
    if (editorState.preview) return;
    // 槽位优先：点页眉 / 页脚（含它们内部的内容）走的不是「选中本页节点」，
    // 而是「这段 DOM 属于站点结构」——父窗口据此打开槽位面板。
    var clickEl = eventElement(ev.target);
    var slotEl = clickEl ? clickEl.closest('[data-sky-slot]') : null;
    if (slotEl) {
      ev.preventDefault(); ev.stopPropagation();
      parent.postMessage({
        type: 'wb-slot-select',
        slot: slotEl.getAttribute('data-sky-slot') || '',
        ref: slotEl.getAttribute('data-sky-slot-ref') || slotEl.getAttribute('data-sky-ref') || '',
        refKind: slotEl.getAttribute('data-sky-slot-ref-kind') || '',
        id: slotEl.getAttribute('data-sky-id') || ''
      }, location.origin);
      return;
    }
    var target = clickEl ? clickEl.closest('[data-sky-id]') : null;
    if(!target) return;
    ev.preventDefault(); ev.stopPropagation();
    if (target.closest('[data-wb-locked="true"]')) return;
    parent.postMessage({type:'wb-select', id: target.getAttribute('data-sky-id')}, location.origin);
  }, true);

  // 「+ 插入组件」浮标：父窗口在选中变化时发 wb-mark-selected，
  // 此处把浮标定位到选中元素底部中央；点击上报插入意图，
  // 由父窗口根据 AST 判断目标是容器(inside)还是普通元素(after)。
  var insertBtn = document.createElement('button');
  insertBtn.type = 'button';
  insertBtn.className = 'wb-bridge-insert';
  insertBtn.textContent = '+ {{bridge.insert}}';
  insertBtn.style.display = 'none';
  document.body.appendChild(insertBtn);
  insertBtn.addEventListener('click', function(ev: MouseEvent){
    ev.preventDefault(); ev.stopPropagation();
    var id = insertBtn.getAttribute('data-target-id') || '';
    if (id) parent.postMessage({type:'wb-insert-here', id: id}, location.origin);
  });

  window.addEventListener('message', function(ev: MessageEvent){
    if (ev.origin !== location.origin || ev.source !== parent || !ev.data) return;
    if (ev.data.type === 'wb-mark-selected' && !editorState.preview) {
      var prev = document.querySelector('[data-sky-id].wb-selected');
      if (prev) prev.classList.remove('wb-selected');
      var el = ev.data.id ? document.querySelector('[data-sky-id="' + ev.data.id + '"]') : null;
      if (el) {
        el.classList.add('wb-selected');
        var rect = el.getBoundingClientRect();
        // 槽位不挂「+ 插入组件」：它内部的内容属于全局块，不归本页文档。
        if (el.hasAttribute('data-sky-slot')) {
          insertBtn.style.display = 'none';
        } else {
          insertBtn.style.display = 'block';
          insertBtn.setAttribute('data-target-id', ev.data.id);
          insertBtn.style.top = (rect.bottom + window.scrollY + 4) + 'px';
        }
      } else {
        insertBtn.style.display = 'none';
      }
    }
  });

  // ========== 画布直改三件套（对标 Figma/Elementor 就地编辑） ==========

  // 1) 双击就地编辑：文本类组件（heading/text/button/card 等）双击 →
  //    contenteditable 就地编辑 → 失焦/回车回写 AST（wb-edit-text 消息）。
  document.addEventListener('dblclick', function(ev: MouseEvent){
    var dblEl = eventElement(ev.target);
    if (editorState.preview || !dblEl || dblEl.closest('[data-wb-locked="true"]')) return;
    // 槽位（页眉 / 页脚）里的文本不能就地改：改的必须是**全局块**，
    // 否则页内副本会与站点结构那份分叉（就是「两个页眉」那条老路）。
    if (dblEl.closest('[data-sky-slot]')) return;
    var found = dblEl.closest('[data-sky-id]') as HTMLElement | null;
    if(!found) return;
    // 只对文本叶节点直改，容器或复合组件不能被压成一段文字。
    if (!/^(H[1-6]|P|A|BUTTON|BLOCKQUOTE|SPAN)$/.test(found.tagName) || found.querySelector('[data-sky-id]')) return;
    // 收窄后固定为 const：下面的 finish/onBlur/onKey 闭包会再次读它，
    // 闭包内 TS 不会保留 `var` 的收窄结果。
    const target = found;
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
        parent.postMessage({
          type: 'wb-edit-text',
          id: target.getAttribute('data-sky-id'),
          text: target.textContent
        }, location.origin);
      } else {
        target.innerHTML = originalHTML;
        if (originalRange && selection) { try { selection.removeAllRanges(); selection.addRange(originalRange); } catch (_) {} }
      }
    }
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
  function closeCtxMenu(){ if (ctxMenu) { ctxMenu.remove(); ctxMenu = null; } }
  document.addEventListener('contextmenu', function(ev: MouseEvent){
    var ctxEl = eventElement(ev.target);
    if (!ctxEl) return;
    if (editorState.preview || ctxEl.closest('[data-wb-locked="true"]')) return;
    var slotHit = ctxEl.closest('[data-sky-slot]');
    closeCtxMenu();
    if (slotHit) {
      // 槽位没有「复制 / 删除 / 上下移」这类本页操作：它只有「去改那个块」。
      ev.preventDefault(); ev.stopPropagation();
      parent.postMessage({
        type: 'wb-slot-select',
        slot: slotHit.getAttribute('data-sky-slot') || '',
        ref: slotHit.getAttribute('data-sky-slot-ref') || slotHit.getAttribute('data-sky-ref') || '',
        refKind: slotHit.getAttribute('data-sky-slot-ref-kind') || '',
        id: slotHit.getAttribute('data-sky-id') || ''
      }, location.origin);
      return;
    }
    var target = ctxEl.closest('[data-sky-id]');
    if(!target) return; // 画布空白处不拦截（浏览器原生菜单）。
    ev.preventDefault(); ev.stopPropagation();
    var id = target.getAttribute('data-sky-id');
    parent.postMessage({type:'wb-select', id: id}, location.origin);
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
    function send(msg: Record<string, unknown>){ parent.postMessage(msg, location.origin); }
    item('pencil', '{{bridge.editText}}', function(){ // 触发双击编辑。
      var el = document.querySelector('[data-sky-id="' + id + '"]');
      if (el) { var d = new MouseEvent('dblclick', {bubbles:true}); el.dispatchEvent(d); }
    });
    item('copy', '{{bridge.copy}}', function(){ send({type:'wb-ctx', id:id, op:'copy'}); });
    item('scissors', '{{bridge.cut}}', function(){ send({type:'wb-ctx', id:id, op:'cut'}); });
    item('clipboard', '{{bridge.pasteInside}}', function(){ send({type:'wb-ctx', id:id, op:'paste-inside'}); });
    separator();
    item('arrow-up', '{{bridge.moveUp}}', function(){ send({type:'wb-ctx', id:id, op:'move-up'}); });
    item('arrow-down', '{{bridge.moveDown}}', function(){ send({type:'wb-ctx', id:id, op:'move-down'}); });
    separator();
    // 动效快捷子项（效果基本库入口：常用 4 种入场 + 悬浮）。
    var anim = document.createElement('div'); anim.className='wb-ctx-group';
    anim.innerHTML = iconSvg('sparkles');
    anim.appendChild(document.createTextNode('{{bridge.entranceGroup}}'));
    ctxMenu.appendChild(anim);
    (['fade-in-up','zoom-in','slide-in-up','blur-in'] as string[]).forEach(function(eff: string){
      item('', '　' + eff, function(){ send({type:'wb-ctx', id:id, op:'entrance', value:eff}); });
    });
    item('pointer', '{{bridge.hoverLift}}', function(){ send({type:'wb-ctx', id:id, op:'hover', value:'lift'}); });
    separator();
    item('trash', '{{bridge.delete}}', function(){ send({type:'wb-ctx', id:id, op:'delete'}); });
    document.body.appendChild(ctxMenu);
    // 定位（不越界）。
    var x = Math.min(ev.pageX, window.innerWidth - 180);
    var y = Math.min(ev.pageY, window.innerHeight - 320);
    ctxMenu.style.left = x + 'px'; ctxMenu.style.top = y + 'px';
  });
  document.addEventListener('click', function(ev: MouseEvent){
    if (ctxMenu && !ctxMenu.contains(ev.target as Node)) closeCtxMenu();
  }, true);

  // 3) 选中悬浮快捷条（Elementor 式小工具条：编辑/复制/删除）。
  var quickBar = document.createElement('div');
  quickBar.className = 'wb-quick-bar';
  quickBar.style.display = 'none';
  var quickLabel = document.createElement('span');
  quickLabel.className = 'wb-quick-label';
  quickBar.appendChild(quickLabel);
  document.body.appendChild(quickBar);
  function positionQuickBar(el: Element){
    var rect = el.getBoundingClientRect();
    quickBar.style.display = 'flex';
    quickBar.style.left = Math.max(0, Math.min(rect.left, window.innerWidth - quickBar.offsetWidth)) + 'px';
    quickBar.style.top = (Math.max(0, rect.top - 30) + window.scrollY) + 'px';
    quickBar.setAttribute('data-target-id', el.getAttribute('data-sky-id') || '');
    var info = (editorState.nodes as BridgeNode[]).find(function (node: BridgeNode) { return node.id === el.getAttribute('data-sky-id'); });
    quickLabel.textContent = info ? info.name : el.tagName.toLowerCase();
  }
  window.addEventListener('message', function(ev: MessageEvent){
    if (ev.origin !== location.origin || ev.source !== parent || !ev.data) return;
    if (ev.data.type === 'wb-mark-selected' && !editorState.preview) {
      var el = ev.data.id ? document.querySelector('[data-sky-id="' + ev.data.id + '"]') : null;
      // 槽位的快捷条没有意义（没有「复制本页副本 / 删除」这类操作），不显示。
      if (el && !el.hasAttribute('data-sky-slot')) positionQuickBar(el); else quickBar.style.display = 'none';
    }
  });
  ([['pencil','{{bridge.editText}}',function(){ var el=document.querySelector('[data-sky-id="'+quickBar.getAttribute('data-target-id')+'"]'); if(el) el.dispatchEvent(new MouseEvent('dblclick',{bubbles:true})); }],
   ['copy','创建副本',function(){ send2({type:'wb-ctx', id:quickBar.getAttribute('data-target-id'), op:'duplicate'}); }],
   ['trash','{{bridge.delete}}',function(){ send2({type:'wb-ctx', id:quickBar.getAttribute('data-target-id'), op:'delete'}); }]
  ] as Array<[string, string, () => void]>).forEach(function(t: [string, string, () => void]){
    var b = document.createElement('button');
    b.type='button'; b.innerHTML=iconSvg(t[0]); b.title=t[1]; b.setAttribute('aria-label', t[1]);
    b.addEventListener('click', function(e: MouseEvent){ e.stopPropagation(); t[2](); });
    quickBar.appendChild(b);
  });
  function send2(msg: Record<string, unknown>){ parent.postMessage(msg, location.origin); }

  // 直改样式（右键菜单/快捷条/编辑态）。
  var directStyle = document.createElement('style');
  directStyle.textContent = [
    '[data-sky-id].wb-editing{outline:2px solid #3d444f !important;cursor:text;}',
    '[contenteditable]{outline-offset:-2px;}',
    '.wb-ctx-menu{position:absolute;z-index:99999;min-width:160px;background:#fff;',
    '  border:1px solid #e5e7eb;border-radius:8px;box-shadow:0 8px 24px rgba(0,0,0,.14);',
    '  padding:4px;font-size:13px;color:#1a1d21;}',
    '.wb-ctx-menu button{display:flex;align-items:center;gap:8px;width:100%;text-align:left;padding:6px 10px;',
    '  border:none;background:none;cursor:pointer;border-radius:6px;font-size:13px;color:inherit;}',
    '.wb-ctx-menu button:hover{background:#eceef1;}',
    '.wb-ctx-ico{display:inline-flex;flex:none;width:15px;height:15px;color:#6b7280;}',
    '.wb-ctx-ico svg{width:15px;height:15px;display:block;}',
    '.wb-ctx-sep{height:1px;background:#e5e7eb;margin:4px 0;}',
    '.wb-ctx-group{display:flex;align-items:center;gap:6px;padding:6px 10px 2px;font-size:11px;color:#6b7280;font-weight:600;}',
    '.wb-ctx-group svg{width:13px;height:13px;flex:none;}',
    '.wb-quick-bar{position:absolute;z-index:99998;display:none;gap:2px;',
    '  background:#1a1d21;border-radius:6px;padding:3px;box-shadow:0 4px 12px rgba(0,0,0,.25);}',
    '.wb-quick-bar button{display:inline-flex;align-items:center;justify-content:center;',
    '  border:none;background:none;cursor:pointer;padding:5px 7px;border-radius:4px;color:#fff;}',
    '.wb-quick-bar button svg{width:15px;height:15px;display:block;}',
    '.wb-quick-bar button:hover{background:rgba(255,255,255,.15);}'
  ].join('');
  document.head.appendChild(directStyle);

  // 局部刷新（父窗口 wb-patch）：只替换目标节点的 DOM 与整页样式，不重载 iframe。
  window.addEventListener('message', function (ev: MessageEvent) {
    if (ev.origin !== location.origin || !ev.data || ev.data.type !== 'wb-patch') return;
    var el = document.querySelector('[data-sky-id="' + ev.data.id + '"]');
    if (el && ev.data.html) {
      var tmp = document.createElement('div');
      tmp.innerHTML = ev.data.html;
      var fresh = tmp.firstElementChild;
      if (fresh) {
        fresh.setAttribute('data-sky-id', ev.data.id);
        fresh.setAttribute('draggable', 'true');
        if (el.classList.contains('wb-selected')) fresh.classList.add('wb-selected');
        el.replaceWith(fresh);
        applyEditorState();
      }
    }
    if (typeof ev.data.css === 'string') {
      var st = document.getElementById('wb-live-css');
      if (!st) { st = document.createElement('style'); st.id = 'wb-live-css'; document.head.appendChild(st); }
      st.textContent = ev.data.css;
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
    (editorState.nodes as BridgeNode[]).forEach(function (node: BridgeNode) {
      document.querySelectorAll('[data-sky-id="' + node.id + '"]').forEach(function (element) {
        var el = element as HTMLElement;
        el.dataset.wbLocked = String(node.locked);
        el.dataset.wbHidden = String(node.hidden);
        el.draggable = !editorState.preview && !node.locked;
        element.classList.toggle('wb-empty-container', node.type === 'core.container' && !element.querySelector('[data-sky-id]') && !element.textContent.trim());
        element.classList.toggle('wb-selected', !editorState.preview && node.id === editorState.selectedId);
      });
    });
    var selected = editorState.selectedId ? document.querySelector('[data-sky-id="' + editorState.selectedId + '"]') : null;
    if (!editorState.preview && selected && (selected as HTMLElement).dataset.wbLocked !== 'true') positionQuickBar(selected);
    else quickBar.style.display = 'none';
    if (editorState.preview) { insertBtn.style.display = 'none'; closeCtxMenu(); clearDropMarks(); }
  }
  var stateStyle = document.createElement('style');
  stateStyle.textContent = [
    '.wb-quick-label{color:#fff!important;font:500 11px/28px system-ui,sans-serif;padding:0 8px;max-width:180px;overflow:hidden;white-space:nowrap;text-overflow:ellipsis;}',
    '.wb-quick-bar{background:#18181b!important;border-radius:5px!important;gap:0!important;}',
    '.wb-quick-bar button{color:#fff!important;min-width:28px;height:28px;}',
    'html:not([data-wb-preview]) [data-wb-hidden="true"]{display:block!important;opacity:.35;}',
    'html:not([data-wb-preview]) .wb-empty-container{min-height:96px;outline:1px dashed #bbb;outline-offset:-1px;position:relative;}',
    'html:not([data-wb-preview]) .wb-empty-container::after{content:"+ {{bridge.insert}}";position:absolute;inset:0;display:grid;place-items:center;font:12px system-ui;color:#888;pointer-events:none;}',
    '[data-wb-preview] [data-sky-id],[data-wb-preview] [data-sky-slot]{outline:none!important;cursor:revert!important;}',
    '[data-wb-preview] .wb-bridge-insert,[data-wb-preview] .wb-quick-bar,[data-wb-preview] .wb-ctx-menu{display:none!important;}'
  ].join('');
  document.head.appendChild(stateStyle);
  window.addEventListener('message', function (event) {
    if (event.origin !== location.origin || event.source !== parent || !event.data || event.data.type !== 'wb-editor-state') return;
    editorState = event.data;
    applyEditorState();
  });
  window.addEventListener('scroll', function () {
    var selected = document.querySelector('[data-sky-id].wb-selected');
    if (selected && !editorState.preview) positionQuickBar(selected);
  }, { passive: true });
  window.addEventListener('resize', applyEditorState);

  // 拖放落点指示：父窗口 bindCanvasDrop 在 dragover 时给目标加类，
  // 这里只负责样式；drop/dragleave 时父窗口负责移除。
})();
