package editor_test

import (
	"bytes"
	"context"
	"fmt"
	viewjet "go_wp/pkg/view/jet"

	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/evanw/esbuild/pkg/api"
	jet "go_wp/pkg/view/engine"

	"go_wp/pkg/builder/editor"
	json "go_wp/pkg/jsonx"
)

func renderInspectorFragment(t *testing.T, nodeID string, sections []editor.InspectorSection) string {
	t.Helper()
	mem := jet.NewInMemLoader()
	for _, key := range []string{"fragments/inspector_panel.html", "fragments/inspector_options.html", "fragments/repeater_panel.html"} {
		raw, err := editor.TemplateFile(key)
		if err != nil {
			t.Fatalf("读取检查器模板失败: %v", err)
		}
		mem.Set(key, string(raw))
	}
	set := jet.NewSet(mem, viewjet.WithAdminSugar())
	tpl, err := set.GetTemplate("fragments/inspector_panel.html")
	if err != nil {
		t.Fatalf("编译检查器模板失败: %v", err)
	}
	data := map[string]any{
		"NodeID":   nodeID,
		"Sections": sections,
		"t": func(_ string, fallback string) string {
			return fallback
		},
	}
	var buf bytes.Buffer
	vars := jet.VarMap{}
	vars.Set("t", func(_ string, fallback string, args ...any) string {
		for _, arg := range args {
			params, ok := arg.(map[string]any)
			if !ok {
				continue
			}
			for k, v := range params {
				fallback = strings.ReplaceAll(fallback, "{"+k+"}", fmt.Sprint(v))
			}
		}
		return fallback
	})
	if err := tpl.Execute(&buf, vars, data); err != nil {
		t.Fatalf("渲染检查器模板失败: %v", err)
	}
	return buf.String()
}

func TestStage0TextSliderAndNumericSelectFields(t *testing.T) {
	schema := `[
		{"key":"btnLabel","kind":"text","label":"按钮文字","section":"content","maxLen":40},
		{"key":"summary","kind":"text","label":"长摘要","section":"content","maxLen":300},
		{"key":"body","kind":"textarea","label":"多行说明","section":"content"},
		{"key":"columns","kind":"slider","label":"列数","section":"content","min":1,"max":9},
		{"key":"columnsTablet","kind":"select","label":"平板列数","section":"content","numeric":true,"options":[{"value":"1","label":"1列"},{"value":"2","label":"2列"},{"value":"3","label":"3列"}]},
		{"key":"columnsMobile","kind":"select","label":"手机布局列","section":"content","numeric":true,"options":[{"value":"1","label":"单列平铺展示"},{"value":"2","label":"双列紧凑网格展示"}]}
	]`
	doc := &editor.DocNode{
		ID:    "mc1",
		Type:  "core.multicard",
		Props: json.RawMessage(`{"btnLabel":"立即选购","summary":"段落内容","columns":4,"columnsTablet":0,"columnsMobile":2}`),
	}
	sections, err := editor.BuildInspectorSections(context.Background(), editor.InspectorInput{
		Node:    doc,
		Schemas: map[string]json.RawMessage{"core.multicard": json.RawMessage(schema)},
	})
	if err != nil {
		t.Fatalf("BuildInspectorSections 失败: %v", err)
	}

	fields := map[string]editor.InspectorField{}
	for _, sec := range sections {
		for _, f := range sec.Fields {
			fields[f.Key] = f
		}
	}

	if f := fields["btnLabel"]; f.UI != "text" || f.MaxLen != 40 {
		t.Fatalf("短文本 btnLabel 应为单行 UI=text MaxLen=40，实际: %+v", f)
	}
	if f := fields["summary"]; f.UI != "textarea" {
		t.Fatalf("超 120 字符文本 summary 应为 UI=textarea，实际: %+v", f)
	}
	if f := fields["body"]; f.UI != "textarea" {
		t.Fatalf("textarea 字段应保持 UI=textarea，实际: %+v", f)
	}
	if f := fields["columns"]; f.UI != "slider" || f.Min != 1 || f.Max != 9 || f.Step != 1 {
		t.Fatalf("slider 字段应为 UI=slider Min=1 Max=9 Step=1，实际: %+v", f)
	}
	if f := fields["columnsTablet"]; f.UI != "segment" || !f.Numeric || f.Value != "" || !f.SegmentDefault {
		t.Fatalf("短整型枚举零值应归一为默认分段态 Numeric=true Value=\"\"，实际: %+v", f)
	}
	if f := fields["columnsMobile"]; f.UI != "select" || !f.Numeric || f.Value != "2" || !f.SegmentDefault {
		t.Fatalf("长标签整型枚举应为下拉 Numeric=true Value=\"2\" SegmentDefault=true，实际: %+v", f)
	}

	html := renderInspectorFragment(t, "mc1", sections)
	// 标签和属性间的换行不改变控件语义。保留值、属性顺序及正文的断言。
	html = strings.NewReplacer("> <", "><", " >", ">").Replace(strings.Join(strings.Fields(html), " "))
	for _, want := range []string{
		`<input type="text" data-wb-path="btnLabel" data-wb-kind="text" value="立即选购" maxlength="40" class="form-input form-input--sm">`,
		`<textarea rows="4" data-wb-path="summary" data-wb-kind="text" class="form-textarea">段落内容</textarea>`,
		`<div class="wb-range-row"><input type="range" class="wb-range" value="4" min="1" max="9" step="1" aria-label="列数"><input type="number" data-wb-path="columns" data-wb-kind="number" value="4" min="1" max="9" step="1" class="form-input form-input--sm"></div>`,
		`<select data-wb-path="columnsTablet" data-wb-kind="select" data-wb-numeric="1" data-wb-native hidden tabindex="-1" aria-hidden="true">`,
		`<select data-wb-path="columnsMobile" data-wb-kind="select" data-wb-numeric="1" aria-label="手机布局列" class="form-select form-select--compact">`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("检查器渲染产物缺少 %q\n实际 HTML:\n%s", want, html)
		}
	}
}

func TestStage0RuntimeBehaviors(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node 未安装：跳过前端运行时行为测试")
	}
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("无法定位测试文件路径")
	}
	pkgDir := filepath.Dir(file)
	dir := t.TempDir()

	entrySrc := `
export { configureHost, morphHTML } from './src/js/editor/core.ts';
export { flushGeometryEdits } from './src/js/editor/geometry-inspector.ts';
export { inspectorMethods } from './src/js/editor/methods/inspector.ts';
export { shortcutsMethods } from './src/js/editor/methods/shortcuts.ts';
export { panelsMethods } from './src/js/editor/methods/panels.ts';
export { mediaControl, galleryItemsPanel } from './src/js/editor/methods/controls/media.ts';
export { createMediaField } from './src/js/editor/methods/controls/media-field.ts';
export { rtextControl } from './src/js/editor/methods/controls/spacing.ts';
export { responsiveSizeControl } from './src/js/editor/methods/controls/responsive.ts';
export { checkoutFormPanel } from './src/js/editor/methods/controls/structured.ts';
`
	res := api.Build(api.BuildOptions{
		Stdin: &api.StdinOptions{
			Contents:   entrySrc,
			ResolveDir: pkgDir,
			Sourcefile: "stage0-entry.ts",
			Loader:     api.LoaderTS,
		},
		Bundle:   true,
		Write:    false,
		Platform: api.PlatformNode,
		Format:   api.FormatCommonJS,
		Target:   api.ES2020,
	})
	if len(res.Errors) > 0 {
		t.Fatalf("打包阶段 0 测试入口失败: %+v", res.Errors)
	}
	bundlePath := filepath.Join(dir, "bundle.cjs")
	if err := os.WriteFile(bundlePath, res.OutputFiles[0].Contents, 0o600); err != nil {
		t.Fatalf("写 bundle 失败: %v", err)
	}

	driverPath := filepath.Join(dir, "driver.cjs")
	if err := os.WriteFile(driverPath, []byte(stage0RuntimeDriver), 0o600); err != nil {
		t.Fatalf("写驱动脚本失败: %v", err)
	}

	out, err := exec.Command(node, driverPath, bundlePath).CombinedOutput()
	if err != nil {
		t.Fatalf("阶段 0 前端运行时测试失败: %v\n%s", err, out)
	}
}

const stage0RuntimeDriver = `
const assert = require('node:assert/strict');

// ---- 轻量可查询 DOM 树实现（覆盖检查器 morph、选区、表单委托、几何测量、媒体与快捷键） ----
function makeClassList(el) {
  const set = new Set();
  const sync = () => { el._attrs.set('class', Array.from(set).join(' ')); };
  return {
    _load(raw) {
      set.clear();
      String(raw || '').split(/\s+/).filter(Boolean).forEach(c => set.add(c));
    },
    add(...cls) { cls.forEach(c => c && set.add(c)); sync(); },
    remove(...cls) { cls.forEach(c => set.delete(c)); sync(); },
    contains(c) { return set.has(c); },
    toggle(c, force) {
      const on = force !== undefined ? !!force : !set.has(c);
      if (on) set.add(c); else set.delete(c);
      sync();
      return on;
    },
  };
}

const measuredDocument = {
  fonts: { ready: Promise.resolve() },
  images: [],
  documentElement: { clientHeight: 700 },
  body: { querySelectorAll() { return []; } },
  querySelectorAll() { return []; },
};

class FakeElement {
  constructor(tagName) {
    this.tagName = String(tagName || 'DIV').toUpperCase();
    this.nodeName = this.tagName;
    this.nodeType = 1;
    this.parentNode = null;
    this.children = [];
    this._attrs = new Map();
    this._listeners = new Map();
    this.style = {};
    this.dataset = new Proxy({}, {
      get: (_, prop) => {
        const attr = 'data-' + String(prop).replace(/[A-Z]/g, m => '-' + m.toLowerCase());
        return this._attrs.get(attr);
      },
      set: (_, prop, val) => {
        const attr = 'data-' + String(prop).replace(/[A-Z]/g, m => '-' + m.toLowerCase());
        this.setAttribute(attr, String(val));
        return true;
      },
    });
    this.classList = makeClassList(this);
    this._text = '';
    this.value = '';
    this._type = this.tagName === 'INPUT' ? 'text' : '';
    if (this._type) this._attrs.set('type', this._type);
    this.checked = false;
    this.disabled = false;
    this.hidden = false;
    this._open = false;
    this.validity = { badInput: false };
    this.selectionStart = null;
    this.selectionEnd = null;
    this.selectionDirection = 'none';
    this._customValidity = '';
    if (this.tagName === 'IFRAME') {
      this.contentDocument = measuredDocument;
    }
  }
  set srcdoc(_val) {
    if (typeof this.onload === 'function') {
      queueMicrotask(() => { if (typeof this.onload === 'function') this.onload(); });
    }
  }
  get isConnected() {
    let cur = this;
    while (cur) {
      if (cur === global.document.body) return true;
      cur = cur.parentNode;
    }
    return false;
  }
  get id() { return this._attrs.get('id') || ''; }
  set id(v) { if (v) this._attrs.set('id', String(v)); else this._attrs.delete('id'); }
  get type() { return this._type; }
  set type(v) { this._type = String(v || ''); if (this._type) this._attrs.set('type', this._type); else this._attrs.delete('type'); }
  get placeholder() { return this._attrs.get('placeholder') || ''; }
  set placeholder(v) { if (v !== undefined && v !== null) this._attrs.set('placeholder', String(v)); else this._attrs.delete('placeholder'); }
  get className() { return this._attrs.get('class') || ''; }
  set className(v) { this._attrs.set('class', String(v)); this.classList._load(v); }
  get open() { return this._open; }
  set open(v) {
    this._open = !!v;
    if (this._open) this._attrs.set('open', ''); else this._attrs.delete('open');
  }
  get textContent() {
    if (this.children.length === 0) return this._text;
    return this._text + this.children.map(c => c.textContent).join('');
  }
  set textContent(v) {
    this.children.forEach(c => { c.parentNode = null; });
    this.children = [];
    this._text = String(v ?? '');
  }
  set innerHTML(html) {
    this.replaceChildren(...parseFragment(html));
  }
  get innerHTML() { return ''; }
  setAttribute(k, v) {
    const str = String(v);
    this._attrs.set(k, str);
    if (k === 'class') this.classList._load(str);
    if (k === 'open') this._open = true;
    if (k === 'hidden') this.hidden = true;
    if (k === 'type') this._type = str;
    if (k === 'value') this.value = str;
  }
  getAttribute(k) { return this._attrs.has(k) ? this._attrs.get(k) : null; }
  hasAttribute(k) { return this._attrs.has(k); }
  removeAttribute(k) {
    this._attrs.delete(k);
    if (k === 'class') this.classList._load('');
    if (k === 'open') this._open = false;
    if (k === 'hidden') this.hidden = false;
  }
  appendChild(child) {
    if (!child) return child;
    if (child.parentNode) child.parentNode.removeChild(child);
    child.parentNode = this;
    this.children.push(child);
    return child;
  }
  prepend(...nodes) {
    for (let i = nodes.length - 1; i >= 0; i--) {
      const n = nodes[i];
      if (n.parentNode) n.parentNode.removeChild(n);
      n.parentNode = this;
      this.children.unshift(n);
    }
  }
  append(...nodes) { nodes.forEach(n => this.appendChild(n)); }
  insertBefore(node, ref) {
    if (node.parentNode) node.parentNode.removeChild(node);
    node.parentNode = this;
    const idx = this.children.indexOf(ref);
    if (idx < 0) this.children.push(node);
    else this.children.splice(idx, 0, node);
    return node;
  }
  removeChild(child) {
    const idx = this.children.indexOf(child);
    if (idx >= 0) { this.children.splice(idx, 1); child.parentNode = null; }
    return child;
  }
  remove() { if (this.parentNode) this.parentNode.removeChild(this); }
  replaceChildren(...nodes) {
    this.children.forEach(c => { c.parentNode = null; });
    this.children = [];
    this._text = '';
    nodes.forEach(n => this.appendChild(n));
  }
  contains(other) {
    let cur = other;
    while (cur) {
      if (cur === this) return true;
      cur = cur.parentNode;
    }
    return false;
  }
  focus() { global.document.activeElement = this; }
  setSelectionRange(s, e, dir) {
    this.selectionStart = s;
    this.selectionEnd = e;
    if (dir) this.selectionDirection = dir;
  }
  setCustomValidity(msg) { this._customValidity = msg; }
  reportValidity() { return !this._customValidity; }
  addEventListener(type, fn) {
    const list = this._listeners.get(type) || [];
    if (!list.includes(fn)) list.push(fn);
    this._listeners.set(type, list);
  }
  removeEventListener(type, fn) {
    const list = this._listeners.get(type) || [];
    this._listeners.set(type, list.filter(listener => listener !== fn));
  }
  dispatchEvent(ev) {
    ev.target = ev.target || this;
    const list = this._listeners.get(ev.type) || [];
    list.forEach(fn => fn.call(this, ev));
    return true;
  }
  click() {
    this.dispatchEvent({ type: 'click', target: this, preventDefault() {}, stopPropagation() {} });
  }
  matches(selector) {
    return selector.split(',').some(part => matchSingle(this, part.trim()));
  }
  closest(selector) {
    let cur = this;
    while (cur) {
      if (cur.matches && cur.matches(selector)) return cur;
      cur = cur.parentNode;
    }
    return null;
  }
  querySelectorAll(selector) {
    const out = [];
    const walk = node => {
      for (const child of node.children) {
        if (child.matches(selector)) out.push(child);
        walk(child);
      }
    };
    walk(this);
    return out;
  }
  querySelector(selector) { return this.querySelectorAll(selector)[0] || null; }
}

class FakeInputElement extends FakeElement {}
class FakeSelectElement extends FakeElement {
  get options() { return this.children.filter(c => c.tagName === 'OPTION'); }
}
class FakeTextAreaElement extends FakeElement {}

function makeElement(tag) {
  const up = String(tag).toUpperCase();
  if (up === 'INPUT') return new FakeInputElement('INPUT');
  if (up === 'SELECT') return new FakeSelectElement('SELECT');
  if (up === 'TEXTAREA') return new FakeTextAreaElement('TEXTAREA');
  return new FakeElement(up);
}

function matchSingle(el, sel) {
  if (!sel) return false;
  if (sel.includes(' > ')) {
    const parts = sel.split(' > ').map(s => s.trim());
    if (!matchAtom(el, parts[parts.length - 1])) return false;
    let cur = el.parentNode;
    for (let i = parts.length - 2; i >= 0; i--) {
      if (!cur || !matchAtom(cur, parts[i])) return false;
      cur = cur.parentNode;
    }
    return true;
  }
  if (/\s+/.test(sel)) {
    const parts = sel.split(/\s+/).filter(Boolean);
    if (!matchAtom(el, parts[parts.length - 1])) return false;
    let cur = el.parentNode;
    for (let i = parts.length - 2; i >= 0; i--) {
      while (cur && !matchAtom(cur, parts[i])) cur = cur.parentNode;
      if (!cur) return false;
      cur = cur.parentNode;
    }
    return true;
  }
  return matchAtom(el, sel);
}

function matchAtom(el, atom) {
  let rest = atom;
  const nots = [];
  rest = rest.replace(/:not\(([^)]+)\)/g, (_, inner) => { nots.push(inner); return ''; });
  for (const n of nots) { if (matchAtom(el, n)) return false; }
  const attrs = [];
  rest = rest.replace(/\[([a-zA-Z0-9_-]+)(?:="([^"]*)")?\]/g, (_, k, v) => {
    attrs.push([k, v]);
    return '';
  });
  for (const [k, v] of attrs) {
    if (k === 'open') { if (!el.open) return false; continue; }
    if (k === 'hidden') { if (!el.hidden && !el.hasAttribute('hidden')) return false; continue; }
    if (!el.hasAttribute(k)) return false;
    if (v !== undefined && el.getAttribute(k) !== v) return false;
  }
  const ids = [];
  rest = rest.replace(/#([a-zA-Z0-9_-]+)/g, (_, id) => { ids.push(id); return ''; });
  for (const id of ids) { if (el.id !== id) return false; }
  const classes = [];
  rest = rest.replace(/\.([a-zA-Z0-9_-]+)/g, (_, cls) => { classes.push(cls); return ''; });
  for (const cls of classes) { if (!el.classList.contains(cls)) return false; }
  if (rest && el.tagName !== rest.toUpperCase()) return false;
  return true;
}

function parseFragment(html) {
  const root = new FakeElement('ROOT');
  const stack = [root];
  const voidTags = new Set(['INPUT', 'IMG', 'BR', 'HR', 'META']);
  const tokenRe = /<\/([a-zA-Z0-9-]+)>|<([a-zA-Z0-9-]+)([^>]*)>|([^<]+)/g;
  let m;
  while ((m = tokenRe.exec(String(html || '')))) {
    if (m[1]) {
      const closeTag = m[1].toUpperCase();
      while (stack.length > 1 && stack[stack.length - 1].tagName !== closeTag) stack.pop();
      if (stack.length > 1) stack.pop();
    } else if (m[2]) {
      const el = makeElement(m[2]);
      const attrRaw = m[3] || '';
      const selfClose = /\/\s*$/.test(attrRaw);
      const attrRe = /([a-zA-Z0-9_:-]+)(?:="([^"]*)")?/g;
      let am;
      while ((am = attrRe.exec(attrRaw))) {
        if (am[1] === '/') continue;
        el.setAttribute(am[1], am[2] !== undefined ? am[2] : '');
      }
      stack[stack.length - 1].appendChild(el);
      if (!selfClose && !voidTags.has(el.tagName)) stack.push(el);
    } else if (m[4]) {
      const txt = m[4];
      if (txt.trim() !== '') {
        const top = stack[stack.length - 1];
        if (top.tagName === 'TEXTAREA') top.value = txt;
        else top._text += txt;
      }
    }
  }
  return root.children.slice();
}

global.HTMLElement = FakeElement;
global.HTMLInputElement = FakeInputElement;
global.HTMLSelectElement = FakeSelectElement;
global.HTMLTextAreaElement = FakeTextAreaElement;
global.DOMParser = class {
  parseFromString() { return { querySelectorAll() { return []; }, documentElement: { outerHTML: '<html></html>' } }; }
};
global.Event = class {
  constructor(type, opts = {}) { this.type = type; this.bubbles = !!opts.bubbles; }
};

const body = new FakeElement('BODY');
global.document = {
  body,
  activeElement: body,
  createElement: makeElement,
  getElementById(id) { return body.querySelector('#' + id); },
  querySelector(sel) { return body.querySelector(sel); },
  querySelectorAll(sel) { return body.querySelectorAll(sel); },
  addEventListener() {},
};
global.window = {
  location: { origin: 'http://127.0.0.1:8080' },
  WBUI: {},
  Idiomorph: {
    morph(target, html, options) {
      const nextNodes = parseFragment(html);
      const cb = (options && options.callbacks) || {};
      function syncAttrs(oldEl, newEl) {
        if (cb.beforeNodeMorphed && cb.beforeNodeMorphed(oldEl, newEl) === false) return;
        for (const [k, v] of newEl._attrs.entries()) {
          if (!cb.beforeAttributeUpdated || cb.beforeAttributeUpdated(k, oldEl, 'update') !== false) {
            oldEl.setAttribute(k, v);
          }
        }
        for (const k of Array.from(oldEl._attrs.keys())) {
          if (!newEl._attrs.has(k)) {
            if (!cb.beforeAttributeUpdated || cb.beforeAttributeUpdated(k, oldEl, 'remove') !== false) {
              oldEl.removeAttribute(k);
            }
          }
        }
      }
      function morphChildren(parent, incoming) {
        const existing = parent.children.slice();
        const used = new Set();
        const result = [];
        for (const newChild of incoming) {
          const match = existing.find(old => !used.has(old) && old.tagName === newChild.tagName && (
            (old.getAttribute('data-wb-section') && old.getAttribute('data-wb-section') === newChild.getAttribute('data-wb-section')) ||
            (old.getAttribute('data-wb-path') && old.getAttribute('data-wb-path') === newChild.getAttribute('data-wb-path')) ||
            (!old.getAttribute('data-wb-section') && !old.getAttribute('data-wb-path'))
          ));
          if (match) {
            used.add(match);
            syncAttrs(match, newChild);
            if (newChild.children.length > 0 || match.children.length > 0) {
              morphChildren(match, newChild.children);
            } else {
              match._text = newChild._text;
            }
            result.push(match);
          } else {
            result.push(newChild);
          }
        }
        parent.children.forEach(c => { c.parentNode = null; });
        parent.children = [];
        result.forEach(r => parent.appendChild(r));
      }
      morphChildren(target, nextNodes);
    },
  },
};

const bundle = require(process.argv[2]);
const {
  configureHost,
  flushGeometryEdits,
  inspectorMethods,
  shortcutsMethods,
  panelsMethods,
  mediaControl,
  galleryItemsPanel,
  createMediaField,
  rtextControl,
  responsiveSizeControl,
  checkoutFormPanel,
} = bundle;

let fetchedHTML = '';
configureHost({
  csrfHeaders: h => h || {},
  save: async () => ({}),
  afterSave() {},
  onSaved() {},
  publish: async () => true,
  confirmPublish(_, run) { run(); },
  openBusinessPreset() {},
  cloneBlock: b => b,
  normalizeAssetURL(v) {
    const raw = typeof v === 'string' ? v.trim() : '';
    if (!raw) return '';
    if (raw.startsWith('http://') || raw.startsWith('https://')) return raw;
    if (raw.startsWith('/storage/')) return 'http://127.0.0.1:8080' + raw;
    return '';
  },
  fetchInspector: async () => fetchedHTML,
});

function createEditHarness(id, type, props) {
  return {
    selectedId: id,
    device: 'desktop',
    saveState: 'saved',
    undoStack: [],
    redoStack: [],
    doc: { root: [{ id, type, props }], settings: {} },
    findNode(nid) { return this.doc.root.find(n => n.id === nid) || null; },
    findParent() { return null; },
    snapshot() { this.undoStack.push(JSON.stringify(this.doc)); this.saveState = 'dirty'; },
    applyLinkedFields() { return false; },
    fetchCanvasHTML() { return Promise.resolve('<html></html>'); },
    backupDoc() {},
    patchCanvas() {},
    flushCanvas() {},
    renderTree() {},
    refreshCanvas() {},
    renderUI() {},
    refreshFieldHints() {},
    syncInspector() { inspectorMethods.bindInspector.call(this); },
  };
}

(async function main() {
  // =========================================================================
  // 1. 整型 select / segment 数值写回 & 滑块 .wb-range 双向同步
  // =========================================================================
  {
    body.replaceChildren();
    const panel = makeElement('DIV');
    panel.id = 'inspector-panel';
    panel.innerHTML = [
      '<div class="wb-field wb-field-seg">',
      '  <label>平板列数</label>',
      '  <div class="wb-seg">',
      '    <button type="button" class="wb-seg-btn is-active" data-wb-seg-value="">默认</button>',
      '    <button type="button" class="wb-seg-btn" data-wb-seg-value="2">2列</button>',
      '    <button type="button" class="wb-seg-btn" data-wb-seg-value="3">3列</button>',
      '  </div>',
      '  <select data-wb-path="columnsTablet" data-wb-kind="select" data-wb-numeric="1" data-wb-native hidden>',
      '    <option value=""></option><option value="2">2列</option><option value="3">3列</option>',
      '  </select>',
      '</div>',
      '<div class="wb-field">',
      '  <label>手机列数</label>',
      '  <select id="sel-mobile" data-wb-path="columnsMobile" data-wb-kind="select" data-wb-numeric="1">',
      '    <option value="">默认</option><option value="1">1列</option><option value="2">2列</option>',
      '  </select>',
      '</div>',
      '<div class="wb-field">',
      '  <label>轮播数</label>',
      '  <div class="wb-range-row">',
      '    <input id="sl-count" type="range" class="wb-range" value="3" min="1" max="9" step="1">',
      '    <input id="num-count" type="number" data-wb-path="visibleCount" data-wb-kind="number" value="3" min="1" max="9" step="1">',
      '  </div>',
      '</div>',
    ].join('');
    body.appendChild(panel);

    const wb = createEditHarness('mc1', 'core.multicard', { visibleCount: 3 });
    inspectorMethods.bindInspector.call(wb);
    inspectorMethods.bindInspector.call(wb);
    assert.strictEqual(panel._listeners.get('error').length, 1, '重复绑定不得积累图片错误监听器');

    // 1a. 整型下拉选 "2" -> 写入 number 2；选 "" -> 写入 number 0
    const selMobile = panel.querySelector('#sel-mobile');
    selMobile.value = '2';
    panel.onchange({ target: selMobile });
    assert.strictEqual(wb.findNode('mc1').props.columnsMobile, 2, '整型下拉应写入 number 2');
    selMobile.value = '';
    panel.onchange({ target: selMobile });
    assert.strictEqual(wb.findNode('mc1').props.columnsMobile, 0, '整型下拉清空回默认应写入 number 0');

    // 1b. 整型分段按钮点击 "3" -> 写入 number 3；点 "" -> 写入 number 0
    const seg3 = panel.querySelector('[data-wb-seg-value="3"]');
    panel.onclick({ target: seg3, preventDefault() {} });
    assert.strictEqual(wb.findNode('mc1').props.columnsTablet, 3, '整型分段按钮应写入 number 3');
    const segDefault = panel.querySelector('[data-wb-seg-value=""]');
    panel.onclick({ target: segDefault, preventDefault() {} });
    assert.strictEqual(wb.findNode('mc1').props.columnsTablet, 0, '整型分段默认按钮应写入 number 0');

    // 1c. 滑块拖动同步数字框并写回 number；数字框输入反向同步滑块
    const slider = panel.querySelector('#sl-count');
    const numInput = panel.querySelector('#num-count');
    slider.value = '7';
    panel.oninput({ target: slider });
    assert.strictEqual(numInput.value, '7');
    assert.strictEqual(wb.findNode('mc1').props.visibleCount, 7);

    numInput.value = '5';
    panel.oninput({ target: numInput, isComposing: false });
    assert.strictEqual(slider.value, '5');
    assert.strictEqual(wb.findNode('mc1').props.visibleCount, 5);

    assert.strictEqual(await flushGeometryEdits(wb), true);
  }

  // =========================================================================
  // 2. 三端媒体对象读写 + 多媒体字段选图不串扰 + 三端颜色/比例占位符
  // =========================================================================
  {
    body.replaceChildren();
    const panel = makeElement('DIV');
    panel.id = 'inspector-panel';
    body.appendChild(panel);

    // 2a. createMediaField 对非字符串对象兜底为空串，绝不产生 "[object Object]"
    createMediaField(
      { panel, node: { id: 'x', type: 'core.card', props: {} }, self: { openMediaPicker() {} } },
      '封面图',
      'props.cover',
      { desktop: 'https://example.com/a.png' },
      () => {},
    );
    const fallbackUrlInput = panel.querySelector('input[type="url"]');
    assert.strictEqual(fallbackUrlInput.value, '', '非字符串媒体值不得转成 [object Object]');

    // 2b. core.image 的 props.src 三端媒体控件：桌面端与移动端独立读写 + 继承重置
    panel.replaceChildren();
    let nextPickedUrl = '';
    const imgWb = createEditHarness('img1', 'core.image', {
      src: { desktop: 'http://127.0.0.1:8080/storage/100.png', tablet: '', mobile: '' },
    });
    imgWb.setDevice = function(dev) { this.device = dev; this.syncInspector(); };
    imgWb.openMediaPicker = function(cb) { cb(nextPickedUrl); };
    imgWb.syncInspector = function() {
      panel.replaceChildren();
      mediaControl({ panel, node: this.findNode('img1'), self: this }, '图片', 'props.src', { key: 'src', kind: 'media' });
    };
    imgWb.syncInspector();
    assert.ok(panel.querySelector('.wb-device-switcher'), '三端媒体字段应渲染设备切换器');
    assert.strictEqual(panel.querySelector('input[type="url"]').value, 'http://127.0.0.1:8080/storage/100.png');

    // 在桌面端从媒体库选择 /storage/155.png -> 归一化并只更新 desktop（writeResponsive 自动清理空端键）
    nextPickedUrl = '/storage/155.png';
    panel.querySelector('.wb-media-field').click();
    assert.deepEqual(imgWb.findNode('img1').props.src, {
      desktop: 'http://127.0.0.1:8080/storage/155.png',
    });

    // 切换到手机端选择 /storage/200.png -> 只更新 mobile，desktop 保留
    imgWb.setDevice('mobile');
    nextPickedUrl = 'http://127.0.0.1:8080/storage/200.png';
    panel.querySelector('.wb-media-field').click();
    assert.strictEqual(imgWb.findNode('img1').props.src.desktop, 'http://127.0.0.1:8080/storage/155.png');
    assert.strictEqual(imgWb.findNode('img1').props.src.mobile, 'http://127.0.0.1:8080/storage/200.png');

    // 点击「继承」按钮清空手机端覆盖
    imgWb.syncInspector();
    const inheritBtn = panel.querySelectorAll('button').find(b => b.textContent === '继承');
    assert.ok(inheritBtn, '非桌面端已设置覆盖值时应提供「继承」重置按钮');
    inheritBtn.click();
    assert.strictEqual(imgWb.findNode('img1').props.src.mobile, undefined, '点击继承应移除当前端覆盖');
    assert.strictEqual(imgWb.findNode('img1').props.src.desktop, 'http://127.0.0.1:8080/storage/155.png');
    assert.strictEqual(await flushGeometryEdits(imgWb), true);

    // 2c. 多媒体字段（beforeSrc / afterSrc）服务端按钮委托绝不串写
    panel.innerHTML = [
      '<div class="wb-field wb-field-media"><label>前图</label>',
      '  <input type="text" data-wb-path="beforeSrc" data-wb-kind="media" value="https://cdn.test/before.png">',
      '  <button type="button" data-wb-media-pick="beforeSrc">选择</button>',
      '</div>',
      '<div class="wb-field wb-field-media"><label>后图</label>',
      '  <input type="text" data-wb-path="afterSrc" data-wb-kind="media" value="https://cdn.test/after-old.png">',
      '  <button type="button" data-wb-media-pick="afterSrc">选择</button>',
      '</div>',
    ].join('');
    const cmpWb = createEditHarness('cmp1', 'core.compareimage', {
      beforeSrc: 'https://cdn.test/before.png',
      afterSrc: 'https://cdn.test/after-old.png',
    });
    cmpWb.openMediaPicker = function(cb) { cb('https://cdn.test/after-new.png'); };
    inspectorMethods.bindInspector.call(cmpWb);
    const pickAfter = panel.querySelector('[data-wb-media-pick="afterSrc"]');
    panel.onclick({ target: pickAfter, preventDefault() {} });
    assert.strictEqual(cmpWb.findNode('cmp1').props.beforeSrc, 'https://cdn.test/before.png', '第 1 个媒体字段不得被串写');
    assert.strictEqual(cmpWb.findNode('cmp1').props.afterSrc, 'https://cdn.test/after-new.png', '第 2 个媒体字段应精确更新');
    assert.strictEqual(await flushGeometryEdits(cmpWb), true);

    // 2d. 三端颜色框与宽高比框 placeholder 与取色写回校验
    panel.replaceChildren();
    const styleWb = createEditHarness('s1', 'core.container', {});
    const styleCtx = { panel, node: styleWb.findNode('s1'), self: styleWb };
    rtextControl(styleCtx, '背景色', 'props.backgroundColor', { key: 'backgroundColor', kind: 'rtext' });
    rtextControl(styleCtx, '宽高比', 'props.aspectRatio', { key: 'aspectRatio', kind: 'rtext' });
    const colorField = panel.children[0];
    const ratioField = panel.children[1];
    const colorInput = colorField.querySelector('input[type="text"]');
    assert.strictEqual(colorInput.getAttribute('placeholder'), '#rrggbb / var(--sky-c-…)');
    assert.ok(colorField.querySelector('.wb-cp-swatch, .wb-color-swatch, button'), '三端颜色字段应挂载取色触发按钮');
    colorInput.value = '#336699';
    colorInput.dispatchEvent(new Event('change'));
    assert.strictEqual(styleWb.findNode('s1').props.backgroundColor.desktop, '#336699', '三端颜色输入应写回当前端');
    const wInput = ratioField.querySelector('[data-wb-ratio-part="w"]');
    const hInput = ratioField.querySelector('[data-wb-ratio-part="h"]');
    assert.ok(wInput && hInput, '宽高比应渲染宽 × 高双数字输入框');
    wInput.value = '16';
    hInput.value = '9';
    wInput.dispatchEvent(new Event('change'));
    assert.strictEqual(styleWb.findNode('s1').props.aspectRatio.desktop, '16 / 9', '双框输入应合成标准宽高比格式');
    const ratio43 = Array.from(ratioField.querySelectorAll('.wb-seg-btn')).find((b) => b.textContent === '4:3');
    assert.ok(ratio43, '宽高比应提供常用比例快捷按钮');
    ratio43.click();
    assert.strictEqual(wInput.value, '4');
    assert.strictEqual(hInput.value, '3');
    assert.strictEqual(styleWb.findNode('s1').props.aspectRatio.desktop, '4 / 3', '快捷按钮应同步更新双框与比例值');
    wInput.value = '';
    hInput.value = '';
    wInput.dispatchEvent(new Event('change'));
    assert.strictEqual(styleWb.findNode('s1').props.aspectRatio?.desktop ?? '', '', '清空双框应清空宽高比');
    assert.strictEqual(await flushGeometryEdits(styleWb), true);
  }

  // =========================================================================
  // 3. 同一节点克隆更新不调 invalidateInspector 清空面板 & 保留 <details open> 与焦点光标
  // =========================================================================
  {
    body.replaceChildren();
    const panel = makeElement('DIV');
    panel.id = 'inspector-panel';
    body.appendChild(panel);

    fetchedHTML = [
      '<details class="wb-inspector-group" data-wb-section="style" open>',
      '  <summary>基础样式</summary>',
      '  <div class="wb-field"><label>类名</label><input type="text" data-wb-path="extraClass" data-wb-kind="text" value="hero"></div>',
      '</details>',
      '<details class="wb-inspector-group" data-wb-section="background">',
      '  <summary>背景</summary>',
      '  <div class="wb-field"><label>背景图</label><input type="text" data-wb-path="bgUrl" data-wb-kind="text" value=""></div>',
      '</details>',
    ].join('');

    let invalidateCalls = 0;
    const origInvalidate = inspectorMethods.invalidateInspector;
    const wb = Object.assign({}, inspectorMethods, {
      tab: 'style',
      selectedId: 'c1',
      _inspectorNode: null,
      _inspectorReq: 0,
      doc: {
        root: [
          { id: 'c1', type: 'core.container', props: { extraClass: 'hero' } },
          { id: 'c2', type: 'core.container', props: { extraClass: 'other' } },
        ],
        settings: {},
      },
      findNode(id) { return this.doc.root.find(n => n.id === id) || null; },
      invalidateInspector() {
        invalidateCalls++;
        return origInvalidate.call(this);
      },
      snapshot() {},
      renderTree() {},
      refreshCanvas() {},
      renderUI() {},
    });

    // 初次选中 c1：prevNode 为 null，触发一次初始清理
    wb.syncInspector();
    await new Promise(r => setTimeout(r, 0));
    assert.strictEqual(invalidateCalls, 1);

    // 用户手动展开默认关闭的「背景」分组，并在 extraClass 输入框内聚焦编辑（光标停在索引 2）
    const bgDetails = panel.querySelector('details[data-wb-section="background"]');
    assert.strictEqual(bgDetails.open, false);
    bgDetails.open = true;

    const classInput = panel.querySelector('[data-wb-path="extraClass"]');
    classInput.value = 'hero-x';
    classInput.focus();
    classInput.setSelectionRange(2, 2);

    // 模拟 commitGeometryEdit 执行 structuredClone(doc) 替换整个节点对象引用
    wb.doc = structuredClone(wb.doc);
    assert.notStrictEqual(wb.findNode('c1'), wb._inspectorNode, '克隆后节点引用已变化');

    // 服务端返回最新片段（注意：服务端默认仍不带 background 的 open！）
    fetchedHTML = [
      '<details class="wb-inspector-group" data-wb-section="style" open>',
      '  <summary>基础样式</summary>',
      '  <div class="wb-field"><label>类名</label><input type="text" data-wb-path="extraClass" data-wb-kind="text" value="hero-server"></div>',
      '</details>',
      '<details class="wb-inspector-group" data-wb-section="background">',
      '  <summary>背景</summary>',
      '  <div class="wb-field"><label>背景图</label><input type="text" data-wb-path="bgUrl" data-wb-kind="text" value=""></div>',
      '</details>',
    ].join('');

    wb.syncInspector();
    await new Promise(r => setTimeout(r, 0));

    assert.strictEqual(invalidateCalls, 1, '同一节点（同 id + type）克隆编辑绝不能调用 invalidateInspector 清空面板');
    const bgAfter = panel.querySelector('details[data-wb-section="background"]');
    assert.strictEqual(bgAfter.open, true, '用户手动展开的 <details> 在 morph 后必须保持展开');
    const activeAfter = global.document.activeElement;
    assert.strictEqual(activeAfter.getAttribute('data-wb-path'), 'extraClass', '正在编辑的输入框不得失焦');
    assert.strictEqual(activeAfter.value, 'hero-x', '聚焦输入框正在输入的文本不得被服务端旧值覆盖');
    assert.strictEqual(activeAfter.selectionStart, 2, '光标起点应保持为 2');
    assert.strictEqual(activeAfter.selectionEnd, 2, '光标终点应保持为 2');

    // 切换到另一个节点 c2 时，必须调用 invalidateInspector
    wb.selectedId = 'c2';
    wb.syncInspector();
    await new Promise(r => setTimeout(r, 0));
    assert.strictEqual(invalidateCalls, 2, '切换到不同节点 ID 时应调用 invalidateInspector');
  }

  // =========================================================================
  // 4. Backspace / Delete 属性面板防误删保护 + 左侧「← 组件库」按钮显隐
  // =========================================================================
  {
    body.replaceChildren();
    const sidebar = makeElement('ASIDE');
    sidebar.id = 'wb-inspector';
    sidebar.innerHTML = [
      '<div class="wb-sidebar-top"><span>组件库</span><button type="button" id="wb-back-library" class="wb-back-lib" hidden>← 组件库</button></div>',
      '<div id="wb-panel-library"></div>',
      '<div id="wb-panel-edit" hidden><button id="insp-btn" type="button">操作</button><div id="insp-div" tabindex="0">面板区域</div></div>',
    ].join('');
    const modal = makeElement('DIV');
    modal.className = 'wb-modal';
    modal.setAttribute('role', 'dialog');
    const modalDiv = makeElement('DIV');
    modal.appendChild(modalDiv);
    const trix = makeElement('TRIX-EDITOR');
    const treeScope = makeElement('DIV');
    treeScope.setAttribute('data-wb-keyscope', '');
    const treeNode = makeElement('DIV');
    treeNode.className = 'wb-node';
    treeScope.appendChild(treeNode);
    const canvasScope = makeElement('DIV');
    canvasScope.setAttribute('data-wb-keyscope', '');
    const canvasFrame = makeElement('IFRAME');
    canvasFrame.id = 'wb-canvas';
    canvasScope.appendChild(canvasFrame);
    body.append(sidebar, modal, trix, treeScope, canvasScope);

    let deleteCount = 0;
    const wb = Object.assign({}, shortcutsMethods, panelsMethods, {
      view: 'library',
      selectedId: 'n1',
      selectedSlot: null,
      pendingInsertTarget: null,
      deleteSelected() { deleteCount++; },
      findParent() { return null; },
      findNode() { return { id: 'n1', type: 'core.text', props: {} }; },
      setPreviewMode() {},
      setMobilePanel() {},
      syncInspector() {},
    });

    const fireKey = key => {
      let prevented = false;
      wb.onKeydown({
        key,
        ctrlKey: false,
        metaKey: false,
        shiftKey: false,
        preventDefault() { prevented = true; },
      });
      return prevented;
    };

    // 在检查器面板内部按钮、面板可聚焦区域、富文本、弹层内按 Backspace / Delete 均不得删节点
    for (const target of [
      sidebar.querySelector('#insp-btn'),
      sidebar.querySelector('#insp-div'),
      trix,
      modalDiv,
    ]) {
      global.document.activeElement = target;
      assert.strictEqual(fireKey('Backspace'), false);
      assert.strictEqual(fireKey('Delete'), false);
      assert.strictEqual(deleteCount, 0, '非画布受保护区域按退格/删除绝不能触发 deleteSelected');
    }

    // 焦点在 body（不在画布/结构树 keyscope 内）不响应删除
    global.document.activeElement = body;
    assert.strictEqual(fireKey('Backspace'), false);
    assert.strictEqual(deleteCount, 0, 'body 焦点不在 keyscope 内不得删节点');

    // 焦点在声明 data-wb-keyscope 的结构树或画布区域时正常响应删除
    global.document.activeElement = treeNode;
    assert.strictEqual(fireKey('Delete'), true);
    assert.strictEqual(deleteCount, 1);

    global.document.activeElement = canvasFrame;
    assert.strictEqual(fireKey('Backspace'), true);
    assert.strictEqual(deleteCount, 2);

    // 验证左侧栏「← 组件库」按钮随面板状态自动显隐
    const backBtn = sidebar.querySelector('#wb-back-library');
    wb.showPanel('edit');
    assert.strictEqual(backBtn.hidden, false, '切换到属性面板时应显示「← 组件库」按钮');
    wb.showPanel('library');
    assert.strictEqual(backBtn.hidden, true, '回到组件库面板时应隐藏「← 组件库」按钮');
  }

  // =========================================================================
  // 5. 画廊单图详情：支持直填修改图片地址 + 媒体库「更换图片」且保持展开态
  // =========================================================================
  {
    body.replaceChildren();
    const panel = makeElement('DIV');
    body.appendChild(panel);
    let pickedUrl = '';
    const galWb = createEditHarness('g1', 'core.gallery', {
      items: [{ url: 'https://cdn.test/old.jpg', alt: '原图' }],
    });
    galWb.openMediaPicker = function(cb) { cb(pickedUrl); };
    galleryItemsPanel({ panel, node: galWb.findNode('g1'), self: galWb }, 'props.items');

    // 点击第 1 张缩略图展开详情区
    const firstCell = panel.querySelector('[data-wb-gallery-idx="0"]');
    assert.ok(firstCell, '应渲染第 1 张缩略图格子');
    firstCell.click();

    const detail = panel.querySelector('.wb-gallery-detail');
    assert.ok(detail, '点击格子应展开详情区');
    const urlInput = detail.querySelectorAll('input').find(i => i.value === 'https://cdn.test/old.jpg');
    assert.ok(urlInput, '详情区应提供当前图片地址单行输入框');
    urlInput.value = 'https://cdn.test/pasted.jpg';
    urlInput.dispatchEvent(new Event('change'));
    assert.strictEqual(galWb.findNode('g1').props.items[0].url, 'https://cdn.test/pasted.jpg', '直填图片地址应写回 items[0].url');

    // 点击「更换图片」从媒体库替换并保持详情展开
    const replaceBtn = panel.querySelectorAll('button').find(b => b.textContent === '更换图片');
    assert.ok(replaceBtn, '已有图条目应提供「更换图片」按钮');
    pickedUrl = 'https://cdn.test/replaced.jpg';
    replaceBtn.click();
    assert.strictEqual(galWb.findNode('g1').props.items[0].url, 'https://cdn.test/replaced.jpg', '更换图片应更新 items[0].url');
    assert.ok(panel.querySelector('.wb-gallery-detail'), '更换图片后当前图片详情仍保持展开');
    assert.strictEqual(await flushGeometryEdits(galWb), true);
  }

  // =========================================================================
  // 6. 结算表单面板：必填项防移除、可选字段启用/停用/调序/改标签
  // =========================================================================
  {
    body.replaceChildren();
    const panel = makeElement('DIV');
    body.appendChild(panel);
    const cfWb = createEditHarness('cf1', 'core.checkoutForm', {});
    cfWb.syncInspector = function() {
      panel.replaceChildren();
      checkoutFormPanel({ panel, node: this.findNode('cf1'), self: this });
    };
    cfWb.syncInspector();

    // 启用默认未勾选的「收货人」（shipName）
    const addShipName = panel.querySelectorAll('button').find(b => b.textContent === '+ 收货人');
    assert.ok(addShipName, '应列出默认未开启的可选字段「+ 收货人」');
    addShipName.click();
    await flushGeometryEdits(cfWb);
    let fields = cfWb.findNode('cf1').props.fields;
    assert.ok(fields.some(f => f.key === 'shipName'), '点击启用后 props.fields 应包含 shipName');
    for (const reqKey of ['email', 'name', 'phone', 'address']) {
      assert.ok(fields.some(f => f.key === reqKey), '契约必填项不得丢失: ' + reqKey);
    }

    // 修改「收货人」的显示标签与必填开关
    const shipLabelInput = panel.querySelector('[aria-label="收货人显示标签"]');
    assert.ok(shipLabelInput, '应渲染收货人显示标签输入框');
    shipLabelInput.value = '收件人姓名';
    shipLabelInput.dispatchEvent(new Event('change'));
    await flushGeometryEdits(cfWb);
    const shipItem = cfWb.findNode('cf1').props.fields.find(f => f.key === 'shipName');
    assert.strictEqual(shipItem.label, '收件人姓名');

    const emailReq = panel.querySelector('[aria-label="邮箱必填"]');
    assert.strictEqual(emailReq.disabled, true, '契约强制必填项的必填复选框应锁定不可取消');
  }

  // =========================================================================
  // 7. 排版面板三端联动：与工作台全局设备双向同步、展示继承占位、支持「继承」重置
  // =========================================================================
  {
    body.replaceChildren();
    const panel = makeElement('DIV');
    body.appendChild(panel);
    const typoWb = createEditHarness('h1', 'core.heading', {
      advanced: { fontSize: {desktop: '40px'} },
    });
    typoWb.device = 'mobile';
    typoWb.setDevice = function(dev) { this.device = dev; this.syncInspector(); };
    typoWb.syncInspector = function() {
      panel.replaceChildren();
      responsiveSizeControl({ panel, node: this.findNode('h1'), self: this }, '字号','props.advanced.fontSize', {key:'advanced.fontSize', kind:'rsize', max:300});
    };
    typoWb.syncInspector();

    const device = name => panel.querySelectorAll('button').find(btn=>btn.dataset.device===name);
    assert.ok(device('mobile').classList.contains('is-active'), '排版应跟随手机端');
    assert.ok(device('desktop').classList.contains('has-val'), '桌面已有字号应带有值标记');
    const fsInput = panel.querySelector('.wb-size-value');
    assert.strictEqual(fsInput.value, '40', '手机端未覆盖时应展示继承字号');
    assert.strictEqual(panel.querySelector('.wb-field').dataset.inheritedFrom, 'desktop');
    fsInput.value = '26';
    fsInput.dispatchEvent(new Event('change'));
    assert.strictEqual(typoWb.findNode('h1').props.advanced.fontSize.mobile, '26px');
    device('tablet').click();
    assert.strictEqual(typoWb.device,'tablet');
    typoWb.setDevice('mobile');
    assert.ok(device('mobile').classList.contains('has-val'));
    panel.querySelector('.wb-device-reset').click();
    assert.ok(!typoWb.findNode('h1').props.advanced.fontSize.mobile, '重置应清除手机端字号');
    assert.strictEqual(typoWb.findNode('h1').props.advanced.fontSize.desktop,'40px', '重置不得伤及桌面端');
  }
})().catch(err => {
  console.error(err);
  process.exit(1);
});
`

func TestInspectorColumnModesAndNumericTypes(t *testing.T) {
	schema := `[
		{"key":"columns","kind":"select","section":"layout","default":"auto","options":[{"value":"auto"},{"value":"2"},{"value":"3"}]},
		{"key":"columnsTablet","kind":"select","section":"layout","options":[{"value":""},{"value":"1"},{"value":"2"}]},
		{"key":"columnsMobile","kind":"select","section":"layout","options":[{"value":""},{"value":"1"},{"value":"2"}]},
		{"key":"grid.columns.tablet","kind":"select","section":"layout","numeric":true,"options":[{"value":"1"},{"value":"2"}]},
		{"key":"grid.columns.desktop","kind":"select","section":"layout","numeric":true,"options":[{"value":"1"},{"value":"3"}]},
		{"key":"perView.mobile","kind":"int","section":"layout","numeric":true,"min":0,"max":6},
		{"key":"fontWeight","kind":"select","section":"style","numeric":true,"options":[{"value":"400"},{"value":"700"}]}
	]`
	doc := &editor.DocNode{ID: "n", Type: "test", Props: json.RawMessage(`{"columns":"auto","columnsTablet":"2","perView":{"mobile":0}}`)}
	sections, err := editor.BuildInspectorSections(t.Context(), editor.InspectorInput{
		Node: doc, Schemas: map[string]json.RawMessage{"test": json.RawMessage(schema)},
	})
	if err != nil {
		t.Fatal(err)
	}
	body := renderInspectorFragment(t, doc.ID, sections)
	for _, want := range []string{`data-wb-column-mode="auto"`, `data-wb-column-mode=""`, `data-wb-column-mode="0"`, "单列", "继承", "手机每屏", `min="1" max="6"`} {
		if !strings.Contains(body, want) {
			t.Errorf("列数控件缺少 %q", want)
		}
	}
	if strings.Count(body, `class="wb-field wb-column-field"`) != 5 {
		t.Fatal("非连续列数或字重不应改成数字输入")
	}
	for _, key := range []string{"columns", "columnsTablet", "columnsMobile", "grid.columns.tablet", "perView.mobile"} {
		path := `data-wb-path="` + key + `"`
		if strings.Count(body, path) != 1 {
			t.Errorf("%s 需要唯一保存字段", key)
			continue
		}
		_, after, _ := strings.Cut(body, path)
		attrs, _, _ := strings.Cut(after, ">")
		if strings.Contains(attrs, "data-wb-numeric") != strings.Contains(key, ".") {
			t.Errorf("%s 数值类型异常 %s", key, attrs)
		}
	}
}
