import { wbText } from '../editor/i18n.js';
// editor-app/index.ts — 应用宿主装配：把应用操作接到通用编辑器上。
//
// 工具（/static/js/editor/）只持通用机制；本文件提供端点、权限、业务面板与
// 保存/发布/冲突确认、媒体库、业务预设、商品选品。完整组件目录（palette /
// alignedRepeaters）由应用侧 generated-contracts.js 的唯一生成物注入。
import type { BusinessPreset } from '../../../../../pkg/builder/editor/src/js/editor/contracts.ts';
import type { InspectorContext } from '../../../../../pkg/builder/editor/src/js/editor/actions.ts';
import type { EditorInstance } from '../../../../../pkg/builder/editor/src/js/editor/instance.ts';
import './panel-requests.js';
import { getHost, getCSRFToken as csrfToken, csrfHeaders, morphHTML, configureHost, configureHostExtras, configureCatalog, initialDoc, meta } from '../editor/core.js';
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

function request(url: string, body: unknown): Promise<Record<string, unknown>> {
    return fetch(url, {
        method: 'POST', credentials: 'same-origin', redirect: 'error',
        headers: csrfHeaders({ 'Content-Type': 'application/json', Accept: 'application/json' }),
        body: JSON.stringify(body)
    }).then(function (response: Response): Promise<Record<string, unknown>> {
        var reader = window.WBUI && window.WBUI.writeBase;
        if (!reader) {
            var baseErr = new Error(wbText('wbBadResp', '服务返回了无法识别的结果，请重试。')) as Error & { status?: number };
            baseErr.status = response.status;
            return Promise.reject(baseErr);
        }
        return reader.readJSON(response).catch(function (): never {
            var parseErr = new Error(wbText('wbBadResp', '服务返回了无法识别的结果，请重试。')) as Error & { status?: number };
            parseErr.status = response.status;
            throw parseErr;
        }).then(function (result) {
            if (!response.ok || result.code !== 200) {
                var error = new Error(result.message || wbText('wbSaveFail', '操作失败，请重试。')) as Error & { status?: number; data?: unknown };
                error.status = response.status;
                error.data = result.data;
                throw error;
            }
            var data = result.data;
            if (data === undefined || data === null) return {};
            if (typeof data !== 'object' || Array.isArray(data)) {
                throw new Error(wbText('wbBadResp', '服务返回了无法识别的结果，请重试。'));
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
        summary.textContent = wbText('wbNewMenu', '新建菜单项');
        var body = document.createElement('div');
        body.className = 'wb-nav-new-body';
        var title = document.createElement('input');
        title.type = 'text'; title.setAttribute('data-wb-nav-field', 'title'); title.placeholder = wbText('wbMenuText', '菜单文字，如：关于我们');
        var path = document.createElement('input');
        path.type = 'text'; path.setAttribute('data-wb-nav-field', 'path'); path.placeholder = wbText('wbMenuURL', '链接，如 /about');
        var kind = document.createElement('select');
        kind.setAttribute('data-wb-nav-field', 'kind');
        ([['header', wbText('wbKindHeader', '页眉')], ['header_mobile', wbText('wbMobileHeader', '移动页眉')], ['footer', wbText('wbKindFooter', '页脚')], ['footer_mobile', wbText('wbMobileFooter', '移动页脚')]] as Array<[string, string]>).forEach(function (o: [string, string]) {
            var opt = document.createElement('option'); opt.value = o[0]; opt.textContent = o[1]; kind.appendChild(opt);
        });
        var msg = document.createElement('p'); msg.className = 'wb-hint'; msg.setAttribute('data-wb-nav-msg', ''); msg.setAttribute('role', 'status');
        var create = document.createElement('button');
        create.type = 'button'; create.className = 'wb-btn wb-btn-primary wb-btn-sm'; create.setAttribute('data-wb-nav-create', '');
        create.textContent = wbText('wbSelectNew', '创建并选用');
        body.append(title, path, kind, msg, create);
        details.append(summary, body);
        slot.appendChild(details);
    });
}

// 应用扩展方法：媒体库、修订历史、业务面板。
window.WBUI.morphHTML = morphHTML;
const editor = mount(Object.assign({}, mediaMethods, historyMethods, appPanelMethods));
const writerButton = document.querySelector<HTMLButtonElement>('#wb-ai-page');
const writerDialog = document.querySelector<HTMLDialogElement>('#wb-ai-draft');
if (writerButton && writerDialog) {
    let installed = false;
    writerButton.addEventListener('click', async () => {
        if (writerButton.disabled || writerDialog.open) return;
        if (!installed) {
            const finish = window.WBUI.busy(writerButton, {});
            try {
                // 使用当前画布的宿主与预览端口，避免独立模块再初始化一份编辑器。
                const url = window.WBUI.assetURL('/static/js/editor-app/page-writer.js');
                const writer: typeof import('./page-writer.js') = await import(url);
                if (!writerButton.isConnected || !writerDialog.isConnected) return;
                writer.installPageWriter(writerDialog, editor, csrfHeaders, meta.projectId, getHost().submitPreview);
                installed = true;
            } catch {
                if (writerButton.isConnected) window.WBUI.toast(writerDialog.dataset.error || '', { type: 'error' });
                return;
            } finally {
                finish();
            }
        }
        writerDialog.showModal();
    });
}
initTemplateEntitySwitcher(meta, csrfHeaders);
initPromoteTemplate(meta, request);
initInstanceActions(meta, request);
