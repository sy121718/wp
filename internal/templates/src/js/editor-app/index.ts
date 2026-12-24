// editor-app/index.ts — 应用宿主装配：把应用操作接到通用编辑器上。
//
// 工具（/static/js/editor/）只持通用机制；本文件提供端点、权限、业务面板与
// 保存/发布/冲突确认、媒体库、业务预设、商品选品。完整组件目录（palette /
// alignedRepeaters）由应用侧 generated-contracts.js 的唯一生成物注入。
import type { BusinessPreset } from '../../../../../pkg/builder/editor/src/js/editor/contracts.ts';
import type { InspectorContext } from '../../../../../pkg/builder/editor/src/js/editor/actions.ts';
import type { EditorInstance } from '../../../../../pkg/builder/editor/src/js/editor/instance.ts';
import './panel-requests.js';
import { morphHTML, configureHost, configureHostExtras, configureCatalog, initialDoc, meta } from '../editor/core.js';
import { configureExperience } from '../editor/experience.js';
import { mount } from '../editor/index.js';
import { normalizeMediaURL } from '../editor/media-url.js';
import { createEditorHost } from './host.js';
import { paletteSpec, alignedRepeaters } from './generated-contracts.js';
import { openBusinessPreset } from './business-presets.js';
import { mediaMethods } from './methods/media.js';
import { historyMethods } from './methods/history.js';
import { appPanelMethods } from './methods/app-panels.js';
import { productBindingPanel } from './methods/controls/product.js';
import { addToCartPanel } from './methods/controls/addtocart.js';
import { initTemplateEntitySwitcher } from './entity-switcher.js';
import { initPromoteTemplate } from './promote-template.js';
import { initInstanceActions } from './instance-actions.js';

configureCatalog({ items: paletteSpec.items || {}, alignedRepeaters: alignedRepeaters });
configureExperience({
    siteTypes: ['nav', 'languages', 'breadcrumb', 'form', 'social_buttons', 'articleList', 'searchResults', 'globalref'],
    commerceTypes: ['product', 'productCard', 'productList', 'productSelector', 'addToCart', 'cartIcon', 'orderList', 'userForms', 'checkoutForm']
});

function csrfToken() {
    var m = document.querySelector('meta[name="csrf-token"]');
    if (m && m.getAttribute('content')) return m.getAttribute('content') as string;
    try { return sessionStorage.getItem('csrf_token') || ''; } catch (e) { return ''; }
}
function csrfHeaders(extra?: Record<string, string>): Record<string, string> {
    var h: Record<string, string> = extra || {};
    var t = csrfToken();
    if (t) h['X-CSRF-Token'] = t;
    return h;
}
function request(url: string, body: unknown): Promise<Record<string, unknown>> {
    return fetch(url, {
        method: 'POST', credentials: 'same-origin', redirect: 'error',
        headers: csrfHeaders({ 'Content-Type': 'application/json', Accept: 'application/json' }),
        body: JSON.stringify(body)
    }).then(function (response: Response): Promise<Record<string, unknown>> {
        var ct = (response.headers && typeof response.headers.get === 'function' ? response.headers.get('content-type') : '') || '';
        if (ct !== '' && ct.toLowerCase().indexOf('application/json') === -1) {
            var typeErr = new Error('服务返回了无法识别的结果，请重试。') as Error & { status?: number };
            typeErr.status = response.status;
            return Promise.reject(typeErr);
        }
        return response.json().catch(function (): never {
            var parseErr = new Error('服务返回了无法识别的结果，请重试。') as Error & { status?: number };
            parseErr.status = response.status;
            throw parseErr;
        }).then(function (raw: unknown) {
            if (!raw || typeof raw !== 'object' || Array.isArray(raw)) {
                var badErr = new Error('服务返回了无法识别的结果，请重试。') as Error & { status?: number };
                badErr.status = response.status;
                throw badErr;
            }
            var result = raw as Record<string, unknown>;
            var code = result['code'];
            if (typeof code !== 'number' || !response.ok || code >= 400 || (response.status >= 400 && code < 400)) {
                var message = typeof result['message'] === 'string' && result['message'] ? result['message'] : '操作失败，请重试。';
                var error = new Error(message) as Error & { status?: number; data?: unknown };
                error.status = response.status;
                error.data = result['data'];
                throw error;
            }
            var data = result['data'];
            if (data === undefined || data === null) return {};
            if (typeof data !== 'object' || Array.isArray(data)) {
                throw new Error('服务返回了无法识别的结果，请重试。');
            }
            return data as Record<string, unknown>;
        });
    });
}
function normalizeMedia(value: unknown): string {
    var url = normalizeMediaURL(value as string | null | undefined, String(meta.mediaBaseUrl || ''));
    if (url) return url;
    var cache: Array<{ id: unknown; url: string }> = ((mediaMethods as unknown) as { _mediaCache?: Array<{ id: unknown; url: string }> })._mediaCache || [];
    if (/^\d+$/.test(String(value))) {
        for (var i = 0; i < cache.length; i++) {
            if (String(cache[i].id) === String(value)) return normalizeMediaURL(cache[i].url, String(meta.mediaBaseUrl || ''));
        }
        return '';
    }
    return '';
}

// 画布脏态离开守卫：未保存时阻止浏览器直接关闭/刷新页面。
window.addEventListener('beforeunload', function (event: BeforeUnloadEvent) {
    var wb = (window as unknown as { __wb?: { saveState?: string } }).__wb;
    if (wb && wb.saveState === 'dirty') {
        event.preventDefault();
        event.returnValue = '';
    }
});

configureHost(createEditorHost({
    meta: meta, request: request, csrfHeaders: csrfHeaders, csrfToken: csrfToken,
    normalizeMedia: normalizeMedia,
    currentDoc: function () { return (window.__wb && window.__wb.doc) || initialDoc; },
    openBusinessPreset: function (wb: EditorInstance, preset: BusinessPreset) {
        return openBusinessPreset(wb, preset, meta);
    }
}));
configureHostExtras({
    inspectorExtras: function (ctx: InspectorContext) {
        if (ctx.node.type === 'core.productSelector') productBindingPanel(ctx);
        if (ctx.node.type === 'core.addToCart') addToCartPanel(ctx);
        renderNavExtra(ctx);
    }
});

function renderNavExtra(ctx: InspectorContext) {
    ctx.panel.querySelectorAll('[data-wb-host-extra]').forEach(function (slot: Element) {
        var key = slot.getAttribute('data-wb-host-extra') || '';
        var details = document.createElement('details');
        details.className = 'wb-nav-new';
        details.setAttribute('data-wb-nav-new', key);
        var summary = document.createElement('summary');
        summary.className = 'wb-btn wb-btn-sm wb-btn-secondary';
        summary.textContent = '新建菜单项';
        var body = document.createElement('div');
        body.className = 'wb-nav-new-body';
        var title = document.createElement('input');
        title.type = 'text'; title.setAttribute('data-wb-nav-field', 'title'); title.placeholder = '菜单文字，如：关于我们';
        var path = document.createElement('input');
        path.type = 'text'; path.setAttribute('data-wb-nav-field', 'path'); path.placeholder = '链接，如 /about';
        var kind = document.createElement('select');
        kind.setAttribute('data-wb-nav-field', 'kind');
        ([['header', '页眉'], ['header_mobile', '移动页眉'], ['footer', '页脚'], ['footer_mobile', '移动页脚']] as Array<[string, string]>).forEach(function (o: [string, string]) {
            var opt = document.createElement('option'); opt.value = o[0]; opt.textContent = o[1]; kind.appendChild(opt);
        });
        var msg = document.createElement('p'); msg.className = 'wb-hint'; msg.setAttribute('data-wb-nav-msg', ''); msg.setAttribute('role', 'status');
        var create = document.createElement('button');
        create.type = 'button'; create.className = 'wb-btn wb-btn-primary wb-btn-sm'; create.setAttribute('data-wb-nav-create', '');
        create.textContent = '创建并选用';
        body.append(title, path, kind, msg, create);
        details.append(summary, body);
        slot.appendChild(details);
    });
}

// 应用扩展方法：媒体库、修订历史、业务面板。
window.WBUI.morphHTML = morphHTML;
mount(Object.assign({}, mediaMethods, historyMethods, appPanelMethods));
initTemplateEntitySwitcher(meta, csrfHeaders);
initPromoteTemplate(meta, request);
initInstanceActions(meta, request);
