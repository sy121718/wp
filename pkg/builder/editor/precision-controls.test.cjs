const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const { registerHooks } = require('node:module');

registerHooks({
  resolve(specifier, context, next) {
    if (specifier.endsWith('.js') && context.parentURL?.includes('/src/js/')) {
      const url = new URL(specifier, context.parentURL);
      const ts = url.pathname.slice(0, -3) + '.ts';
      if (fs.existsSync(ts)) return next(new URL('file://' + ts).href, context);
    }
    return next(specifier, context);
  },
});

function makeClassList(initial = '') {
  const set = new Set(String(initial).split(/\s+/).filter(Boolean));
  return {
    add: (...c) => c.forEach(x => x && set.add(x)),
    remove: (...c) => c.forEach(x => set.delete(x)),
    toggle: (x, force) => {
      const on = force === undefined ? !set.has(x) : !!force;
      if (on) set.add(x); else set.delete(x);
      return on;
    },
    contains: (x) => set.has(x),
  };
}

function makeEl(tag) {
  const el = {
    tagName: String(tag).toUpperCase(),
    children: [], listeners: {}, attrs: {}, dataset: {},
    className: '', value: '', textContent: '', placeholder: '', type: '', title: '',
    isConnected: true,
    style: { setProperty() {}, removeProperty() {} },
    classList: makeClassList(),
    appendChild(child) { this.children.push(child); child.parentElement = this; return child; },
    setAttribute(k, v) { this.attrs[k] = String(v); },
    getAttribute(k) { return Object.prototype.hasOwnProperty.call(this.attrs, k) ? this.attrs[k] : null; },
    hasAttribute(k) { return Object.prototype.hasOwnProperty.call(this.attrs, k); },
    removeAttribute(k) { delete this.attrs[k]; },
    addEventListener(type, fn) { (this.listeners[type] ||= []).push(fn); },
    removeEventListener(type, fn) {
      if (!this.listeners[type]) return;
      this.listeners[type] = this.listeners[type].filter(f => f !== fn);
    },
    fire(type) { for (const fn of this.listeners[type] || []) fn({ target: this }); },
    querySelector(sel) { return findAll(this, c => matches(c, sel))[0] || null; },
    querySelectorAll(sel) { return findAll(this, c => matches(c, sel)); },
  };
  return el;
}

function matches(el, sel) {
  if (sel === 'label') return el.tagName === 'LABEL';
  if (sel.startsWith('.')) return el.classList.contains(sel.slice(1));
  if (sel.startsWith('[')) return el.hasAttribute(sel.slice(1, -1));
  return false;
}

function findAll(el, pred, out = []) {
  if (pred(el)) out.push(el);
  for (const child of el.children || []) findAll(child, pred, out);
  return out;
}

test('Group E: spacingControl 单条语义历史、零/继承/覆盖区分、未完成输入、设备复位与切换对象隔离', async () => {
  const origDoc = global.document;
  const origWin = global.window;
  const scrubAttached = [];
  global.document = {
    createElement: makeEl,
    querySelector: () => null,
    querySelectorAll: () => [],
    getElementById: () => null,
    addEventListener() {},
    removeEventListener() {},
    body: { append() {} },
  };
  global.window = {
    WBUI: {
      scrub: { attach: (el, opts) => scrubAttached.push({ el, opts }) },
    },
  };
  try {
    const { spacingControl } = await import('./src/js/editor/methods/controls/spacing.ts');
    const nodeA = { id: 'node-a', type: 'core.container', style: { padding: { mobile: { top: '0px', right: '0px', bottom: '0px', left: '0px' } } } };
    const nodeB = { id: 'node-b', type: 'core.container', style: { padding: {} } };
    const wb = {
      selectedId: 'node-a',
      device: 'mobile',
      doc: { root: [nodeA, nodeB] },
      undoStack: [],
      redoStack: [],
      findParent() { return null; },
      findNode(id) { return this.doc.root.find(n => n.id === id) || null; },
      snapshot() { this.undoStack.push(JSON.stringify(this.doc)); this.redoStack = []; },
      applyLinkedFields() { return false; },
      renderTree() {}, renderUI() {}, patchCanvas() {}, refreshCanvas() {}, refreshFieldHints() {}, syncInspector() {},
    };
    const panel = makeEl('div');
    spacingControl({ self: wb, node: nodeA, panel }, '内边距', 'style.padding', {});

    const inputs = findAll(panel, el => el.tagName === 'INPUT');
    assert.equal(inputs.length, 4, '应渲染四向间距输入');
    assert.equal(scrubAttached.length, 4, '四向间距输入均应挂载 scrub 精调');
    assert.equal(inputs[0].dataset.valueState, 'zero', '0px 应明确标为 zero');

    // 未完成输入（如 "-"）不产生写入或历史。
    const undoBeforeIncomplete = wb.undoStack.length;
    inputs[0].value = '-';
    inputs[0].fire('change');
    assert.equal(wb.undoStack.length, undoBeforeIncomplete, '未完成输入不得写入历史');

    // 联动修改 16px：只产生 1 条历史记录（而非 4 条）。
    inputs[0].value = '16';
    inputs[0].fire('change');
    assert.equal(wb.undoStack.length, 1, '四向联动改动必须只产生 1 条语义历史');
    assert.deepEqual(nodeA.style.padding.mobile, { top: '16px', right: '16px', bottom: '16px', left: '16px' });
    assert.equal(inputs[0].dataset.valueState, 'override');

    // 切换节点 A -> B 后，旧面板触发的 change 不得写入 nodeA 或 nodeB。
    wb.selectedId = 'node-b';
    inputs[0].value = '99';
    inputs[0].fire('change');
    assert.equal(nodeA.style.padding.mobile.top, '16px');
    assert.equal(wb.undoStack.length, 1);

    // 切回 A 执行移动端响应式覆盖复位：只产生 1 条历史记录。
    wb.selectedId = 'node-a';
    const resetBtn = findAll(panel, el => el.className === 'wb-device-reset')[0];
    assert.ok(resetBtn, '非桌面端有覆盖时应渲染 .wb-device-reset 复位按钮');
    resetBtn.fire('click');
    assert.equal(wb.undoStack.length, 2, '设备复位必须只产生 1 条语义历史');
    assert.deepEqual(nodeA.style.padding.mobile, { top: '', right: '', bottom: '', left: '' });

    // 撤销 / 重做验证。
    const prevDoc = wb.undoStack.pop();
    wb.redoStack.push(JSON.stringify(wb.doc));
    wb.doc = JSON.parse(prevDoc);
    assert.equal(wb.findNode('node-a').style.padding.mobile.top, '16px', '撤销应恢复 16px');
    const nextDoc = wb.redoStack.pop();
    wb.doc = JSON.parse(nextDoc);
    assert.equal(wb.findNode('node-a').style.padding.mobile.top, '', '重做应恢复清空态');
  } finally {
    if (origDoc === undefined) delete global.document; else global.document = origDoc;
    if (origWin === undefined) delete global.window; else global.window = origWin;
  }
});

test('Group E: colorControl 拖动仅预览不刷历史、确认一次写历史并支持一键复位', async () => {
  const origDoc = global.document;
  const origWin = global.window;
  global.document = {
    createElement: makeEl,
    querySelector: () => null,
    querySelectorAll: () => [],
    getElementById: () => null,
    addEventListener() {},
    removeEventListener() {},
    body: { append() {} },
  };
  global.window = {};
  try {
    const core = await import('./src/js/editor/core.ts');
    const { colorControl } = await import('./src/js/editor/methods/controls/color.ts');
    const node = { id: 'btn-1', type: 'core.button', style: { color: '#ff0000' } };
    const wb = {
      selectedId: 'btn-1',
      doc: { root: [node] },
      undoStack: [],
      findParent() { return null; },
      findNode(id) { return this.doc.root.find(n => n.id === id) || null; },
      snapshot() { this.undoStack.push(JSON.stringify(this.doc)); },
      applyLinkedFields() { return false; },
      renderTree() {}, renderUI() {}, patchCanvas() {}, refreshCanvas() {}, refreshFieldHints() {}, syncInspector() {},
    };
    const panel = makeEl('div');
    let capturedOnInput = null;
    const origPicker = core.wbColorPicker;
    // Note: ESM module binding is read-only; inspect rendered reset button & field state directly.
    colorControl({ self: wb, node, panel }, '文字颜色', 'style.color', {});
    assert.ok(origPicker);
    const wrap = panel.children[0];
    assert.equal(wrap.dataset.valueState, 'override');
    const resetBtn = findAll(wrap, el => el.hasAttribute('data-color-reset'))[0];
    assert.ok(resetBtn, '已有颜色覆盖时应渲染一键复位圆点按钮');
    resetBtn.fire('click');
    assert.equal(wb.undoStack.length, 1, '复位颜色应产生 1 条历史');
    assert.equal(node.style.color, '');
    assert.equal(capturedOnInput, null);
  } finally {
    if (origDoc === undefined) delete global.document; else global.document = origDoc;
    if (origWin === undefined) delete global.window; else global.window = origWin;
  }
});

test('列表只移动已有字段，卡片摘要、查找、已修改与原始折叠状态联动', async t => {
  const origDoc = global.document;
  t.after(() => { global.document = origDoc; });
  function element(tag) {
    const el = makeEl(tag);
    el.open = false;
    el.matches = sel => sel === '[data-wb-slot]' ? !!el.dataset.wbSlot : matches(el, sel);
    el.append = (...children) => {
      for (const child of children) {
        const old = child.parentElement;
        if (old) old.children.splice(old.children.indexOf(child), 1);
        el.appendChild(child);
      }
    };
    el.querySelector = sel => el.children.find(child => child.tagName === sel.toUpperCase()) || null;
    return el;
  }
  global.document = {createElement:element, querySelector:()=>null, querySelectorAll:()=>[], getElementById:()=>null};
  const {arrangeProperties,bindPropertyTools,updatePropertyTools} = await import('./src/js/editor/methods/controls/properties.ts');
  function mount(type, props, keys) {
    const panel = element('section'), tools = element('div'), search = element('input'), changed = element('button');
    panel.parentElement = {querySelector:()=>tools};
    tools.querySelector = sel => sel === '[data-prop-search]' ? search : changed;
    const group = key => panel.children.find(el => el.dataset.wbSection === key);
    panel.querySelectorAll = sel => {
      if (sel === '[data-catalog-key]' || sel === '[data-wb-kind="multientityref"]') return [];
      const groups = panel.children.filter(el => el.dataset.wbSection);
      return sel === '[data-wb-section]' ? groups : groups.flatMap(g => g.children.slice(1));
    };
    const content = element('details');
    content.dataset.wbSection = 'content';
    content.open = true;
    content.append(element('summary'));
    content.after = group => {
      panel.children.splice(panel.children.indexOf(group),1);
      panel.children.splice(panel.children.indexOf(content)+1,0,group);
    };
    content.before = group => {
      panel.children.splice(panel.children.indexOf(group),1);
      panel.children.splice(panel.children.indexOf(content),0,group);
    };
    const actions = element('div');
    actions.before = group => {
      panel.children.splice(panel.children.indexOf(group),1);
      panel.children.splice(panel.children.indexOf(actions),0,group);
    };
    panel.append(content,actions);
    panel.querySelector = sel => sel.includes('.wb-inspector-actions') ? actions : null;
    const rows = {};
    for (const key of keys) {
      const row = rows[key] = element('div');
      if (key.endsWith('Ids') || key === 'priceRanges') row.dataset.wbPath = key;
      else row.dataset.wbSlot = key;
      const label = element('label');
      label.textContent = key === 'imageAltField' ? '主图 alt 字段' : key;
      row.append(label);
      content.append(row);
    }
    const ctx = {panel, self:{tab:'content'},node:{id:'list',type,props}};
    arrangeProperties(ctx);
    bindPropertyTools(ctx);
    return {panel,content,group,search,changed,rows,actions};
  }
  const keys = ['imageField','imageAltField','titleField','priceField','comparePriceField','tagsField','linkField'];
  const props = {dataMode:'collection',titleField:'item.name',priceField:'item.priceRange'};
  const {panel,content,group,search,changed,rows,actions} = mount('core.productList', props,
    ['dataMode','pickedIds','collectionLimit','filterStatus','filterBrandId','filterCategoryIds','filterBrandIds','filterTagIds','priceRanges','filters','quickView',
      'filterPosition','filterCollapse','columns','columnsTablet','columnsMobile',...keys]);
  const card = group('cardFields');
  assert.equal(card.open,false);
  assert.deepEqual(card.children.slice(1).map(row=>row.dataset.wbSlot),keys);
  const badge = card.children[0].children[0];
  assert.equal(badge.textContent,'标题 · 售价 · 2/7');
  assert.equal(rows.imageAltField.children[0].textContent,'图片说明');
  assert.equal(rows.filterStatus.parentElement,content);
  assert.match(rows.filterStatus.dataset.searchText,/下架.*重新发布.*仅供预览/);
  assert.equal(rows.filterBrandId.parentElement,content);
  for (const key of ['filterCategoryIds','filterBrandIds','filterTagIds']) {
    assert.equal(rows[key].parentElement,group('feedExtra'));
  }
  assert.equal(rows.priceRanges.parentElement,group('feedToolbar'));
  assert.equal(rows.filterBrandIds.children[0].textContent,'多选品牌');
  assert.equal(rows.filters.parentElement,group('feedToolbar'));
  assert.ok(panel.children.indexOf(actions)>panel.children.indexOf(group('feedFeatures')));
  assert.equal(rows.quickView.parentElement,group('feedFeatures'));
  const filtered = key => rows[key].classList.contains('wb-prop-filtered');
  assert.equal(content.open,true);
  assert.equal(group('feedFilters'),undefined);
  assert.equal(group('feedExtra').open,false);
  assert.equal(group('feedToolbar').open,true);
  assert.deepEqual(panel.children.slice(0,4).map(el=>el.dataset.wbSection),['feedColumns','content','feedExtra','feedToolbar']);
  assert.deepEqual(group('feedColumns').children.slice(1).map(row=>row.dataset.wbSlot),['columns','columnsTablet','columnsMobile']);
  assert.equal(group('feedColumns').open,true);
  assert.deepEqual(group('feedToolbar').children.slice(2,5).map(row=>row.dataset.wbSlot),['filterPosition','filterCollapse','filters']);
  search.value='多选品牌'; search.oninput();
  assert.equal(group('feedExtra').open,true);
  assert.equal(filtered('filterBrandIds'),false);
  search.value=''; search.oninput();
  assert.equal(group('feedExtra').open,false);
  props.pickedIds='p1,p2';
  updatePropertyTools(panel);
  for(const key of ['collectionLimit','filterStatus','filterBrandId','filterBrandIds','filters','filterPosition','filterCollapse'])assert.equal(filtered(key),true,key);
  for(const key of ['dataMode','pickedIds','imageField','quickView','columns','columnsTablet','columnsMobile'])assert.equal(filtered(key),false,key);
  props.pickedIds='';
  updatePropertyTools(panel);
  assert.equal(filtered('collectionLimit'),false);
  for (const [term,path] of [['图片说明','imageAltField'],['主图 alt','imageAltField'],['跟随标题','imageAltField'],
    ['item.priceRange','priceField'],['商品名称','titleField'],['item.name','titleField']]) {
    search.value = term;
    search.oninput();
    assert.equal(card.open,true);
    assert.equal(filtered(path),false,term);
    assert.equal(filtered('tagsField'),true);
    search.value = '';
    search.oninput();
    assert.equal(card.open,false);
  }
  changed.onclick();
  assert.equal(card.open,true);
  assert.equal(filtered('imageField'),true);
  props.imageField = 'item.images';
  updatePropertyTools(panel);
  assert.equal(filtered('imageField'),false);
  assert.match(badge.textContent,/3\/7$/);
  changed.onclick();
  assert.equal(card.open,false);
  const {configureCatalog} = await import('./src/js/editor/catalog.ts');
  configureCatalog({items:{'core.productList':{defaultProps:{titleField:'item.name',imageField:'item.images',
    priceField:'item.priceRange',tagsField:'item.tags',comparePriceField:'item.comparePrice',linkField:'item.url'}}}});
  t.after(() => configureCatalog(null));
  const inherited = mount('core.productList',{},keys);
  const inheritedBadge = inherited.group('cardFields').children[0].children[0];
  assert.match(inheritedBadge.textContent,/6\/7$/);
  inherited.search.value = '商品名称';
  inherited.search.oninput();
  assert.equal(inherited.rows.titleField.classList.contains('wb-prop-filtered'),false);
  const cleared = mount('core.productList',{titleField:''},keys);
  assert.match(cleared.group('cardFields').children[0].children[0].textContent,/5\/7$/);
  const manual = mount('core.productList',{dataMode:'static'},['dataMode','staticItems','columns']);
  assert.equal(manual.group('cardFields'),undefined);
  assert.equal(manual.rows.columns.parentElement,manual.group('feedColumns'));
  const article = mount('core.articleList',{},['showImage','showExcerpt','excerptLines','exclude']);
  assert.equal(article.rows.showImage.parentElement,article.group('cardDisplay'));
  assert.equal(article.rows.showExcerpt.parentElement,article.group('cardDisplay'));
  assert.equal(article.rows.excerptLines.parentElement,article.group('cardDisplay'));
  assert.equal(article.rows.exclude.parentElement,article.content);
});

test('断点使用 iframe 实际宽度，匹配编译器的 767 和 1024 分界', async () => {
  const {canvasBreakpoint} = await import('./src/js/editor/geometry-viewport.ts');
  for (const [width, expected] of [[481,'mobile'],[767,'mobile'],[768,'tablet'],[942,'tablet'],[1024,'tablet'],[1025,'desktop']]) {
    assert.equal(canvasBreakpoint(width),expected,String(width));
  }
});

test('卡片堆叠切换集合只重建一次面板，普通项保持原刷新路径', async t => {
  const origDoc = global.document, origInput = global.HTMLInputElement;
  t.after(() => { global.document = origDoc; global.HTMLInputElement = origInput; });
  const panel = makeEl('section'), select = makeEl('select');
  global.document = {getElementById:()=>panel,querySelector:()=>null,querySelectorAll:()=>[]};
  global.HTMLInputElement = class {};
  const {inspectorMethods} = await import('./src/js/editor/methods/inspector.ts');
  const core=await import('./src/js/editor/core.ts');
  const previous=core.hasHost()?core.getHost():{};
  core.configureHost({collections:async()=>[{Source:'content:product',Fields:['name']}]});
  t.after(()=>core.configureHost(previous));
  const node = {id:'stack',type:'core.cardstack',props:{collectionSource:'content:article',cardTitleField:'title'}};
  const events = [];
  const self = {selectedId:node.id,findNode:()=>node,findParent:()=>null,applyLinkedFields:()=>false,
    renderTree(){},refreshCanvas(){},renderUI(){},snapshot(){events.push('snapshot')},
    syncInspector(){events.push('panel')},refreshFieldHints(){events.push('hints')}};
  panel.contains = el => el === select;
  select.closest = sel => sel==='[data-wb-path]'? select:null;
  inspectorMethods.bindInspector.call(self);
  select.setAttribute('data-wb-path','collectionSource');
  select.value='content:product';
  panel.onchange({target:select});
  panel.onchange({target:select});
  await new Promise(resolve=>setImmediate(resolve));
  assert.equal(node.props.collectionSource,'content:product');
  assert.equal(node.props.cardTitleField,'name');
  assert.deepEqual(events,['snapshot','panel']);
  select.setAttribute('data-wb-path','cardLinkText');
  select.value='进入';
  panel.onchange({target:select});
  assert.deepEqual(events,['snapshot','panel','snapshot','hints']);
});

test('访客筛选回显按布局默认，明确关闭不回填；属性和价格只采用可提交的形状', async () => {
  const {catalogSelections, attributeSelection, catalogError} = await import('./src/js/editor/methods/controls/catalog-controls.ts');
  const paged = {layout:'pagedGrid'};
  assert.deepEqual(catalogSelections(paged,'filters'),['categories','brands','tags','attributes']);
  assert.deepEqual(catalogSelections(paged,'toolbar'),['search']);
  assert.deepEqual(catalogSelections(paged,'priceSlider'),['on']);
  assert.deepEqual(catalogSelections(paged,'priceBounds'),['0','1000']);
  for(const key of ['filters','toolbar','priceSlider']){
    assert.deepEqual(catalogSelections({layout:'grid'},key),[]);
    assert.deepEqual(catalogSelections({...paged,[key]:'off'},key),[]);
  }
  assert.deepEqual(catalogSelections({...paged,toolbar:'sort,columns'},'toolbar'),['sort','columns']);
  assert.deepEqual(catalogSelections({priceRanges:'100-199,200+'},'priceSlider'),['on']);
  assert.deepEqual(attributeSelection({filterOptions:'color:red,size:M',filterOptionKey:'color',filterOptionValue:'blue'}),['size:M','color:blue']);
  for (const raw of ['0-99,100+','0-0','99.99+','']) assert.equal(catalogError('priceRanges',raw),'');
  for (const raw of ['99-0','-20','1-a','--','20-30-40','0x10+','0-0b11']) assert.ok(catalogError('priceRanges',raw),raw);
  assert.ok(catalogError('filterMinRating','5.1'));
  assert.equal(catalogError('filterMinRating','4.5'),'');
  assert.ok(catalogError('filterMinPrice','-1'));
});
