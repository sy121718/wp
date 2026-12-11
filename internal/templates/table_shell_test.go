package templates

import (
	"os/exec"
	"strings"
	"testing"

	orderdto "go_wp/internal/module/order/dto"
)

func TestTableShellSelectableToggle(t *testing.T) {
	set := newAdminTitleSet(t)

	for _, tc := range []struct {
		name       string
		buttons    map[string]bool
		wantSelect bool
		wantSpan   string
	}{
		{"disabled without delete permission", map[string]bool{}, false, `colspan="3"`},
		{"enabled with delete permission", map[string]bool{"mail.segment_delete": true}, true, `colspan="4"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := adminTitleData(func(_, fb string) string { return fb }, "zh-CN")
			data["Buttons"] = tc.buttons
			data["Segments"] = []map[string]any{}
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

// 模拟 HTMX 交换后动态挂载的 [data-selectable] 列表。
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

func TestListCardOpenOptionalTitle(t *testing.T) {
	// 单列表页面传空 title，不再输出重复的 .card-title。
	for _, tpl := range []struct {
		name string
		data map[string]any
	}{
		{"admin/mail/mail_segments", map[string]any{"Segments": []any{}, "Buttons": map[string]bool{}}},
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
