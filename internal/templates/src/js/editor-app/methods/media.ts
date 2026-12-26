import { wbText, wbFormat } from '../../editor/i18n.js';
// editor-app/methods/media.ts — 媒体库选择器（应用端点：分类树 / 列表 / 上传）。
// 方法以 `this` 互调，由 index.ts 用 Object.assign 合并为同一个 workbench 实例。
import { showPanelMessage, meta, csrfHeaders } from '../../editor/core.js';
import { normalizeMediaURL } from '../../editor/media-url.js';
import type { EditorInstance } from '../../../../../../pkg/builder/editor/src/js/editor/instance.ts';

export type MediaAsset = import('../../ui/browser-contracts.generated.d.ts').AttachmentResp;
export type MediaTreeNode = import('../../ui/browser-contracts.generated.d.ts').CategoryTreeNode;
type MediaList = import('../../ui/browser-contracts.generated.d.ts').MediaListResp;

/** 媒体库公共渲染（window.MediaLib，由 media-lib.js 注册）。 */
interface MediaLibApi {
    filterTree(nodes: MediaTreeNode[], keyword: string): MediaTreeNode[];
    renderTree(container: HTMLUListElement, tree: MediaTreeNode[], opts: MediaTreeRenderOptions): void;
}

/** 分类树渲染选项。 */
interface MediaTreeRenderOptions {
    selectedId: number;
    collapsed: Record<string, boolean>;
    onToggle(id: number, caret: HTMLButtonElement): void;
    onSelect(id: number): void;
}

/** 选中媒体后的回调：完整地址、id 字符串与原始附件对象。 */
type MediaPickHandler = (url: string, id: string, item: MediaAsset) => void;

/** 多选确认后的回调：按选择顺序回传地址与被选附件对象。 */
type MediaMultiPickHandler = (urls: string[], items: MediaAsset[]) => void;

declare global {
    interface Window {
        /** 媒体库公共渲染，可能尚未加载。 */
        MediaLib?: MediaLibApi;
    }
}

/**
 * 媒体库方法在通用实例上追加的成员。
 *
 * 通用实例只把 initMediaPicker / loadMediaList 声明为可选扩展点；媒体弹窗的
 * 其余方法与内部状态只在应用宿主里使用，故在本层补齐它们的签名（必需）。
 */
interface MediaEditor extends EditorInstance {
    initMediaPicker(): void;
    loadMediaList(): void;
    loadMediaTree(): void;
    renderMediaTree(): void;
    closeMediaPicker(): void;
    openMediaPicker(onPick: MediaPickHandler | null): void;
    openMediaPickerMulti(onPick: MediaMultiPickHandler): void;
    toggleMediaPicked(cell: HTMLElement, item: MediaAsset, imageURL: string): void;
    syncMediaPickBar(): void;
    confirmMediaPick(): void;
    resolveAssetUrl(assetIdOrUrl: string): string;
    uploadMedia(file: File): void;

    _mediaPickTarget: MediaPickHandler | null;
    _mediaMultiPickTarget: MediaMultiPickHandler | null;
    _mediaMulti: boolean;
    _mediaPicked: Map<string, MediaAsset>;
    _mediaCache: MediaAsset[] | null;
    _mediaCategory: number;
    _mediaSearch: string;
    _mediaTree: MediaTreeNode[];
    _mediaCollapsed?: Record<string, boolean>;
    _mediaReq?: number;
}

/** 把任意值收成按字符串键读取的对象视图；不是对象时返回 null。 */
/** 文本取出的工具：只接受字符串，其余按空串（协议字段都是字符串）。 */
function textOf(value: unknown): string {
    return typeof value === 'string' ? value : '';
}

/**
 * isUploadableImage 只按文件名的扩展名判定（媒体库会用 magic bytes 再校验一次）。
 * WebP 显式列入：采集包的真图大量是 WebP，旧 accept 过滤会把它挡在门外。
 */
export function isUploadableImage(file: File): boolean {
    return /\.(jpe?g|png|gif|webp)$/i.test(file.name) || /^image\//.test(file.type);
}

/** 设置媒体弹窗初始状态与事件；由编辑器 init 调用。 */
export const mediaMethods = {
    // initMediaPicker 绑定媒体弹层（关闭/遮罩/上传/搜索），由编辑器 init 调用。
    initMediaPicker() {
        var self = this;
        var close = document.getElementById('wb-media-close');
        if (close) close.addEventListener('click', function () { self.closeMediaPicker(); });
        var search = document.getElementById('wb-media-search');
        var timer: number | undefined;
        if (search instanceof HTMLInputElement) {
            // 收窄后另存 const：闭包里继续读到非空的输入框类型。
            const searchInput = search;
            searchInput.addEventListener('input', function () {
                if (timer !== undefined) clearTimeout(timer);
                timer = setTimeout(function () {
                    self._mediaSearch = searchInput.value.trim();
                    self.loadMediaList();
                }, 300);
            });
        }
        var treeSearch = document.getElementById('wb-media-tree-search');
        if (treeSearch) treeSearch.addEventListener('input', function () { self.renderMediaTree(); });
        var mask = document.querySelector('#wb-media-modal .wb-media-mask');
        if (mask) mask.addEventListener('click', function () { self.closeMediaPicker(); });
        var uploadBtn = document.getElementById('wb-media-upload-btn');
        var uploadInput = document.getElementById('wb-media-upload-input');
        if (uploadBtn && uploadInput instanceof HTMLInputElement) {
            var input = uploadInput;
            uploadBtn.addEventListener('click', function () { input.click(); });
            input.addEventListener('change', function () {
                if (input.files && input.files[0]) self.uploadMedia(input.files[0]);
                input.value = '';
            });
        }
    },

    // ---------------- 媒体库选择器 ----------------
    _mediaPickTarget: null,
    _mediaMultiPickTarget: null,
    _mediaMulti: false,
    _mediaPicked: new Map(),
    _mediaCache: null,
    _mediaCategory: 0,   // 媒体弹窗当前分类筛选（0=全部）
    _mediaSearch: '',    // 媒体弹窗名称搜索
    _mediaTree: [],
    resolveAssetUrl(assetIdOrUrl: string) {
        if (!assetIdOrUrl) return '';
        var normalized = normalizeMediaURL(assetIdOrUrl, meta.mediaBaseUrl || '');
        if (normalized && !/^\d+$/.test(String(assetIdOrUrl))) return normalized;
        var list = this._mediaCache || [];
        for (var i = 0; i < list.length; i++) {
            if (String(list[i].id) === String(assetIdOrUrl)) return normalizeMediaURL(list[i].url, meta.mediaBaseUrl || '');
        }
        return '';
    },
    openMediaPicker(onPick: MediaPickHandler | null) {
        // 单选入口先把上一次多选的状态收干净：底部选择条是动态插入的，
        // 若不清，下一次单选的弹窗底部会挂着上一次的「加入选择」。
        this._mediaMulti = false;
        this._mediaMultiPickTarget = null;
        this._mediaPicked = new Map();
        this._mediaPickTarget = onPick;
        var modal = document.getElementById('wb-media-modal');
        if (!modal) return;
        modal.hidden = false;
        this.loadMediaTree();
        this.loadMediaList();
        this.syncMediaPickBar();
    },
    // openMediaPickerMulti 多选：同一个弹窗，点格子是切换选中而不是回填关闭。
    openMediaPickerMulti(onPick: MediaMultiPickHandler) {
        this.openMediaPicker(null);
        this._mediaMulti = true;
        this._mediaMultiPickTarget = onPick;
        this._mediaPicked = new Map();
        this.syncMediaPickBar();
    },
    // 多选模式下点格子：切换该张的选中态，不关窗。
    toggleMediaPicked(cell: HTMLElement, item: MediaAsset, imageURL: string) {
        var key = String(item.id);
        item.url = imageURL;
        if (this._mediaPicked.has(key)) {
            this._mediaPicked.delete(key);
            cell.classList.remove('is-picked');
        } else {
            this._mediaPicked.set(key, item);
            cell.classList.add('is-picked');
        }
        this.syncMediaPickBar();
    },
    // 底部选择条：只在多选模式下存在，动态插进面板末尾（不改 layout.html，避免与并行改动冲突）。
    syncMediaPickBar() {
        var panel = document.querySelector('#wb-media-modal .wb-media-panel');
        if (!panel) return;
        var bar = panel.querySelector('.wb-media-pickbar') as HTMLElement | null;
        if (!this._mediaMulti) {
            if (bar) bar.remove();
            return;
        }
        var self = this;
        if (!bar) {
            bar = document.createElement('div');
            bar.className = 'wb-media-pickbar';
            var count = document.createElement('span');
            count.className = 'wb-media-pickcount';
            var spacer = document.createElement('span');
            spacer.className = 'wb-flex-spacer';
            var cancel = document.createElement('button');
            cancel.type = 'button'; cancel.className = 'wb-btn wb-btn-secondary wb-btn-sm';
            cancel.textContent = wbText('uiActCancel', '取消');
            cancel.addEventListener('click', function () { self.closeMediaPicker(); });
            var ok = document.createElement('button');
            ok.type = 'button'; ok.className = 'wb-btn wb-btn-primary wb-btn-sm';
            ok.textContent = wbText('wbAddSelection', '加入选择');
            ok.addEventListener('click', function () { self.confirmMediaPick(); });
            bar.append(count, spacer, cancel, ok);
            panel.appendChild(bar);
        }
        var label = bar.querySelector('.wb-media-pickcount');
        if (label) {
            label.textContent = this._mediaPicked.size
                ? wbFormat(wbText('wbImageCount', '已选 {count} 张'), { count: this._mediaPicked.size })
                : wbText('wbPickImages', '点选要加入的图片');
        }
        var confirm = bar.querySelector('.wb-btn-primary') as HTMLButtonElement | null;
        if (confirm) confirm.disabled = this._mediaPicked.size === 0;
    },
    // 加入选择：先取快照再关窗（关窗会清空选中集），空选不回调。
    confirmMediaPick() {
        var pick = this._mediaMultiPickTarget;
        var picked = Array.from(this._mediaPicked.values());
        this.closeMediaPicker();
        if (!pick || !picked.length) return;
        var urls: string[] = [];
        picked.forEach(function (it) { if (it.url) urls.push(it.url); });
        pick(urls, picked);
    },
    // 媒体弹窗：加载分类树（左栏，复用 MediaLib 渲染；可搜索过滤）。
    loadMediaTree() {
        var self = this;
        const path = '/api/media/category/tree';
        type TreeEndpoint = WPBrowserEndpoints[`GET ${typeof path}`];
        fetch(path, { credentials: 'same-origin', redirect: 'error', headers: { Accept: 'application/json' } })
            .then(function (r) {
                var reader = window.WBUI && window.WBUI.writeBase;
                if (!r.ok || !reader) return Promise.resolve(null);
                return reader.readJSON(r).catch(function () { return null; });
            })
            .then(function (env) {
                if (!env || env.code !== 200) return;
                var data: TreeEndpoint['data'] = Array.isArray(env.data) ? (env.data as MediaTreeNode[]) : null;
                self._mediaTree = data || [];
                self.renderMediaTree();
            })
            .catch(function () { /* 树加载失败不阻塞网格 */ });
    },
    renderMediaTree() {
        var self = this;
        var box = document.getElementById('wb-media-tree-list');
        if (!box) return;
        var lib = window.MediaLib;
        if (!lib) return;
        var search = document.getElementById('wb-media-tree-search');
        var kw = (search instanceof HTMLInputElement ? search.value : '').trim().toLowerCase();
        var tree = lib.filterTree(this._mediaTree, kw);
        box.innerHTML = '';
        // 「全部」根节点。
        var all = document.createElement('div');
        all.className = 'wb-media-tree-node' + (this._mediaCategory === 0 ? ' is-selected' : '');
        all.textContent = wbText('wbCtl104', '全部');
        all.addEventListener('click', function () {
            self._mediaCategory = 0;
            self.renderMediaTree();
            self.loadMediaList();
        });
        box.appendChild(all);
        var ul = document.createElement('ul');
        ul.className = 'wb-media-tree-children';
        var collapsed = this._mediaCollapsed || (this._mediaCollapsed = {});
        lib.renderTree(ul, tree, {
            selectedId: this._mediaCategory,
            collapsed: collapsed,
            onToggle: function (id: number, caret: HTMLButtonElement) {
                collapsed[id] = !collapsed[id];
                caret.classList.toggle('is-collapsed', collapsed[id]);
                var sub = caret.parentElement ? caret.parentElement.nextElementSibling : null;
                if (sub) sub.classList.toggle('is-collapsed', collapsed[id]);
            },
            onSelect: function (id: number) {
                self._mediaCategory = id;
                self.renderMediaTree();
                self.loadMediaList();
            }
        });
        box.appendChild(ul);
    },
    closeMediaPicker() {
        var modal = document.getElementById('wb-media-modal');
        if (modal) modal.hidden = true;
        this._mediaPickTarget = null;
        this._mediaMulti = false;
        this._mediaMultiPickTarget = null;
        this._mediaPicked = new Map();
        this.syncMediaPickBar();   // _mediaMulti 已复位，这一步会把动态选择条摘掉
    },
    loadMediaList() {
        var gridNode = document.getElementById('wb-media-grid');
        if (!gridNode) return;
        // 收窄后另存 const：Promise 闭包里仍是非空元素。
        const grid = gridNode;
        var self = this;
        if (!grid.firstChild) showPanelMessage(grid, wbText('wbCommonLoading', '加载中…')); // 已有内容时保留旧 DOM：容器高度不归零，滚动位置不会被钳回顶部
        var seq = (self._mediaReq = (self._mediaReq || 0) + 1);
        const path = '/api/media/list';
        type ListEndpoint = WPBrowserEndpoints[`GET ${typeof path}`];
        var input: ListEndpoint['input'] = { page: `${BigInt(1)}`, limit: `${BigInt(120)}` };
        if (self._mediaCategory > 0 && Number.isSafeInteger(self._mediaCategory)) {
            input.category_id = `${BigInt(self._mediaCategory)}`;
        }
        if (self._mediaSearch) input.search = self._mediaSearch;
        var qs = new URLSearchParams(input).toString();
        fetch(path + '?' + qs, { credentials: 'same-origin', redirect: 'error', headers: { Accept: 'application/json' } })
            .then(function (r) {
                var reader = window.WBUI && window.WBUI.writeBase;
                if (!r.ok || !reader) { throw new Error('HTTP ' + r.status); }
                return reader.readJSON(r);
            })
            .then(function (env) {
                if (seq !== self._mediaReq) return;
                if (env.code !== 200) throw new Error('bad code');
                var data = env.data && typeof env.data === 'object' && !Array.isArray(env.data)
                    ? (env.data as Record<string, unknown>)
                    : null;
                grid.innerHTML = '';
                var list = data && Array.isArray(data['list']) ? (data['list'] as MediaAsset[]) : [];
                self._mediaCache = list;
                if (!list.length) {
                    showPanelMessage(grid, wbText('wbNoMedia', '媒体库为空，点右上「上传图片」'));
                    return;
                }
                list.forEach(function (item: MediaAsset) {
                    var imageURL = normalizeMediaURL(item.url, meta.mediaBaseUrl || '');
                    item.url = imageURL;
                    if (!imageURL) return;
                    var cell = document.createElement('button');
                    cell.type = 'button'; cell.className = 'wb-media-cell'; cell.title = item.file_name || '';
                    // 图片显示缩略图；非图片显示类型角标（视频/文档等）。
                    var isImg = /^image\//.test(item.mime_type || '') || item.file_type === 'image';
                    if (isImg) {
                        var img = document.createElement('img'); img.src = imageURL; img.alt = item.file_name || '';
                        cell.appendChild(img);
                    } else {
                        var badge = document.createElement('span'); badge.className = 'wb-media-cell-badge';
                        var typeLabels: Record<string, string> = { video: wbText('wbCtl057', '视频'), document: wbText('wbDocument', '文档'), other: wbText('wbCtl059', '文件') };
                        var fileType = textOf(item.file_type);
                        badge.textContent = typeLabels[fileType] || wbText('wbCtl059', '文件');
                        cell.appendChild(badge);
                    }
                    var cap = document.createElement('span'); cap.textContent = item.file_name || ''; cell.appendChild(cap);
                    // 重新拉列表时要还原选中态：多选集合按 id 记，滚动/换分类回来仍是选中的。
                    if (self._mediaMulti && self._mediaPicked.has(String(item.id))) cell.classList.add('is-picked');
                    cell.addEventListener('click', function () {
                        if (self._mediaMulti) { self.toggleMediaPicked(cell, item, imageURL); return; }
                        if (self._mediaPickTarget) self._mediaPickTarget(imageURL, String(item.id), item);
                        self.closeMediaPicker();
                    });
                    grid.appendChild(cell);
                });
            })
            .catch(function () { if (seq === self._mediaReq) showPanelMessage(grid, wbText('wbLoadFailed', '加载失败')); });
    },
    uploadMedia(file: File) {
        if (!file) return;
        var self = this;
        // 客户端只做格式/类型拦截：WebP 由媒体库解码转 JPEG 变体，
        // 其余非图片文件按媒体库白名单处理，错误信息不泄漏服务端内部原文。
        if (!isUploadableImage(file)) { window.WBUI.alert(wbText('wbImageTypes', '仅支持 JPG/PNG/GIF/WebP 图片'), { title: wbText('wbUploadFail', '上传失败') }); return; }
        const path = '/api/media/upload';
        type UploadEndpoint = WPBrowserEndpoints[`POST ${typeof path}`];
        var payload = { file: file } satisfies UploadEndpoint['input'];
        var form = new FormData();
        form.append('file', payload.file);
        fetch(path, { method: 'POST', credentials: 'same-origin', redirect: 'error', headers: csrfHeaders({ Accept: 'application/json' }), body: form })
            .then(function (r) {
                var reader = window.WBUI && window.WBUI.writeBase;
                if (!reader) throw new Error(wbText('wbUploadRetry', '上传失败，请稍后重试'));
                return reader.readJSON(r).then(function (env) { return { ok: r.ok, env: env }; });
            })
            .then(function (result) {
                if (!result.ok || result.env.code !== 200) {
                    window.WBUI.alert(result.env.message || wbText('wbUploadFail', '上传失败'), { title: wbText('wbUploadFail', '上传失败') });
                    return;
                }
                var item = result.env.data && typeof result.env.data === 'object' && !Array.isArray(result.env.data)
                    ? (result.env.data as MediaAsset)
                    : null;
                var imageURL = normalizeMediaURL(item?.url, meta.mediaBaseUrl || '');
                if (!item || !imageURL) { window.WBUI.alert(wbText('wbUploadNoURL', '上传响应缺少有效的完整媒体地址'), { title: wbText('wbUploadFail', '上传失败') }); return; }
                item.url = imageURL;
                // 多选模式：上传完直接算作已选，弹窗留着继续挑（一次传一批是常态）。
                if (self._mediaMulti) {
                    self._mediaPicked.set(String(item.id || ''), item);
                    self.syncMediaPickBar();
                    self.loadMediaList();
                    return;
                }
                // 对齐 WP：上传完成即回填当前字段并关闭弹窗（不再要求用户再点一次）。
                if (self._mediaPickTarget) {
                    var pick = self._mediaPickTarget;
                    self._mediaPickTarget = null;
                    self.closeMediaPicker();
                    pick(imageURL, String(item.id || ''), item);
                    return;
                }
                self.loadMediaList();
            })
            .catch(function () { window.WBUI.alert(wbText('wbUploadNet', '上传失败，请检查网络后重试'), { title: wbText('wbUploadFail', '上传失败') }); });
    },

} satisfies Pick<MediaEditor,
    | 'initMediaPicker' | 'resolveAssetUrl' | 'openMediaPicker' | 'openMediaPickerMulti'
    | 'toggleMediaPicked' | 'syncMediaPickBar' | 'confirmMediaPick'
    | 'loadMediaTree' | 'renderMediaTree' | 'closeMediaPicker' | 'loadMediaList' | 'uploadMedia'
    | '_mediaPickTarget' | '_mediaMultiPickTarget' | '_mediaMulti' | '_mediaPicked'
    | '_mediaCache' | '_mediaCategory' | '_mediaSearch' | '_mediaTree'
    | '_mediaCollapsed' | '_mediaReq'
> & ThisType<MediaEditor>;
