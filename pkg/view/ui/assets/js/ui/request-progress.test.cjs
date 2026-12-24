const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const source = fs.readFileSync(path.join(__dirname, 'request-progress.js'), 'utf8');

function setup() {
    const listeners = {};
    const bar = {
        hidden: true,
        setAttribute(name) { assert.equal(name, 'hidden'); this.hidden = true; },
        removeAttribute(name) { assert.equal(name, 'hidden'); this.hidden = false; }
    };
    const document = {
        bar,
        querySelector(selector) { assert.equal(selector, '[data-request-progress]'); return this.bar; },
        addEventListener(type, fn) { (listeners[type] ||= []).push(fn); }
    };
    const window = { document, WBUI: { toast:assert.fail, busy:assert.fail } };
    const load = () => vm.runInNewContext(source, {window});
    const fire = name => listeners[name].forEach(fn => fn(new Event(name)));
    load();
    return {load, listeners, bar, document, start:()=>fire('wb:request-start'), end:()=>fire('wb:request-end')};
}

test('重复加载不重复登记进度条，不接管按钮或失败提示', () => {
    const { load, listeners, start, end } = setup();
    load();
    assert.deepEqual(Object.keys(listeners).sort(), ['wb:request-end','wb:request-start']);
    assert.equal(listeners['wb:request-start'].length, 1);
    assert.equal(listeners['wb:request-end'].length, 1);
    start(); end();
});

test('并发读写最后一次收尾才隐藏，多余收尾不造成负计数', () => {
    const { bar, start, end } = setup();
    end(); start(); start();
    assert.equal(bar.hidden, false);
    end();
    assert.equal(bar.hidden, false);
    end();
    assert.equal(bar.hidden, true);
});

test('没有进度节点不报错，后插入外壳仍生效', () => {
    const { bar, document, start, end } = setup();
    document.bar = null;
    start(); end();
    document.bar = bar;
    start();
    assert.equal(bar.hidden, false);
    end();
    assert.equal(bar.hidden, true);
});
