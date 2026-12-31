const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

// 公共控件属主在 pkg/view/ui；测试留在应用侧，读取路径显式指向真实属主。
const UI_SRC = path.join(__dirname, '../../../../..', 'pkg/view/ui/assets/js/ui');

// 这里只验证原生请求与生命周期；HTML 解析、真实编码和交换由浏览器测试覆盖。
function env(attrs = {}, options = {}) {
    function node(values = {}) {
        const attributes = { ...values };
        return {
            textContent: '', hidden: false, isConnected: true,
            getAttribute: name => attributes[name] ?? null,
            hasAttribute: name => Object.hasOwn(attributes, name),
            setAttribute: (name, value) => { attributes[name] = String(value); },
            removeAttribute: name => { delete attributes[name]; },
            querySelector: () => null,
            querySelectorAll: () => [],
            closest: () => null,
            addEventListener() {}, append() {}, matches: () => false, dispatchEvent() {}, replaceChildren() {},
        };
    }
    const status = node(), form = node({ 'data-write': '', ...attrs });
    status.replaceChildren = child => { status.textContent = child?.textContent ?? ''; };
    const target = node();
    form.querySelector = selector => selector === '[data-write-status]' ? status : selector.includes('csrf_token') ? { value: 'csrf-token' } : null;
    const events = [], toasts = [], nav = [], listeners = {};
    form.dispatchEvent = event => events.push(event);
    const document = {
        baseURI: 'https://example.test/',
        createElement: () => ({ ...node(), content: { ...node(), firstElementChild: node(), children:[node()] } }),
        dispatchEvent: event => docEvents.push(event),
        addEventListener: (name, fn) => { listeners[name] = fn; },
        querySelector: selector => selector === '[data-request-progress]'
            ? node({'data-msg-error': '请求失败，请重试', 'data-msg-network': '网络异常，请求未送达'}) : null,
    };
    const docEvents = [], sends = [];
    const window = {
        addEventListener() {}, removeEventListener() {},
        WBUI: { toast: (text, options) => toasts.push({ text, options }) },
        location: { origin: 'https://example.test', assign: url => nav.push(url), reload: () => nav.push('reload') },
        WPSitePreview: { active: !!options.preview },
    };
    const context = vm.createContext({
        window, document, location: window.location, URL, URLSearchParams,
        Event, AbortController, clearTimeout, setTimeout: (fn, ms) => setTimeout(fn, ms).unref(),
        fetch(action, request) {
            return new Promise((resolve, reject) => sends.push({ action, request, resolve, reject }));
        },
        CustomEvent: class { constructor(type, options) { this.type = type; Object.assign(this, options); } },
    });
    const source = fs.readFileSync(path.join(UI_SRC, 'request.js'), 'utf8');
    vm.runInContext(source, context);
    const base = window.WBUI.writeBase;
    function start(options = {}) {
        const index = sends.length;
        const done = base.request({
            method:'POST', action:'/write', form, target, submitter:null, swap:'innerHTML',
            isCurrent: () => true, body:new URLSearchParams('title=keep'), ...options
        });
        return { done, ...sends[index] };
    }
    function finish(call, headers = {}) {
        call.resolve(new Response('<p>saved</p>', {headers: {'Content-Type':'text/html', ...headers}}));
        return call.done;
    }
    function error(call) {
        call.reject(new Error('private-network-detail'));
        return call.done;
    }
    return { base, form, target, status, events, docEvents, toasts, nav, listeners, window, document, node,
        sends, start, finish, error, reload: () => vm.runInContext(source, context) };
}
module.exports = { env };
