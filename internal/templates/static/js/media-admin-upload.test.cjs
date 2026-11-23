const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

// 只加载真实 media-admin.js，不引 jsdom：上传回执是「HTTP 状态 + code + data.id」
// 三件事的判定，用最小 DOM 桩就足以观察；真实浏览器行为由 media-admin-browser.test.cjs 覆盖。
const SRC = fs.readFileSync(path.join(__dirname, 'ui/media_upload.js'), 'utf8');

function element() {
    const listeners = {};
    const node = {
        children: [],
        listeners,
        dataset: {},
        style: {},
        classList: { toggle() {}, add() {}, remove() {}, contains() { return false; } },
        value: '',
        textContent: '',
        innerHTML: '',
        hidden: false,
        disabled: false,
        checked: false,
        files: null,
        setAttribute() {},
        getAttribute() { return null; },
        removeAttribute() {},
        addEventListener(key, fn) { (listeners[key] = listeners[key] || []).push(fn); },
        appendChild(child) { this.children.push(child); return child; },
        replaceChildren() { this.children = []; },
        querySelector() { return element(); },
        querySelectorAll() { return []; },
        closest() { return element(); },
        select() {},
        click() {},
        focus() {},
    };
    return node;
}

// 载入脚本并等待启动完成；fetch 由每个用例注入，记录请求体以便断言路径与表单。
function boot(receiptFor) {
    const byId = new Map();
    const getById = id => {
        if (!byId.has(id)) byId.set(id, element());
        return byId.get(id);
    };
    const requests = [];
    const document = {
        readyState: 'complete',
        getElementById: getById,
        createElement: () => element(),
        querySelector: () => element(),
        querySelectorAll: () => [],
        addEventListener() {},
    };
    const lib = {
        api: () => Promise.resolve([]),
        list: () => Promise.resolve({ list: [], total: 0 }),
        apiHeaders: extra => extra || {},
        thumbUrl: () => '',
        typeLabel: v => v,
        formatSize: v => String(v),
        formatTime: v => String(v),
        parseExtra: () => ({}),
        filterTree: nodes => nodes,
        renderTree() {},
    };
    const context = {
        window: { MediaLib: lib, alert() {} },
        document,
        FormData,
        File,
        Array,
        Promise,
        setTimeout,
        clearTimeout,
        console,
        fetch: async (url, init) => {
            requests.push({ url, init });
            return receiptFor(url, init);
        },
    };
    context.window.window = context.window;
    vm.runInNewContext(SRC, context);
    return { getById, requests, context };
}

async function uploadOne(booted, fileName) {
    const input = booted.getById('ml-file-input');
    input.files = [new File(['内容'], fileName, { type: 'image/png' })];
    input.listeners.change[0]();
    // uploadFiles 是 async：让 fetch 与 await r.json() 的微任务跑完。
    for (let i = 0; i < 10; i++) await new Promise(resolve => setImmediate(resolve));
    const list = booted.getById('ml-upload-list');
    return list.children[list.children.length - 1];
}

test('上传成功回执：HTTP 200 + code=200 + data.id 才算完成', async () => {
    const booted = boot(() => ({ ok: true, json: async () => ({ code: 200, message: '操作成功', data: { id: 88 } }) }));
    const row = await uploadOne(booted, 'pic.png');
    assert.equal(booted.requests[0].url, '/api/media/upload');
    assert.equal(booted.requests[0].init.method, 'POST');
    assert.ok(row, '必须为每个文件登记一行回执');
    assert.match(row.textContent, /上传完成/, `成功回执不得显示失败：${row.textContent}`);
});

test('HTTP 200 但 code 非 200：不得显示上传完成', async () => {
    // 曾经的缺陷形态：成功响应被当成失败显示「上传失败：操作成功」。
    const booted = boot(() => ({ ok: true, json: async () => ({ code: 500, message: '操作成功' }) }));
    const row = await uploadOne(booted, 'pic.png');
    assert.match(row.textContent, /上传失败/);
    assert.doesNotMatch(row.textContent, /上传完成/);
});

test('code=200 但缺 data.id：不得算成功', async () => {
    const booted = boot(() => ({ ok: true, json: async () => ({ code: 200, message: '操作成功', data: {} }) }));
    const row = await uploadOne(booted, 'pic.png');
    assert.match(row.textContent, /上传失败：未收到附件记录/);
});

test('HTTP 非 200：显示失败且带服务端 message', async () => {
    const booted = boot(() => ({ ok: false, json: async () => ({ code: 413, message: '上传超过限制' }) }));
    const row = await uploadOne(booted, 'big.png');
    assert.match(row.textContent, /上传失败：上传超过限制/);
});
