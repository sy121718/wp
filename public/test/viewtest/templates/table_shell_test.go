package templates

import (
	maildto "go_wp/internal/module/mail/dto"
	orderdto "go_wp/internal/module/order/dto"
	"go_wp/pkg/view"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

func TestAdminBulkSelectionDelegationAfterDynamicSwap(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("缺少 Node")
	}
	script := `
const fs = require('node:fs'), vm = require('node:vm'), assert = require('node:assert/strict');
class DomNode {}
class DomElement extends DomNode {}
class DomHTMLElement extends DomElement {}
const docListeners = {};
const bodyAttrs = {};
const doc = {
  readyState: 'complete',
  documentElement: { classList: { add() {}, toggle() {}, contains() { return false; } } },
  body: {
    getAttribute(k) { return bodyAttrs[k] || ''; },
    classList: { add() {}, toggle() {} },
    appendChild() {},
  },
  addEventListener(type, fn) { (docListeners[type] ||= []).push(fn); },
  removeEventListener() {},
  getElementById() { return null; },
  querySelector() { return null; },
  querySelectorAll() { return []; },
  cookie: '',
};
const ctx = {
  Node: DomNode,
  Element: DomElement,
  HTMLElement: DomHTMLElement,
  CustomEvent: class CustomEvent { constructor(t, o) { this.type = t; this.detail = o && o.detail; } },
  document: doc,
  window: {
    matchMedia: () => ({ matches: false, addEventListener() {} }),
    addEventListener() {},
    setTimeout,
    clearTimeout,
  },
  setTimeout,
  clearTimeout,
  location: { pathname: '/admin/test', reload() {} },
  localStorage: { getItem() { return null; }, setItem() {} },
};
// 加载 admin.js 时页面上没有任何 [data-check-all]，验证纯事件委托。
vm.runInNewContext(fs.readFileSync('static/js/admin.js', 'utf8'), ctx);
assert.ok((docListeners.change || []).length > 0, 'admin.js 未注册 document change 委托');

// 模拟局部更新后动态挂载的 [data-selectable] 列表。
function makeClassList() {
  const s = new Set();
  return {
    add(c) { s.add(c); },
    remove(c) { s.delete(c); },
    contains(c) { return s.has(c); },
    toggle(c, on) { on ? s.add(c) : s.delete(c); },
  };
}
function makeBox(opts) {
  const row = { hidden: !!opts.hidden, classList: makeClassList() };
  const attrs = { 'data-check-item': '' };
  return Object.assign(Object.create(DomHTMLElement.prototype), {
    checked: false,
    disabled: !!opts.disabled,
    form: null,
    hasAttribute: k => Object.prototype.hasOwnProperty.call(attrs, k),
    getAttribute: k => attrs[k] || null,
    closest: sel => sel === 'tr' ? row : (sel === 'form' ? form : null),
    _row: row,
  });
}
const itemVisible = makeBox({ hidden: false, disabled: false });
const itemHidden = makeBox({ hidden: true, disabled: false });
const itemDisabled = makeBox({ hidden: false, disabled: true });
const checkAll = Object.assign(Object.create(DomHTMLElement.prototype), {
  checked: false,
  indeterminate: false,
  disabled: false,
  form: null,
  hasAttribute: k => k === 'data-check-all',
  getAttribute: () => null,
  closest: sel => sel === 'form' ? form : null,
});
const bar = { hidden: true };
const countEl = {
  textContent: '',
  getAttribute: k => k === 'data-bulk-template' ? '已选 {n} 项' : null,
};
const items = [itemVisible, itemHidden, itemDisabled];
const form = {
  tagName: 'FORM',
  id: 'dyn-form',
  elements: [checkAll, ...items],
  querySelector: sel => sel === '[data-check-all]' ? checkAll : (sel === '[data-bulk-bar]' ? bar : (sel === '[data-bulk-count]' ? countEl : null)),
  querySelectorAll: sel => sel === '[data-check-item]' ? items : [],
};
itemVisible.form = itemHidden.form = itemDisabled.form = checkAll.form = form;

// 1. 触发全选：仅选中可见且未禁用的行
checkAll.checked = true;
for (const fn of docListeners.change) fn({ target: checkAll });
assert.equal(itemVisible.checked, true, '可见可选行应被全选勾中');
assert.equal(itemHidden.checked, false, '隐藏行不应被全选勾中');
assert.equal(itemDisabled.checked, false, '禁用行不应被全选勾中');
assert.equal(bar.hidden, false, '选中后批量条应显示');
assert.equal(countEl.textContent, '已选 1 项', '计数文本应同步更新');
assert.equal(itemVisible._row.classList.contains('is-selected'), true, '选中行应带 is-selected');

// 2. 取消行勾选：批量条重新隐藏
itemVisible.checked = false;
for (const fn of docListeners.change) fn({ target: itemVisible });
assert.equal(bar.hidden, true, '全不选后批量条应隐藏');
assert.equal(checkAll.checked, false, '全选框应取消');
assert.equal(itemVisible._row.classList.contains('is-selected'), false, '取消勾选应移除 is-selected');
`
	if out, err := exec.Command(node, "--eval", script).CombinedOutput(); err != nil {
		t.Fatalf("动态表格事件委托单测失败: %v\n%s", err, out)
	}
}

func TestAdminListPinColumnsAndPersistence(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("缺少 Node")
	}
	script := `
const fs = require('node:fs'), vm = require('node:vm'), assert = require('node:assert/strict');
class DomNode {}
class DomElement extends DomNode {}
class DomHTMLElement extends DomElement {}

function makeClassList(initial = []) {
  const s = new Set(initial);
  return {
    add(...cs) { cs.forEach(c => s.add(c)); },
    remove(...cs) { cs.forEach(c => s.delete(c)); },
    contains(c) { return s.has(c); },
    toggle(c, on) {
      if (on === undefined) { if (s.has(c)) { s.delete(c); return false; } s.add(c); return true; }
      on ? s.add(c) : s.delete(c);
      return !!on;
    },
  };
}

function makeEl(tag, opts = {}) {
  const attrs = Object.assign({}, opts.attrs || {});
  const listeners = {};
  const el = Object.assign(Object.create(DomHTMLElement.prototype), {
    tagName: tag.toUpperCase(),
    className: opts.className || '',
    classList: makeClassList(opts.classes || (opts.className ? opts.className.split(/\s+/).filter(Boolean) : [])),
    children: [],
    parentNode: null,
    style: { setProperty() {}, removeProperty() {} },
    textContent: opts.textContent || '',
    type: opts.type || '',
    checked: !!opts.checked,
    hidden: !!opts.hidden,
    scrollLeft: opts.scrollLeft || 0,
    scrollWidth: opts.scrollWidth || 0,
    clientWidth: opts.clientWidth || 0,
    cells: opts.cells || [],
    rows: opts.rows || [],
    hasAttribute(k) { return Object.prototype.hasOwnProperty.call(attrs, k); },
    getAttribute(k) { return Object.prototype.hasOwnProperty.call(attrs, k) ? String(attrs[k]) : null; },
    setAttribute(k, v) { attrs[k] = String(v); },
    removeAttribute(k) { delete attrs[k]; },
    appendChild(child) {
      child.parentNode = el;
      el.children.push(child);
      return child;
    },
    insertBefore(child, ref) {
      child.parentNode = el;
      const idx = el.children.indexOf(ref);
      if (idx >= 0) el.children.splice(idx, 0, child);
      else el.children.push(child);
      return child;
    },
    remove() {
      if (el.parentNode && el.parentNode.children) {
        const i = el.parentNode.children.indexOf(el);
        if (i >= 0) el.parentNode.children.splice(i, 1);
      }
    },
    addEventListener(type, fn) { (listeners[type] ||= []).push(fn); },
    removeEventListener() {},
    focus() {},
    contains(node) {
      if (node === el) return true;
      for (const c of el.children) { if (c.contains && c.contains(node)) return true; }
      return false;
    },
    dispatchChange() { (listeners.change || []).forEach(fn => fn({ target: el })); },
    querySelectorAll(sel) {
      const out = [];
      function walk(node) {
        for (const c of node.children || []) {
          if (matches(c, sel)) out.push(c);
          walk(c);
        }
      }
      walk(el);
      return out;
    },
    matches(sel) { return matches(el, sel); },
    querySelector(sel) { return el.querySelectorAll(sel)[0] || null; },
    closest(sel) {
      let cur = el;
      while (cur) {
        if (matches(cur, sel)) return cur;
        cur = cur.parentNode;
      }
      return null;
    },
  });
  Object.defineProperty(el, 'isConnected', { get: () => rootDoc.contains(el) });
  return el;
}

function matches(el, sel) {
  if (!el || !el.tagName) return false;
  return sel.split(',').some(part => {
    const s = part.trim();
    if (s === '[data-list-columns-toggle]') return el.hasAttribute('data-list-columns-toggle');
    if (s === '[data-list-view-toggle]') return el.hasAttribute('data-list-view-toggle');
    if (s === '[data-list-refresh]') return el.hasAttribute('data-list-refresh');
    if (s === '[data-list-columns-panel]') return el.hasAttribute('data-list-columns-panel');
    if (s === '[data-col-pin="check"]') return el.getAttribute('data-col-pin') === 'check';
    if (s === '[data-col-pin="actions"]') return el.getAttribute('data-col-pin') === 'actions';
    if (s === 'table.data-table' || s === 'table.data-table:not([data-table-labels-only] *)') return el.tagName === 'TABLE' && el.classList.contains('data-table');
    if (s === 'thead th.col-check') return el.tagName === 'TH' && el.classList.contains('col-check');
    if (s === 'thead th.col-actions') return el.tagName === 'TH' && el.classList.contains('col-actions');
    if (s === '.list-card-tools') return el.classList.contains('list-card-tools');
    if (s === '.list-card') return el.classList.contains('list-card');
    if (s === '.table-wrap') return el.classList.contains('table-wrap');
    return false;
  });
}

function buildTableCard(key, extraTableAttrs = {}) {
  const thCheck = makeEl('th', { classes: ['col-check'] });
  const thTitle = makeEl('th', { textContent: '标题' });
  const thActs = makeEl('th', { classes: ['col-actions'], textContent: '操作' });
  const headRow = { cells: [thCheck, thTitle, thActs] };
  const thead = makeEl('thead');
  thead.appendChild(thCheck); thead.appendChild(thTitle); thead.appendChild(thActs);
  const tbody = makeEl('tbody', { rows: [] });
  const table = makeEl('table', {
    classes: ['data-table'],
    attrs: Object.assign({ 'data-list-key': key }, extraTableAttrs),
  });
  table.tHead = { rows: [headRow] };
  table.tBodies = [tbody];
  table.appendChild(thead); table.appendChild(tbody);
  const wrap = makeEl('div', { classes: ['table-wrap'], scrollLeft: 0, scrollWidth: 1000, clientWidth: 500 });
  wrap.appendChild(table);
  const toggleBtn = makeEl('button', { attrs: { 'data-list-view-toggle': '' } });
  const colsBtn = makeEl('button', { attrs: { 'data-list-columns-toggle': '' } });
  const tools = makeEl('div', { classes: ['list-card-tools'] });
  tools.appendChild(toggleBtn); tools.appendChild(colsBtn);
  const card = makeEl('section', { classes: ['list-card'] });
  card.appendChild(tools); card.appendChild(wrap);
  return { card, wrap, table, tools, colsBtn };
}

const card1 = buildTableCard('articles');
const card2 = buildTableCard('custom', { 'data-pin-check': 'false', 'data-pin-actions': 'false' });
const rootDoc = makeEl('div');
rootDoc.appendChild(card1.card);
rootDoc.appendChild(card2.card);

const store = {};
let reloadCalls = 0;
const docListeners = {};
const bodyAttrs = {
  'data-list-pin-group': '固定列',
  'data-list-pin-check': '悬浮左侧多选',
  'data-list-pin-actions': '悬浮右侧操作',
  'data-list-col-group': '显示列',
  'data-list-filter-label': 'Filter',
  'data-list-close-label': 'Close',
  'data-list-columns-label': 'Columns',
  'data-list-refresh-label': 'Refresh',
};
const bodyEl = makeEl('body', { attrs: bodyAttrs });
const doc = {
  readyState: 'complete',
  documentElement: { classList: makeClassList() },
  body: bodyEl,
  createElement: tag => makeEl(tag),
  addEventListener(type, fn) { (docListeners[type] ||= []).push(fn); },
  removeEventListener() {},
  dispatchEvent() {},
  getElementById() { return null; },
  querySelector: sel => rootDoc.querySelector(sel),
  querySelectorAll: sel => rootDoc.querySelectorAll(sel),
  cookie: '',
};
const ctx = {
  Node: DomNode,
  Element: DomElement,
  HTMLElement: DomHTMLElement,
  CustomEvent: class CustomEvent { constructor(t, o) { this.type = t; this.detail = o && o.detail; } },
  document: doc,
  window: {
    matchMedia: () => ({ matches: false, addEventListener() {} }),
    addEventListener() {},
    getComputedStyle: () => ({}),
    setTimeout, clearTimeout,
  },
  setTimeout, clearTimeout,
  location: { pathname: '/admin/articles', reload() { reloadCalls++; } },
  localStorage: {
    getItem: k => (Object.prototype.hasOwnProperty.call(store, k) ? store[k] : null),
    setItem: (k, v) => { store[k] = String(v); },
  },
};
vm.runInNewContext(fs.readFileSync('../../pkg/view/ui/assets/js/ui/_util.js', 'utf8'), ctx);
vm.runInNewContext(fs.readFileSync('../../pkg/view/ui/assets/js/ui/list-view.js', 'utf8'), ctx);
for (const err of ctx.window.WBUI.scan(doc)) throw err;

// 1. 初始默认状态与 data-pin-*=false 默认值
assert.equal(card1.table.classList.contains('is-pin-check'), true, '默认应开启左侧多选固定');
assert.equal(card1.table.classList.contains('is-unpin-actions'), false, '默认不应取消右侧操作固定');
assert.equal(card1.wrap.classList.contains('is-scroll-right'), true, '未开 scroll-state 时右侧应标出可滚提示');
assert.equal(card1.wrap.classList.contains('is-scroll-left'), false, 'scrollLeft=0 时左侧不应标出可滚提示');

assert.equal(card2.table.classList.contains('is-pin-check'), false, 'data-pin-check=false 时默认不固定左侧多选');
assert.equal(card2.table.classList.contains('is-unpin-actions'), true, 'data-pin-actions=false 时默认不固定右侧操作');

// 2. 点击「字段显示」打开面板并检查固定列选项
for (const fn of docListeners.click) {
  fn({ target: card1.colsBtn, preventDefault() {} });
}
const panel = card1.tools.querySelector('[data-list-columns-panel]');
assert.ok(panel, '点击 [data-list-columns-toggle] 应打开列设置面板');
const pinCheckBox = panel.querySelector('[data-col-pin="check"]');
const pinActsBox = panel.querySelector('[data-col-pin="actions"]');
assert.ok(pinCheckBox && pinCheckBox.checked === true, '应渲染已勾选的悬浮左侧多选');
assert.ok(pinActsBox && pinActsBox.checked === true, '应渲染已勾选的悬浮右侧操作');

// 3. 取消勾选并校验类名与 localStorage 持久化
pinCheckBox.checked = false;
pinCheckBox.dispatchChange();
pinActsBox.checked = false;
pinActsBox.dispatchChange();

assert.equal(card1.table.classList.contains('is-pin-check'), false, '取消勾选后应移除 is-pin-check');
assert.equal(card1.table.classList.contains('is-unpin-actions'), true, '取消勾选后应添加 is-unpin-actions');
const savedRaw = store['admin_list_pins:/admin/articles|articles'];
assert.ok(savedRaw, '应写入 localStorage admin_list_pins');
assert.deepEqual(JSON.parse(savedRaw), { check: false, actions: false });

// 4. 模拟局部更新后重扫新表（同 key），应恢复持久化状态
const card1Next = buildTableCard('articles');
rootDoc.appendChild(card1Next.card);
const originalQuery = card2.table.querySelectorAll;
card2.table.querySelectorAll = () => { throw Error('局部插入不得重新初始化其他表'); };
for (const err of ctx.window.WBUI.scan(card1Next.card)) throw err;
card2.table.querySelectorAll = originalQuery;
assert.equal(card1Next.table.classList.contains('is-pin-check'), false, '重渲染后应保持未固定左侧多选');
assert.equal(card1Next.table.classList.contains('is-unpin-actions'), true, '重渲染后应保持未固定右侧操作');

// 5. body 带 data-list-refresh-label 且点击普通按钮（如语言下拉触发器）时不得误触发刷新；
// 即使误存在 body[data-list-refresh] 也不得触发；只有真实 button[data-list-refresh] 才刷新。
const fakeSelectTrigger = makeEl('button', { classes: ['wbs-trigger'] });
bodyEl.appendChild(fakeSelectTrigger);
for (const fn of docListeners.click) {
  fn({ target: fakeSelectTrigger, preventDefault() {} });
}
assert.equal(reloadCalls, 0, '点击 .wbs-trigger 不得触发 location.reload');

const realRefreshBtn = makeEl('button', { attrs: { 'data-list-refresh': '' } });
bodyEl.appendChild(realRefreshBtn);
for (const fn of docListeners.click) {
  fn({ target: realRefreshBtn, preventDefault() {} });
}
assert.equal(reloadCalls, 1, '点击 button[data-list-refresh] 应触发一次 location.reload');
`
	if out, err := exec.Command(node, "--eval", script).CombinedOutput(); err != nil {
		t.Fatalf("列表固定列与持久化单测失败: %v\n%s", err, out)
	}
}

func TestTableShellSelectableToggle(t *testing.T) {
	set := newAdminTitleSet(t)

	for _, tc := range []struct {
		name       string
		buttons    map[string]bool
		wantSelect bool
		wantSpan   string
	}{
		{"disabled without delete permission", map[string]bool{}, false, `colspan="2"`},
		{"enabled with delete permission", map[string]bool{"mail.segment_delete": true}, true, `colspan="4"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := adminTitleData(func(_, fb string) string { return fb }, "zh-CN")
			data["canAccess"] = func(path string, method ...string) bool {
				return tc.buttons["mail.segment_delete"] && path == "/admin/mail/segment/delete"
			}
			withKeys(data, view.ViewMap(&maildto.SegmentListResp{}))
			out, err := render(t, set, "admin/mail/mail_segments", data)
			if err != nil {
				t.Fatalf("渲染失败: %v", err)
			}
			if !strings.Contains(out, tc.wantSpan) {
				t.Errorf("空态列合并期望 %s，实际输出：%s", tc.wantSpan, out)
			}
			for _, marker := range []string{`data-selectable`, `data-check-all`, `col-check`} {
				has := strings.Contains(out, marker)
				if has != tc.wantSelect {
					t.Errorf("selectable=%v 时 %q 存在性 = %v", tc.wantSelect, marker, has)
				}
			}
		})
	}
}

func TestListCardOpenOptionalTitle(t *testing.T) {
	// 单列表页面传空 title，不再输出重复的 .card-title。
	for _, tpl := range []struct {
		name string
		data map[string]any
	}{
		{"admin/mail/mail_segments", view.ViewMap(&maildto.SegmentListResp{})},
		{"admin/content/articles", map[string]any{
			"Rows": []any{}, "Total": 0, "Empty": true,
			"Projects": []any{map[string]any{"ID": "p1", "Name": "官网"}}, "ProjectID": "p1",
		}},
	} {
		out := renderAdminEmptyProbe(t, tpl.name, tpl.data)
		if strings.Contains(out, `class="card-title"`) {
			t.Errorf("%s 单列表页不应输出重复的 .card-title", tpl.name)
		}
		if !strings.Contains(out, `class="list-card-actions"`) {
			t.Errorf("%s 缺少 list-card-actions", tpl.name)
		}
	}

	// 多区工作台传入 title 时，保留各分区 .card-title。
	out, err := render(t, groupDSet(t), "admin/order/order_completed.html", defectPageData(&orderdto.CompletedWorkbenchView{
		Settlement: &orderdto.SettlementSummary{Currency: "CNY"},
	}), groupDRenderScope())
	if err != nil {
		t.Fatalf("渲染 order_completed 失败: %v", err)
	}
	for _, want := range []string{`<h2 class="card-title">卖了什么货</h2>`, `<h2 class="card-title">已完结订单</h2>`} {
		if !strings.Contains(out, want) {
			t.Errorf("多区页缺少分区标题 %q", want)
		}
	}
}

func TestTableShellPinDefaults(t *testing.T) {
	defHTML := renderShell(t, "admin/partials/table_shell.html",
		`{{import "shell.html"}}{{yield tableOpen(cls="data-table", selectable=true)}}<th>名称</th><th class="col-actions">操作</th>{{yield tableHeadClose()}}{{yield tableClose()}}`)
	if !strings.Contains(defHTML, "data-list-view-table") {
		t.Errorf("公共表格需要标记以便独立扫描表头及移动端标签：%s", defHTML)
	}
	if strings.Contains(defHTML, `data-pin-check`) || strings.Contains(defHTML, `data-pin-actions`) {
		t.Errorf("默认 tableOpen 不应输出多余 data-pin-* 属性，实际：%s", defHTML)
	}

	offHTML := renderShell(t, "admin/partials/table_shell.html",
		`{{import "shell.html"}}{{yield tableOpen(cls="data-table", selectable=true, pinCheck=false, pinActions=false)}}<th>名称</th><th class="col-actions">操作</th>{{yield tableHeadClose()}}{{yield tableClose()}}`)
	for _, want := range []string{`data-pin-check="false"`, `data-pin-actions="false"`} {
		if !strings.Contains(offHTML, want) {
			t.Errorf("禁用固定列时缺少 %s，实际：%s", want, offHTML)
		}
	}
}

func TestAdminLayoutBodyNoActionAttrCollision(t *testing.T) {
	raw, err := os.ReadFile("admin/layout.html")
	if err != nil {
		t.Fatalf("读取 admin/layout.html 失败: %v", err)
	}
	re := regexp.MustCompile(`(?s)<body\b[^>]*>`)
	bodyOpen := re.FindString(string(raw))
	if bodyOpen == "" {
		t.Fatalf("admin/layout.html 中未找到 <body> 开标签")
	}
	for _, forbidden := range []string{
		`data-list-refresh=`,
		`data-list-view-toggle=`,
		`data-list-columns-toggle=`,
		`data-list-filter=`,
		`data-list-close=`,
		`data-list-columns=`,
	} {
		if strings.Contains(bodyOpen, forbidden) {
			t.Errorf("<body> 不得声明与交互动作或旧命名冲突的属性 %s，实际：%s", forbidden, bodyOpen)
		}
	}
	for _, want := range []string{
		`data-list-filter-label=`,
		`data-list-close-label=`,
		`data-list-columns-label=`,
		`data-list-refresh-label=`,
		`data-list-view-toggle-label=`,
	} {
		if !strings.Contains(bodyOpen, want) {
			t.Errorf("<body> 缺少规范化文案属性 %s", want)
		}
	}
}

func TestTableThumbRender(t *testing.T) {
	withSrc := renderShell(t, "admin/partials/table_thumb.html",
		`{{import "shell.html"}}{{yield tableThumb(src="/storage/demo.png", alt="示例主图")}}`)
	for _, want := range []string{
		`data-wb-hover="preview"`,
		`data-wb-hover-placement="auto-x"`,
		`class="wb-hover-trigger list-thumb list-thumb--md"`,
		`<template data-wb-hover-panel>`,
		`<div class="list-thumb-preview">`,
		`/storage/demo.png`,
		`示例主图`,
	} {
		if !strings.Contains(withSrc, want) {
			t.Errorf("tableThumb 有图时缺少 %s，实际：%s", want, withSrc)
		}
	}

	emptySrc := renderShell(t, "admin/partials/table_thumb.html",
		`{{import "shell.html"}}{{yield tableThumb(src="", alt="空图", size="sm")}}`)
	for _, want := range []string{
		`class="list-thumb list-thumb--sm list-thumb--empty"`,
		`aria-hidden="true"`,
	} {
		if !strings.Contains(emptySrc, want) {
			t.Errorf("tableThumb 无图时缺少 %s，实际：%s", want, emptySrc)
		}
	}
	if strings.Contains(emptySrc, `data-wb-hover-panel`) {
		t.Errorf("tableThumb 无图时不应渲染悬浮预览模板，实际：%s", emptySrc)
	}
}
