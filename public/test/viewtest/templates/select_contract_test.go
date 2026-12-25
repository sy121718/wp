package templates

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

type dropdownProbe struct {
	Opened        bool     `json:"opened"`
	OpenAfterDoc  bool     `json:"openAfterDoc"`
	ItemValue     string   `json:"itemValue"`
	ChangeCalls   []string `json:"changeCalls"`
	ClosedAfter   bool     `json:"closedAfter"`
	BtnText       string   `json:"btnText"`
	KeysBefore    []string `json:"keysBefore"`
	RestoredOpen  bool     `json:"restoredOpen"`
	RecreatedNode bool     `json:"recreatedNode"`
	ClosedByDoc   bool     `json:"closedByDoc"`
}

func runDropdownProbe(t *testing.T) dropdownProbe {
	t.Helper()
	abs := filepath.Join(materializeAssets(t), "js", "ui")
	if _, err := os.Stat(abs); err != nil {
		t.Fatalf("ui/select.js 不存在: %v", err)
	}
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		if os.Getenv("GOWP_REQUIRE_NODE") == "1" {
			t.Fatal("公共控件回归要求 Node")
		}
		t.Skip("未找到 node，跳过下拉交互契约测试")
	}
	url := filepath.ToSlash(abs)
	out, err := exec.Command(nodeBin, "--input-type=module", "--eval", fmt.Sprintf(dropdownProbeScript, url)).CombinedOutput()
	if err != nil {
		t.Fatalf("node 求值 公共下拉 失败: %v\n%s", err, out)
	}
	var p dropdownProbe
	if err = json.Unmarshal(out, &p); err != nil {
		t.Fatalf("解析下拉探针 JSON 失败: %v\n%s", err, out)
	}
	return p
}

func TestDropdownInteractionContract(t *testing.T) {
	p := runDropdownProbe(t)

	if !p.Opened {
		t.Error("点击下拉按钮后没有展开（is-open 缺失）")
	}
	if !p.OpenAfterDoc {
		t.Error("点开下拉后 document 级 click 监听把它关掉了（stopPropagation 失效）")
	}
	if p.ItemValue != "b" {
		t.Errorf("点选选项后值不对: got %q want %q", p.ItemValue, "b")
	}
	if len(p.ChangeCalls) != 1 || p.ChangeCalls[0] != "b" {
		t.Errorf("onChange 回调不符: %v", p.ChangeCalls)
	}
	if !p.ClosedAfter {
		t.Error("点选后下拉没有收起")
	}
	if p.BtnText != "选项B" {
		t.Errorf("点选后按钮文案没更新: %q", p.BtnText)
	}
	if len(p.KeysBefore) != 1 || p.KeysBefore[0] != "core.button.value" {
		t.Errorf("展开 key 记录不符: %v", p.KeysBefore)
	}
	if !p.RecreatedNode {
		t.Error("探针没有真正替换节点，展开态恢复测试无效")
	}
	if !p.RestoredOpen {
		t.Error("面板重渲染（DOM 被替换）后下拉没有恢复展开态")
	}
	if !p.ClosedByDoc {
		t.Error("点击下拉外部没有收起（document 级监听失效）")
	}
}

const dropdownProbeScript = `
// ---- DOM 事件适配器：不承担浏览器布局验证 ----
function parseSel(sel) {
  var attr = null;
  var m = /\[([^=\]]+)(?:="([^"]*)")?\]/.exec(sel);
  if (m) { attr = { name: m[1], value: m[2] }; sel = sel.replace(/\[[^\]]*\]/g, ''); }
  var parts = sel.split('.').filter(function (x) { return x !== ''; });
  var tag = '';
  if (sel.charAt(0) !== '.') tag = (parts.shift() || '').toLowerCase();
  return { tag: tag, classes: parts, attr: attr };
}
function camel(name) { return name.replace(/^data-/, '').replace(/-(\w)/g, function (_, c) { return c.toUpperCase(); }); }
function matches(el, sel) {
  var excluded = /:not\(([^)]+)\)/g;
  var exclusions = Array.from(sel.matchAll(excluded));
  if (exclusions.some(m=>matches(el,m[1]))) return false;
  sel=sel.replace(excluded,'');
  var segments = sel.split(' ');
  if (segments.length > 1) {
    if (!matches(el, segments.pop())) return false;
    for (var parent = el.parentNode; parent; parent = parent.parentNode) {
      if (matches(parent, segments.join(' '))) return true;
    }
    return false;
  }
  if (!el.classList) return false;
  var p = parseSel(sel);
  if (p.tag && el.nodeName.toLowerCase() !== p.tag) return false;
  for (var i = 0; i < p.classes.length; i++) if (!el.classList.contains(p.classes[i])) return false;
  if (p.attr) {
    var v = el.attrs[p.attr.name];
    if (v === undefined) v = el.dataset[camel(p.attr.name)];
    if (p.attr.value === undefined ? v === undefined : String(v) !== p.attr.value) return false;
  }
  return true;
}
function El(tag) {
  // 控件用 instanceof 收窄（浏览器里这些构造函数恒存在）。按标签挂到同名构造链，
  // 否则 select 元素无法通过 sel instanceof HTMLSelectElement，控件会整段跳过。
  if (String(tag).toLowerCase() === 'select') { Object.setPrototypeOf(this, HTMLSelectElement.prototype); }
  this.nodeName = String(tag).toUpperCase();
  this.children = []; this.parentNode = null; this._cls = {}; this._listeners = {};
  this.dataset = {}; this.attrs = {}; this.textContent = ''; this._selectedIndex = -1;
  var self = this;
  this.classList = {
    add: function () { for (var i = 0; i < arguments.length; i++) self._cls[arguments[i]] = true; },
    remove: function () { for (var i = 0; i < arguments.length; i++) delete self._cls[arguments[i]]; },
    contains: function (c) { return !!self._cls[c]; },
    toggle: function (c, force) { var on = force === undefined ? !self._cls[c] : !!force; if (on) self._cls[c] = true; else delete self._cls[c]; return on; }
  };
}
Object.defineProperty(El.prototype, 'className', {
  get: function () { return Object.keys(this._cls).join(' '); },
  set: function (v) { var self = this; this._cls = {}; String(v || '').split(/\s+/).filter(Boolean).forEach(function (c) { self._cls[c] = true; }); }
});
El.prototype.setAttribute = function (k, v) { this.attrs[k] = String(v); };
El.prototype.getAttribute = function (k) { return Object.prototype.hasOwnProperty.call(this.attrs, k) ? this.attrs[k] : null; };
El.prototype.appendChild = function (c) { if(c.parentNode) c.parentNode.children.splice(c.parentNode.children.indexOf(c),1); c.parentNode = this; this.children.push(c); return c; };
El.prototype.insertBefore = function (c, ref) {
  c.parentNode = this;
  var i = this.children.indexOf(ref);
  if (i < 0) this.children.push(c); else this.children.splice(i, 0, c);
  return c;
};
Object.defineProperties(El.prototype, {
 tagName: {get() {return this.nodeName;}}, parentElement: {get() {return this.parentNode;}},
 options: {get() {return this.descendants().filter(el=>el.tagName==='OPTION');}},
 label: {get() {return this.textContent;}},
 selectedIndex: {get() {return this._selectedIndex;}, set(v) {this._selectedIndex=v;}},
 value: {get() {return this.tagName==='SELECT' ? (this.options[this.selectedIndex]?.value || '') : (this._value || '');},
         set(v) {if(this.tagName==='SELECT') this.selectedIndex=this.options.findIndex(o=>o.value===String(v)); else this._value=String(v);}},
 innerHTML: {set(v) {if(v!=='') throw Error('适配器只支持清空'); this.children.forEach(c=>c.parentNode=null); this.children=[];}}
});
El.prototype.matches=function(sel) {return matches(this,sel);};
El.prototype.hasAttribute=function(k) {return Object.hasOwn(this.attrs,k);};
El.prototype.removeAttribute=function(k) {delete this.attrs[k];};
El.prototype.contains=function(el) {return el===this || this.descendants().includes(el);};
El.prototype.closest=function(sel) {for(var n=this;n;n=n.parentNode) if(matches(n,sel)) return n; return null;};
El.prototype.focus=function() {documentStub.activeElement=this;};
El.prototype.removeEventListener=function(t,fn) {this._listeners[t]=(this._listeners[t]||[]).filter(f=>f!==fn);};
globalThis.Event=class {constructor(type,opts) {this.type=type; Object.assign(this,opts);}};
El.prototype.addEventListener = function (t, fn) { (this._listeners[t] = this._listeners[t] || []).push(fn); };
El.prototype.dispatchEvent = function (ev) {
  if (typeof ev === 'string') ev = { type: ev };
  ev.target = this; ev._stopped = false;
  ev.stopPropagation = function () { ev._stopped = true; };
  ev.preventDefault = function () {};
  var node = this;
  while (node) {
    var ls = node._listeners && node._listeners[ev.type];
    if (ls) for (var i = 0; i < ls.length; i++) ls[i].call(node, ev);
    if (ev._stopped) break;
    node = node.parentNode;
  }
  return true;
};
El.prototype.click = function () { this.dispatchEvent({ type: 'click' }); };
El.prototype.descendants = function () {
  var out = [];
  (function walk(n) { n.children.forEach(function (c) { out.push(c); walk(c); }); })(this);
  return out;
};
El.prototype.querySelectorAll = function (sel) { return this.descendants().filter(function (n) { return matches(n, sel); }); };
El.prototype.querySelector = function (sel) { return this.querySelectorAll(sel)[0] || null; };

// 浏览器全局在 node 里不存在：桩统一挂到同名构造链上。
// 通用元素是 HTMLElement；select 额外是 HTMLSelectElement，且仍继承 El 的方法。
globalThis.Node = class {};
globalThis.Element = class extends Node {};
globalThis.HTMLElement = class extends Element {};
globalThis.HTMLSelectElement = class extends HTMLElement {};
globalThis.HTMLFormElement = class extends HTMLElement {};
globalThis.CustomEvent = class { constructor(type, init) { this.type = type; this.detail = init && init.detail; } };
Object.setPrototypeOf(El.prototype, HTMLElement.prototype);
Object.setPrototypeOf(HTMLSelectElement.prototype, El.prototype);

var docListeners = {};
var documentStub = {
  nodeName: '#document', _listeners: docListeners,
  body: new El('body'),
  createElement: function (t) { return new El(t); },
  getElementById: function () { return null; },
  addEventListener: function (t, fn) { (docListeners[t] = docListeners[t] || []).push(fn); },
  dispatchEvent: function () { return true; },
  querySelectorAll: function (sel) { return documentStub.body.querySelectorAll(sel); },
  querySelector: function (sel) { return documentStub.body.querySelector(sel); }
};
documentStub.children=[documentStub.body];
documentStub.body.parentNode = documentStub;
globalThis.document = documentStub;

globalThis.window = globalThis;
const fs = await import('node:fs'), vm = await import('node:vm');
const assets = %q;
vm.runInThisContext(fs.readFileSync(assets + '/_util.js', 'utf8'));
vm.runInThisContext(fs.readFileSync(assets + '/select.js', 'utf8'));
const m = window.WBUI.select;
const scope = documentStub.body;

// ---- 场景 1：展开 → 选择 → 关闭 ----
var changes = [];
var dd = m.create([['a', '选项A'], ['b', '选项B']], 'a', {
  key: 'core.button.value',
  onChange: function (v) { changes.push(v); }
});
scope.appendChild(dd.root);
var btn = dd.root.querySelector('.wbs-trigger');
btn.click();
var opened = dd.root.classList.contains('is-open');
var openAfterDoc = dd.root.classList.contains('is-open');   // document 监听若触发会立刻置 false
var itemB = dd.root.querySelectorAll('.wbs-option')[1];
itemB.click();
var closedAfter = !dd.root.classList.contains('is-open');

// ---- 场景 2：展开态跨 DOM 重建恢复（模拟 morph 整体替换）----
var dd2 = m.create([['a', '选项A'], ['b', '选项B']], 'b', { key: 'core.button.value' });
scope.appendChild(dd2.root);
dd2.root.querySelector('.wbs-trigger').click();
var keysBefore = m.openKeys(scope);
// 模拟 morph：旧节点被移除、增强阶段重建了一个全新节点（同 key）
dd2.root.parentNode.children.forEach(c=>c.parentNode=null); scope.children.length = 0;
var dd3 = m.create([['a', '选项A'], ['b', '选项B']], 'b', { key: 'core.button.value' });
scope.appendChild(dd3.root);
m.restoreOpen(scope, keysBefore);
var restoredOpen = dd3.root.classList.contains('is-open');

// ---- 场景 3：点击下拉外部（document 级监听）关闭 ----
documentStub.body.click();
var closedByDoc = !dd3.root.classList.contains('is-open');

// 程序赋值不提交；同值点选不再污染撤销栈；重复扫描保持单实例。
const assert = (await import('node:assert/strict')).default;
dd3.value='a';
assert.equal(dd3.root.querySelector('.wbs-value').textContent,'选项A');
assert.equal(WBUI.scan(scope).length,0);
assert.equal(scope.querySelectorAll('.wbs-trigger').length,1);

let count=0;
const keyboard=m.create([['a','A'],['b','B'],['c','C'],['z','Z']], 'a', {onChange(){count++;}});
scope.appendChild(keyboard.root);
const native=keyboard.root.querySelector('select');
native.options[1].disabled=true; native.options[2].hidden=true;
keyboard.trigger.click();
keyboard.trigger.dispatchEvent({type:'keydown',key:'ArrowDown'});
keyboard.trigger.dispatchEvent({type:'keydown',key:'Enter'});
assert.equal(keyboard.value,'z'); assert.equal(count,1);
assert.equal(keyboard.trigger.getAttribute('aria-expanded'),'false');
keyboard.trigger.click();
keyboard.trigger.dispatchEvent({type:'keydown',key:'Enter'});
assert.equal(count,1);
keyboard.trigger.click();
keyboard.trigger.dispatchEvent({type:'keydown',key:'Home'});
keyboard.trigger.dispatchEvent({type:'keydown',key:'Enter'});
assert.equal(keyboard.value,'a'); assert.equal(count,2);
keyboard.value='z'; assert.equal(count,2);
native.disabled=true; keyboard.sync(); keyboard.trigger.click();
assert.equal(keyboard.trigger.disabled,true);
assert.equal(keyboard.trigger.getAttribute('aria-expanded'),'false');

// ---- 场景 4：搜索过滤（显式开启 searchable:true 与 >=8 自动开启）----
assert.equal(dd.root.querySelector('.wbs-search'), null, '短下拉不出现搜索框');
const searchDD = m.create([
  ['', '（不使用）'],
  ['item.title', '当前卡片项 · title'],
  ['article.seoTitle', '文章 · seoTitle']
], '', { searchable: true, onChange() {} });
scope.appendChild(searchDD.root);
const sInput = searchDD.root.querySelector('.wbs-search');
assert.ok(sInput, 'searchable:true 应渲染 .wbs-search');
searchDD.trigger.click();
sInput.value = 'seotitle';
sInput.dispatchEvent({ type: 'input' });
let opts = searchDD.root.querySelectorAll('.wbs-option');
assert.equal(opts[0].hidden, true);
assert.equal(opts[1].hidden, true);
assert.equal(opts[2].hidden, false, '按英文 value 应命中 article.seoTitle');
assert.equal(searchDD.root.querySelector('.wbs-empty').hidden, true);
sInput.value = '卡片';
sInput.dispatchEvent({ type: 'input' });
assert.equal(opts[1].hidden, false, '按中文标签应命中当前卡片项 · title');
assert.equal(opts[2].hidden, true);
sInput.value = '不存在的词xyz';
sInput.dispatchEvent({ type: 'input' });
assert.equal(searchDD.root.querySelector('.wbs-empty').hidden, false, '无匹配时应显示空提示');
sInput.value = 'seotitle';
sInput.dispatchEvent({ type: 'input' });
sInput.dispatchEvent({ type: 'keydown', key: 'Enter' });
assert.equal(searchDD.value, 'article.seoTitle', '搜索后按 Enter 应选中首个匹配项');
assert.equal(searchDD.root.classList.contains('is-open'), false, 'Enter 选中后应关闭下拉');
assert.equal(sInput.value, '', '关闭后应清空搜索词');

const autoLong = m.create([['1','1'],['2','2'],['3','3'],['4','4']], '1');
scope.appendChild(autoLong.root);
assert.ok(autoLong.root.querySelector('.wbs-search'), '>=4 项默认自动开启搜索');

const forceOff = m.create([['1','1'],['2','2'],['3','3'],['4','4'],['5','5']], '1', { searchable: false });
scope.appendChild(forceOff.root);
assert.equal(forceOff.root.querySelector('.wbs-search'), null, 'searchable:false 在 >=4 项时应强制隐藏搜索');

const customThSmall = m.create([['1','1'],['2','2'],['3','3'],['4','4']], '1', { searchThreshold: 6 });
scope.appendChild(customThSmall.root);
assert.equal(customThSmall.root.querySelector('.wbs-search'), null, 'searchThreshold:6 时 4 项不应出现搜索');

const customThHit = m.create([['1','1'],['2','2'],['3','3'],['4','4'],['5','5'],['6','6']], '1', { searchThreshold: 6 });
scope.appendChild(customThHit.root);
assert.ok(customThHit.root.querySelector('.wbs-search'), 'searchThreshold:6 时 6 项应自动出现搜索');

console.log(JSON.stringify({
  opened: opened,
  openAfterDoc: openAfterDoc,
  itemValue: dd.value,
  changeCalls: changes,
  closedAfter: closedAfter,
  btnText: dd.root.querySelector('.wbs-value').textContent,
  keysBefore: keysBefore,
  restoredOpen: restoredOpen,
  recreatedNode: dd3.root !== dd2.root,
  closedByDoc: closedByDoc
}));
`
