package workflow_test

import (
	json "go_wp/pkg/jsonx"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/evanw/esbuild/pkg/api"
)

// wfCase 驱动脚本里一条断言的输出。
type wfCase struct {
	Name   string `json:"name"`
	Ok     bool   `json:"ok"`
	Reason string `json:"reason"`
}

// TestWorkflowRuntimeInNode 把 enhance.ts 真跑在 node 里。
//
// 为什么不干脆在 Go 里断言字符串：事件绑定、条件求值、hidden 的增减都发生在
// 浏览器里，只比对源码文本的话「规则生成了但点了没反应」这类错会全绿。
func TestWorkflowRuntimeInNode(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("没有 node：跳过工作流运行时的行为验证")
	}
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("无法定位用例文件路径")
	}
	src, err := os.ReadFile(filepath.Join(filepath.Dir(file), "enhance.ts"))
	if err != nil {
		t.Fatalf("读取 enhance.ts 失败: %v", err)
	}
	out := api.Transform(string(src), api.TransformOptions{
		Loader: api.LoaderTS,
		Format: api.FormatCommonJS,
		Target: api.ES2017,
	})
	if len(out.Errors) > 0 {
		t.Fatalf("enhance.ts 转译失败: %+v", out.Errors)
	}
	// 运行时没有模块导出：补一行让驱动能调到入口。
	code := string(out.Code) + "\nmodule.exports = { initWorkflows: initWorkflows };\n"
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "enhance.cjs"), []byte(code), 0o600); err != nil {
		t.Fatalf("写转译产物失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "driver.cjs"), []byte(wfDriverScript), 0o600); err != nil {
		t.Fatalf("写驱动脚本失败: %v", err)
	}
	raw, err := exec.Command(node, filepath.Join(dir, "driver.cjs")).Output()
	if err != nil {
		stderr := ""
		if ee, isExit := err.(*exec.ExitError); isExit {
			stderr = string(ee.Stderr)
		}
		t.Fatalf("node 执行工作流运行时失败: %v\n%s", err, stderr)
	}
	var cases []wfCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatalf("解析驱动输出失败: %v\n%s", err, raw)
	}
	if len(cases) < 12 {
		t.Fatalf("驱动应覆盖 12 条场景，实际 %d 条: %s", len(cases), raw)
	}
	for _, c := range cases {
		if !c.Ok {
			t.Errorf("%s: %s", c.Name, c.Reason)
			continue
		}
		t.Logf("✓ %s", c.Name)
	}
}

// TestWorkflowNativeWriteBrowser 从源码转译，避免生成资产滞后掩盖请求协议缺陷。
func TestWorkflowNativeWriteBrowser(t *testing.T) {
	if os.Getenv("GOWP_EDITOR_BROWSER") != "1" {
		t.Skip("设置 GOWP_EDITOR_BROWSER=1 使用独立 Chromium")
	}
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "../../.."))
	dir := t.TempDir()
	for name, source := range map[string]string{
		"workflow.js":    "pkg/builder/workflow/enhance.ts",
		"native-form.js": "pkg/view/ui/src/js/ui/native-form.ts",
		"request.js":     "pkg/view/ui/src/js/ui/request.ts",
	} {
		raw, err := os.ReadFile(filepath.Join(root, source))
		if os.Getenv("GOWP_WORKFLOW_HEAD_BASELINE") == "1" {
			raw, err = exec.Command("git", "show", "HEAD:"+source).Output()
		}
		if err != nil {
			t.Fatal(err)
		}
		result := api.Transform(string(raw), api.TransformOptions{Loader: api.LoaderTS, Target: api.ES2017})
		if len(result.Errors) != 0 {
			t.Fatalf("转译失败: %+v", result.Errors)
		}
		if err := os.WriteFile(filepath.Join(dir, name), result.Code, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("node", filepath.Join(root, "internal/module/workbench/inbound/fixtures/workflow_polish_browser.cjs"), "--source", dir)
	raw, err := cmd.CombinedOutput()
	t.Log(string(raw))
	if err != nil {
		t.Fatalf("真实访客表单工作流失败: %v", err)
	}
}

// wfDriverScript 在 node 里加载转译产物，用极简 DOM shim 驱动真实事件。
const wfDriverScript = `const m = require('./enhance.cjs');
const rows = [];
function check(name, fail) { rows.push({ name: name, ok: !fail, reason: fail || '' }); }
function eq(name, got, want) {
    const a = JSON.stringify(got), b = JSON.stringify(want);
    check(name, a === b ? '' : 'got ' + a + ' want ' + b);
}

// ---- 极简 DOM shim：只实现 enhance.ts 真正碰到的那几个接口 ----
class ClassList {
    constructor(el) { this.el = el; }
    tokens() { return String(this.el.attrs['class'] || '').split(/\s+/).filter(Boolean); }
    add(t) { const s = this.tokens(); if (s.indexOf(t) < 0) s.push(t); this.el.attrs['class'] = s.join(' '); }
    remove(t) { this.el.attrs['class'] = this.tokens().filter(x => x !== t).join(' '); }
    contains(t) { return this.tokens().indexOf(t) >= 0; }
}

class El {
    constructor(tag, attrs) {
        this.tagName = String(tag).toUpperCase();
        this.attrs = Object.assign({}, attrs || {});
        this.children = [];
        this.listeners = {};
        this.textContent = '';
        this.parentElement = null;
        this.previousElementSibling = null;
        this.classList = new ClassList(this);
        this.scrolled = false;
    }
    getAttribute(k) { return Object.prototype.hasOwnProperty.call(this.attrs, k) ? String(this.attrs[k]) : null; }
    setAttribute(k, v) { this.attrs[k] = String(v); }
    hasAttribute(k) { return Object.prototype.hasOwnProperty.call(this.attrs, k); }
    removeAttribute(k) { delete this.attrs[k]; }
    appendChild(child) {
        child.parentElement = this;
        const prev = this.children[this.children.length - 1];
        if (prev) child.previousElementSibling = prev;
        this.children.push(child);
        return child;
    }
    addEventListener(type, fn) { (this.listeners[type] = this.listeners[type] || []).push(fn); }
    dispatch(ev) { (this.listeners[ev.type] || []).slice().forEach(fn => fn(ev)); }
    closest(sel) {
        let n = this;
        while (n) { if (matches(n, sel)) return n; n = n.parentElement; }
        return null;
    }
    querySelectorAll(sel) {
        const out = [];
        const walk = el => { el.children.forEach(c => { if (matches(c, sel)) out.push(c); walk(c); }); };
        walk(this);
        return out;
    }
    scrollIntoView() { this.scrolled = true; }
}

function matches(el, sel) {
    let hit = /^([a-zA-Z]+)\[([\w-]+)\]$/.exec(sel);
    if (hit) return el.tagName === hit[1].toUpperCase() && el.hasAttribute(hit[2]);
    hit = /^\[([\w-]+)="([^"]*)"\]$/.exec(sel);
    if (hit) return el.getAttribute(hit[1]) === hit[2];
    hit = /^\.([\w-]+)$/.exec(sel);
    if (hit) return el.classList.contains(hit[1]);
    hit = /^([a-zA-Z]+)$/.exec(sel);
    if (hit) return el.tagName === hit[1].toUpperCase();
    return false;
}

function makeDoc() {
    const doc = {
        nodes: [],
        listeners: {},
        addEventListener(t, fn) { (this.listeners[t] = this.listeners[t] || []).push(fn); },
        dispatch(t, ev) { (this.listeners[t] || []).slice().forEach(fn => fn(ev)); },
        querySelectorAll(sel) { return doc.nodes.filter(n => matches(n, sel)); },
    };
    return doc;
}

function makeWindow() {
    return {
        innerWidth: 1200,
        listeners: {},
        addEventListener(t, fn) { (this.listeners[t] = this.listeners[t] || []).push(fn); },
        dispatch(t, ev) { (this.listeners[t] || []).slice().forEach(fn => fn(ev)); },
        matchMedia() { return { matches: false, addEventListener() {} }; },
    };
}

// scene 造一份干净的全局环境：每个场景互不干扰（脚本绑定是有状态的）。
function scene(search) {
    const doc = makeDoc();
    const win = makeWindow();
    const loc = { search: search || '', assigned: [], assign(u) { loc.assigned.push(u); } };
    globalThis.document = doc;
    globalThis.window = win;
    globalThis.location = loc;
    return { doc, win, loc };
}

function nodeEl(env, id, opts) {
    const el = new El('div', {});
    el.setAttribute('class', 'sky-c-' + id);
    const o = opts || {};
    if (o.target !== false) el.setAttribute('data-wb-wf-target', o.target || id);
    if (o.hidden) el.setAttribute('hidden', '');
    if (o.lazy) el.setAttribute('data-wb-wf-lazy', '1');
    env.doc.nodes.push(el);
    return el;
}

function scriptEl(env, nodeID, rules, opts) {
    const s = new El('script', { 'data-wb-wf': nodeID });
    const o = opts || {};
    if (o.preview) s.setAttribute('data-wb-wf-preview', '1');
    s.textContent = JSON.stringify({ rules: rules });
    env.doc.nodes.push(s);
    return s;
}

function clickEv() {
    return { type: 'click', defaultPrevented: false, button: 0, preventDefault() { this.defaultPrevented = true; } };
}

const sleep = ms => new Promise(r => setTimeout(r, ms));

(async () => {
    // 1. click 成立：显示目标、解除 hidden，并且拦掉默认跳转。
    {
        const env = scene('?mode=edit');
        const panel = nodeEl(env, 'panel', { hidden: true });
        const btn = nodeEl(env, 'btn');
        const script = scriptEl(env, 'btn', [{
            trigger: { type: 'click', block: true },
            when: { match: 'all', leaves: [{ source: 'url', key: 'mode', op: 'eq', value: 'edit' }] },
            actions: [{ type: 'show', target: 'panel' }],
        }]);
        script.previousElementSibling = btn;
        m.initWorkflows();
        const ev = clickEv();
        btn.dispatch(ev);
        check('click 条件成立时执行 show 并解除 hidden', panel.hasAttribute('hidden') ? '目标仍然 hidden' : '');
        check('click 条件成立且 block 时拦掉默认跳转', ev.defaultPrevented ? '' : 'defaultPrevented 仍是 false');
    }

    // 2. 条件不成立：不执行动作，也不拦默认跳转（否则作者链接变死链）。
    {
        const env = scene('?mode=view');
        const panel = nodeEl(env, 'panel', { hidden: true });
        const btn = nodeEl(env, 'btn');
        const script = scriptEl(env, 'btn', [{
            trigger: { type: 'click', block: true },
            when: { match: 'all', leaves: [{ source: 'url', key: 'mode', op: 'eq', value: 'edit' }] },
            actions: [{ type: 'show', target: 'panel' }],
        }]);
        script.previousElementSibling = btn;
        m.initWorkflows();
        const ev = clickEv();
        btn.dispatch(ev);
        check('条件不成立时不执行动作', panel.hasAttribute('hidden') ? '' : '目标被错误显示');
        check('条件不成立时不拦默认跳转', ev.defaultPrevented ? 'defaultPrevented 被错误置真' : '');
    }

    // 3. once：第二次点击不再执行。
    {
        const env = scene('');
        const panel = nodeEl(env, 'panel', { hidden: true });
        const btn = nodeEl(env, 'btn');
        const script = scriptEl(env, 'btn', [{
            trigger: { type: 'click' },
            actions: [{ type: 'show', target: 'panel' }],
            once: true,
        }]);
        script.previousElementSibling = btn;
        m.initWorkflows();
        btn.dispatch(clickEv());
        const firstShown = !panel.hasAttribute('hidden');
        panel.setAttribute('hidden', '');
        btn.dispatch(clickEv());
        check('once 规则只执行一次', firstShown && panel.hasAttribute('hidden') ? '' : '第二次点击又执行了');
    }

    // 4. goto 站内路径：拦掉默认跳转后自己导航。
    {
        const env = scene('');
        const btn = nodeEl(env, 'btn');
        const script = scriptEl(env, 'btn', [{
            trigger: { type: 'click', block: true },
            actions: [{ type: 'goto', value: '/thanks' }],
        }]);
        script.previousElementSibling = btn;
        m.initWorkflows();
        const ev = clickEv();
        btn.dispatch(ev);
        eq('goto 站内路径走 location.assign', env.loc.assigned, ['/thanks']);
        check('goto 拦掉默认跳转', ev.defaultPrevented ? '' : 'defaultPrevented 仍是 false');
    }

    // 5. 手改产物塞进 javascript: —— 运行时要再兜一次。
    {
        const env = scene('');
        const btn = nodeEl(env, 'btn');
        const script = scriptEl(env, 'btn', [{
            trigger: { type: 'click' },
            actions: [{ type: 'goto', value: ' javascript:alert(1)' }],
        }]);
        script.previousElementSibling = btn;
        m.initWorkflows();
        btn.dispatch(clickEv());
        eq('运行时兜底拦截 javascript: 伪协议', env.loc.assigned, []);
    }

    // 6. 原生表单 submit：提交时执行动作。
    {
        const env = scene('');
        const panel = nodeEl(env, 'panel', { hidden: true });
        const form = new El('form', {});
        form.setAttribute('class', 'sky-c-form1');
        form.setAttribute('data-wb-wf-target', 'form1');
        env.doc.nodes.push(form);
        const submitBtn = new El('button', {});
        submitBtn.setAttribute('class', 'sky-c-submit1');
        env.doc.nodes.push(submitBtn);
        form.appendChild(submitBtn);
        const script = scriptEl(env, 'form1', [{
            trigger: { type: 'submit', target: 'form1' },
            actions: [{ type: 'show', target: 'panel' }],
        }]);
        script.previousElementSibling = form;
        m.initWorkflows();
        form.dispatch({ type: 'submit', defaultPrevented: false, preventDefault() { this.defaultPrevented = true; } });
        check('原生表单 submit 触发动作', panel.hasAttribute('hidden') ? '目标仍然 hidden' : '');
    }

    // 7. field 条件读表单里的值。
    {
        const env = scene('');
        const panel = nodeEl(env, 'panel', { hidden: true });
        const form = new El('form', {});
        form.setAttribute('class', 'sky-c-form2');
        env.doc.nodes.push(form);
        const input = new El('input', { name: 'kind', type: 'text' });
        input.setAttribute('class', 'sky-c-input2');
        input.value = 'vip';
        env.doc.nodes.push(input);
        form.appendChild(input);
        const btn = new El('button', {});
        btn.setAttribute('class', 'sky-c-btn2');
        env.doc.nodes.push(btn);
        form.appendChild(btn);
        const script = scriptEl(env, 'btn2', [{
            trigger: { type: 'click' },
            when: { match: 'all', leaves: [{ source: 'field', key: 'kind', op: 'eq', value: 'vip' }] },
            actions: [{ type: 'show', target: 'panel' }],
        }]);
        script.previousElementSibling = btn;
        m.initWorkflows();
        btn.dispatch(clickEv());
        const withVip = !panel.hasAttribute('hidden');
        panel.setAttribute('hidden', '');
        input.value = 'basic';
        btn.dispatch(clickEv());
        check('field 条件按表单值求值', withVip && panel.hasAttribute('hidden') ? '' : '值变化后仍然执行或没执行');
    }

    // 8. 没有 IntersectionObserver 时 inview 退化为立即触发。
    {
        const env = scene('');
        const panel = nodeEl(env, 'panel', { hidden: true });
        const box = nodeEl(env, 'box');
        const script = scriptEl(env, 'box', [{
            trigger: { type: 'inview', value: '50' },
            actions: [{ type: 'show', target: 'panel' }],
        }]);
        script.previousElementSibling = box;
        check('全局没有 IntersectionObserver', typeof globalThis.IntersectionObserver === 'undefined' ? '' : '环境里有观察器');
        m.initWorkflows();
        check('inview 无观察器时退化为立即触发', panel.hasAttribute('hidden') ? '没有触发' : '');
    }

    // 9. load 目标：解除 hidden 与 lazy 标记。
    {
        const env = scene('');
        const deferred = nodeEl(env, 'deferred', { hidden: true, lazy: true });
        const script = scriptEl(env, 'loader', [{
            trigger: { type: 'load' },
            actions: [{ type: 'load', target: 'deferred' }],
        }]);
        script.previousElementSibling = nodeEl(env, 'loader');
        m.initWorkflows();
        check('load 动作解除 hidden', deferred.hasAttribute('hidden') ? '仍然 hidden' : '');
        check('load 动作摘掉 data-wb-wf-lazy', deferred.hasAttribute('data-wb-wf-lazy') ? '仍然带 lazy 标记' : '');
    }

    // 10. 预览产物：整套不执行（编辑器画布靠这个不吃 hide/load）。
    {
        const env = scene('');
        const panel = nodeEl(env, 'panel', { hidden: true });
        const script = scriptEl(env, 'btn', [{
            trigger: { type: 'load' },
            actions: [{ type: 'show', target: 'panel' }],
        }], { preview: true });
        script.previousElementSibling = nodeEl(env, 'btn');
        m.initWorkflows();
        check('带 data-wb-wf-preview 时整体不执行', panel.hasAttribute('hidden') ? '' : '预览态竟然执行了');
    }

    // 11. delay：按秒计时。
    {
        const env = scene('');
        const panel = nodeEl(env, 'panel', { hidden: true });
        const script = scriptEl(env, 'timer', [{
            trigger: { type: 'delay', value: '0.05' },
            actions: [{ type: 'show', target: 'panel' }],
        }]);
        script.previousElementSibling = nodeEl(env, 'timer');
        m.initWorkflows();
        const immediately = panel.hasAttribute('hidden');
        await sleep(140);
        check('delay 到点才执行', immediately && !panel.hasAttribute('hidden') ? '' : '立刻执行了或根本没执行');
    }

    // 12. resize：跨断点才触发（150ms 防抖）。
    {
        const env = scene('');
        const panel = nodeEl(env, 'panel', { hidden: true });
        const script = scriptEl(env, 'box', [{
            trigger: { type: 'resize' },
            actions: [{ type: 'show', target: 'panel' }],
        }]);
        script.previousElementSibling = nodeEl(env, 'box');
        m.initWorkflows();
        env.win.innerWidth = 500;
        env.win.dispatch('resize', { type: 'resize' });
        await sleep(260);
        check('resize 跨断点触发动作', panel.hasAttribute('hidden') ? '没有触发' : '');
    }

    process.stdout.write(JSON.stringify(rows));
})();
`
