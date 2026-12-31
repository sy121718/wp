package table

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestTableSemanticMarksAndEscaping(t *testing.T) {
	html := renderWithEditable(t, &Props{
		Headers: []string{"功能", "基础版", "专业版"},
		Rows: [][]string{
			{"自定义域名", "[cross]", "[check]"},
			{"团队协作", "✗", "✓"},
			{"安全备注", "<b>原样转义</b>", "100GB"},
		},
	}, false)

	if strings.Count(html, `class="sky-table-mark is-check"`) != 2 {
		t.Fatalf("应渲染 2 个绿色对勾徽标:\n%s", html)
	}
	if strings.Count(html, `class="sky-table-mark is-cross"`) != 2 {
		t.Fatalf("应渲染 2 个浅灰叉号徽标:\n%s", html)
	}
	if strings.Contains(html, "<b>原样转义</b>") || !strings.Contains(html, "&lt;b&gt;原样转义&lt;/b&gt;") {
		t.Fatalf("普通单元格文本必须保持安全 HTML 转义:\n%s", html)
	}

	off := false
	rawHTML := renderWithEditable(t, &Props{
		Headers:        []string{"功能", "专业版"},
		Rows:           [][]string{{"SSO", "[check]"}},
		SemanticBadges: &off,
	}, false)
	if strings.Contains(rawHTML, "sky-table-mark") || !strings.Contains(rawHTML, "<td>[check]</td>") {
		t.Fatalf("显式关闭 semanticBadges 时应原样输出文本:\n%s", rawHTML)
	}
}

func TestTableFirstColAlignAndHighlightColCSS(t *testing.T) {
	out := styleCSS(t, &Props{
		Headers:        []string{"特性", "免费", "旗舰", "企业"},
		Rows:           [][]string{{"API", "[cross]", "[check]", "✓"}},
		TdAlign:        "center",
		FirstColAlign:  "left",
		HighlightCol:   3,
		HighlightColBg: "#eff6ff",
	})
	mustContain(t, out,
		"text-align: center;",
		".sky-c-t thead th:first-child, .sky-c-t tbody th:first-child, .sky-c-t tbody td:first-child {",
		"text-align: left;",
		".sky-c-t thead th:nth-child(3) {",
		".sky-c-t tbody tr > :nth-child(3) {",
		"background: #eff6ff;",
		".sky-c-t .sky-table-mark.is-check {",
		".sky-c-t .sky-table-mark.is-cross {",
	)

	if err := validateExtra(&Props{FirstColAlign: "justify"}, "n1"); err == nil {
		t.Fatal("非法首列对齐应报错")
	}
	if err := validateExtra(&Props{HighlightCol: -1}, "n1"); err == nil {
		t.Fatal("负数高亮列序号应报错")
	}
	if err := validateExtra(&Props{HighlightCol: maxCols + 1}, "n1"); err == nil {
		t.Fatal("越界高亮列序号应报错")
	}
}

func TestTableModalEditorBehavior(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node 不可用")
	}
	modalPath := filepath.Clean(filepath.Join("..", "..", "editor", "src", "js", "editor", "methods", "controls", "table-modal.ts"))
	if _, err := os.Stat(modalPath); err != nil {
		t.Fatalf("找不到 table-modal.ts: %v", err)
	}

	script := `
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const { stripTypeScriptTypes } = require('node:module');

const rawTS = fs.readFileSync(process.argv[1], 'utf8');
const stripped = stripTypeScriptTypes(
  rawTS
    .replace(/^import\s+type\s+.*;$/gm, '')
    .replace(/^import\s+.*;$/gm, '')
    .replace(/^export\s+/gm, '')
);

class FakeEl {
  constructor(tag) {
    this.tagName = tag.toUpperCase();
    this.id = '';
    this.className = '';
    this.textContent = '';
    this.value = '';
    this.type = '';
    this.placeholder = '';
    this.disabled = false;
    this.maxLength = 0;
    this.scope = '';
    this.style = { cssText: '', display: '', margin: '', minWidth: '' };
    this.attrs = new Map();
    this.children = [];
    this.parentNode = null;
    this.listeners = new Map();
  }
  set textContent(v) {
    this._text = String(v);
    if (v === '') this.children = [];
  }
  get textContent() { return this._text || ''; }
  setAttribute(k, v) { this.attrs.set(k, String(v)); }
  getAttribute(k) { return this.attrs.get(k) ?? null; }
  hasAttribute(k) { return this.attrs.has(k); }
  appendChild(child) {
    child.parentNode = this;
    this.children.push(child);
    return child;
  }
  remove() {
    if (!this.parentNode) return;
    this.parentNode.children = this.parentNode.children.filter(c => c !== this);
    this.parentNode = null;
  }
  addEventListener(type, fn) {
    if (!this.listeners.has(type)) this.listeners.set(type, []);
    this.listeners.get(type).push(fn);
  }
  dispatch(type, extra = {}) {
    const list = this.listeners.get(type) || [];
    for (const fn of list) fn(Object.assign({ target: this }, extra));
  }
  click() { if (!this.disabled) this.dispatch('click'); }
  showModal() { this.setAttribute('open', ''); }
  close() { this.attrs.delete('open'); this.dispatch('close'); }
  findAll(pred, out = []) {
    if (pred(this)) out.push(this);
    for (const c of this.children) c.findAll(pred, out);
    return out;
  }
}

const body = new FakeEl('body');
const doc = {
  body,
  createElement: tag => new FakeEl(tag),
  getElementById: id => body.findAll(el => el.id === id)[0] || null,
};

const commits = [];
let syncCount = 0;
const node = {
  id: 'tbl1',
  type: 'core.table',
  props: {
    caption: '对比表',
    headers: ['功能', '基础版', '旗舰版'],
    rows: [
      ['SSO', '[cross]', '[check]'],
      ['存储', '10GB', '1TB'],
    ],
  },
};
const editorDoc = { root: [node] };
const panel = new FakeEl('div');
const self = {
  doc: editorDoc,
  findNode: id => editorDoc.root.find(n => n.id === id) || null,
  syncInspector() { syncCount++; },
};

const sandbox = vm.createContext({
  document: doc,
  clone: v => structuredClone(v),
  commit: (c, path, value) => {
    commits.push({ path, value: structuredClone(value) });
    c.node.props = structuredClone(value);
  },
  wbText: (_key, fallback) => fallback,
  wbFormat: (tpl, args) => String(tpl).replace(/\{(\w+)\}/g, (m, k) => Object.prototype.hasOwnProperty.call(args, k) ? String(args[k]) : m),
  console,
});
vm.runInContext(stripped + '\nglobalThis.openTableModalEditor = openTableModalEditor;\nglobalThis.mountTableModalTrigger = mountTableModalTrigger;', sandbox);

const trigger = sandbox.mountTableModalTrigger({ panel, node, self });
assert.equal(trigger.textContent, '在宽屏弹窗中编辑表格');
trigger.click();

const modal = doc.getElementById('wb-table-modal');
assert.ok(modal, '应挂载模态框');
assert.equal(modal.className, 'wb-modal wb-table-modal');
assert.equal(modal.style.cssText, '');
const css = fs.readFileSync(process.argv[2], 'utf8');
assert.match(css, /\.wb-modal\.wb-table-modal\s*\{[^}]*\bwidth:\s*min\(92vw,\s*1080px\)/);

// 1. 将第 3 列左移到第 2 列（交换基础版与旗舰版）
const moveLeft3 = modal.findAll(el => el.getAttribute('aria-label') === '左移第3列')[0];
assert.ok(moveLeft3);
moveLeft3.click();

// 2. 添加一行并填写内容
const addRowBtn = modal.findAll(el => el.textContent === '+ 添加行')[0];
addRowBtn.click();
const newCell = modal.findAll(el => el.getAttribute('aria-label') === '第3行第2列')[0];
newCell.value = '✓';
newCell.dispatch('input');

// 3. 添加一列并删除第 4 列验证增删闭环
const addColBtn = modal.findAll(el => el.textContent === '+ 添加列')[0];
addColBtn.click();
assert.ok(modal.findAll(el => el.getAttribute('aria-label') === '第4列表头')[0]);
const delCol4 = modal.findAll(el => el.getAttribute('aria-label') === '删除第4列')[0];
delCol4.click();

// 4. 空表头拦截校验
const header1 = modal.findAll(el => el.getAttribute('aria-label') === '第1列表头')[0];
header1.value = '   ';
header1.dispatch('input');
const saveBtn = modal.findAll(el => el.textContent === '保存修改')[0];
saveBtn.click();
assert.equal(commits.length, 0, '空表头不得提交');
header1.value = '核心功能';
header1.dispatch('input');

// 5. 合法保存提交并关闭弹窗
saveBtn.click();
assert.equal(commits.length, 1);
assert.equal(commits[0].path, 'props');
assert.equal(commits[0].value.caption, '对比表');
assert.deepEqual(commits[0].value.headers, ['核心功能', '旗舰版', '基础版']);
assert.deepEqual(commits[0].value.rows, [
  ['SSO', '[check]', '[cross]'],
  ['存储', '1TB', '10GB'],
  ['', '✓', ''],
]);
assert.equal(syncCount, 1);
assert.equal(doc.getElementById('wb-table-modal'), null);
`
	cssPath := filepath.Join("..", "..", "editor", "assets", "css", "editor.css")
	cmd := exec.Command("node", "-e", script, modalPath, cssPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("table-modal.ts 行为测试失败: %v\n%s", err, string(out))
	}
}
