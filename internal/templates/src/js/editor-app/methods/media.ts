// editor-app/methods/media.ts — 媒体库选择器（应用端点：分类树 / 列表 / 上传）。
// 方法以 `this` 互调，由 index.ts 用 Object.assign 合并为同一个 workbench 实例。
import { meta, csrfHeaders } from '../../editor/core.js';
import { normalizeMediaURL } from '../../editor/media-url.js';
import type { EditorInstance } from '../../../../../../pkg/builder/editor/src/js/editor/instance.js';

/** 媒体资源：接口返回的附件行。id 可能是数字或字符串，其余字段按需读取。 */
export interface MediaAsset {
    id?: string | number;
    url?: string;
    file_name?: string;
    mime_type?: string;
    file_type?: string;
    [key: string]: unknown;
}

/** 媒体分类树节点：分类 id、展示名与子分类。 */
export interface MediaTreeNode {
    id?: number;
    name?: string;
    category_name?: string;
    children?: MediaTreeNode[];
    [key: string]: unknown;
}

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
    openMediaPicker(onPick: MediaPickHandler): void;
    resolveAssetUrl(assetIdOrUrl: string): string;
    uploadMedia(file: File): void;

    _mediaPickTarget: MediaPickHandler | null;
    _mediaCache: MediaAsset[] | null;
    _mediaCategory: number;
    _mediaSearch: string;
    _mediaTree: MediaTreeNode[];
    _mediaCollapsed?: Record<string, boolean>;
    _mediaReq?: number;
}

/** 把任意值收成按字符串键读取的对象视图；不是对象时返回 null。 */
function recordOf(value: unknown): Record<string, unknown> | null {
    return typeof value === 'object' && value !== null ? (value as Record<string, unknown>) : null;
}

/** 从接口返回里取出附件数组；非数组或非对象元素按空处理。 */
function assetList(value: unknown): MediaAsset[] {
    if (!Array.isArray(value)) return [];
    const out: MediaAsset[] = [];
    for (const row of value) {
        const record = recordOf(row);
        if (record) out.push(record);
    }
    return out;
}

/** 从接口返回里取出分类树；非数组或非对象元素按空处理。 */
function treeOf(value: unknown): MediaTreeNode[] {
    if (!Array.isArray(value)) return [];
    const out: MediaTreeNode[] = [];
    for (const row of value) {
        const record = recordOf(row);
        if (record) out.push(record);
    }
    return out;
}

/** 上传回执里的附件：data.file 优先，其次是 data 自身，都没有时给空对象。 */
function uploadedAsset(body: Record<string, unknown> | null): MediaAsset {
    if (!body) return {};
    const data = recordOf(body['data']);
    if (!data) return {};
    const file = recordOf(data['file']);
    return file || data;
}

/** 文本取出的工具：只接受字符串，其余按空串（协议字段都是字符串）。 */
function textOf(value: unknown): string {
    return typeof value === 'string' ? value : '';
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
    openMediaPicker(onPick: MediaPickHandler) {
        this._mediaPickTarget = onPick;
        var modal = document.getElementById('wb-media-modal');
        if (!modal) return;
        modal.hidden = false;
        this.loadMediaTree();
        this.loadMediaList();
    },
    // 媒体弹窗：加载分类树（左栏，复用 MediaLib 渲染；可搜索过滤）。
    loadMediaTree() {
        var self = this;
        fetch('/api/media/category/tree')
            .then(function (r) { return r.json(); })
            .then(function (raw: unknown) {
                var body = recordOf(raw);
                self._mediaTree = treeOf(body && body['data']);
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
        all.textContent = '全部';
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
    },
    loadMediaList() {
        var gridNode = document.getElementById('wb-media-grid');
        if (!gridNode) return;
        // 收窄后另存 const：Promise 闭包里仍是非空元素。
        const grid = gridNode;
        var self = this;
        if (!grid.firstChild) grid.innerHTML = '<p class="wb-empty">加载中…</p>'; // 已有内容时保留旧 DOM：容器高度不归零，滚动位置不会被钳回顶部
        var seq = (self._mediaReq = (self._mediaReq || 0) + 1);
        var qs = 'page=1&limit=120';
        if (self._mediaCategory > 0) qs += '&category_id=' + self._mediaCategory;
        if (self._mediaSearch) qs += '&search=' + encodeURIComponent(self._mediaSearch);
        fetch('/api/media/list?' + qs)
            .then(function (r) { return r.json(); })
            .then(function (raw: unknown) {
                if (seq !== self._mediaReq) return;
                var body = recordOf(raw);
                var data = body && recordOf(body['data']);
                grid.innerHTML = '';
                var list = assetList(data && data['list']);
                self._mediaCache = list;
                if (!list.length) {
                    grid.innerHTML = '<p class="wb-empty">媒体库为空，点右上「上传图片」</p>';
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
                        var typeLabels: Record<string, string> = { video: '视频', document: '文档', other: '文件' };
                        var fileType = textOf(item.file_type);
                        badge.textContent = typeLabels[fileType] || '文件';
                        cell.appendChild(badge);
                    }
                    var cap = document.createElement('span'); cap.textContent = item.file_name || ''; cell.appendChild(cap);
                    cell.addEventListener('click', function () {
                        if (self._mediaPickTarget) self._mediaPickTarget(imageURL, String(item.id), item);
                        self.closeMediaPicker();
                    });
                    grid.appendChild(cell);
                });
            })
            .catch(function () { if (seq === self._mediaReq) grid.innerHTML = '<p class="wb-empty">加载失败</p>'; });
    },
    uploadMedia(file: File) {
        if (!file) return;
        var self = this;
        var form = new FormData();
        form.append('file', file);
        fetch('/api/media/upload', { method: 'POST', headers: csrfHeaders({}), body: form })
            .then(function (r) { return r.json(); })
            .then(function (raw: unknown) {
                var body = recordOf(raw);
                var code = body && typeof body['code'] === 'number' ? body['code'] : 0;
                if (code && code >= 400) { alert((body && textOf(body['message'])) || '上传失败'); return; }
                var item = uploadedAsset(body);
                var imageURL = normalizeMediaURL(item.url, meta.mediaBaseUrl || '');
                item.url = imageURL;
                if (!imageURL) { alert('上传响应缺少有效的完整媒体地址'); return; }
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
            .catch(function () { alert('上传失败'); });
    },

} satisfies Pick<MediaEditor,
    | 'initMediaPicker' | 'resolveAssetUrl' | 'openMediaPicker' | 'loadMediaTree' | 'renderMediaTree'
    | 'closeMediaPicker' | 'loadMediaList' | 'uploadMedia'
    | '_mediaPickTarget' | '_mediaCache' | '_mediaCategory' | '_mediaSearch' | '_mediaTree'
    | '_mediaCollapsed' | '_mediaReq'
> & ThisType<MediaEditor>;
