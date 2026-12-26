/**
 * media-lib.js — 媒体库公共逻辑（/admin/media 与工作台媒体弹窗共用）。
 * 提供：分类树渲染与搜索、附件列表加载（类型/分类/搜索/分页）、详情编辑。
 * 全局命名空间 window.MediaLib。
 */
(function () {
    'use strict';
    const uiWords = globalThis.document?.getElementById?.('words-picker')?.dataset;

    /** 附件类型 → 中文标签。 */
    var TYPE_LABELS: Record<string, string> = {
        image: (uiWords?.mcImage || '图片'), video: (uiWords?.uiVideo || '视频'), audio: (uiWords?.medTypeAudio || '音频'), document: (uiWords?.uiDocument || '文档'), other: (uiWords?.medTypeOther || '其他')
    };

    /** 图片 MIME 判定：判断 mime 是否以 image/ 开头（类型字段缺失时的兜底）。 */
    var IMAGE_MIME_PREFIX = /^image\//;

    /** 媒体库对象：声明本文件安装的全部成员。 */
    var MediaLib = {} as MediaLibApi;

    // ---------- 工具 ----------
    // csrfToken()：CSRF token 统一获取——优先页面注入的 <meta name="csrf-token">
    // （/admin/media 由 withCSRF 注入渲染数据），兜底登录时写入 sessionStorage 的 csrf_token。
    function csrfToken(): string {
        var m = document.querySelector('meta[name="csrf-token"]');
        if (m && m.getAttribute('content')) return m.getAttribute('content') as string;
        try { return sessionStorage.getItem('csrf_token') || ''; } catch (e) { return ''; }
    }

    // apiHeaders(extra)：给写请求附 X-CSRF-Token 头，extra 既有头保留。
    function apiHeaders(extra?: Record<string, string>): Record<string, string> {
        var h = extra || {};
        var t = csrfToken();
        if (t) h['X-CSRF-Token'] = t;
        return h;
    }

    function api<T = unknown>(path: string, opts?: MediaApiOptions): Promise<T> {
        var o = opts || {};
        var url = '/api/media/' + path;
        var headers: Record<string, string> = { 'Content-Type': 'application/json', Accept: 'application/json' };
        var init: RequestInit = { method: o.method || 'GET', credentials: 'same-origin', redirect: 'error', headers: headers };
        // 写操作（POST 等）必须带 CSRF token，否则 authorizedAPI 组的 CSRFMiddleware 返回 403。
        if (init.method && init.method.toUpperCase() !== 'GET') {
            var t = csrfToken();
            if (t) headers['X-CSRF-Token'] = t;
        }
        if (o.body) init.body = JSON.stringify(o.body);
        return fetch(url, init)
            .then(function (r) {
                var reader = window.WBUI && window.WBUI.writeBase;
                if (!reader) {
                    return Promise.reject(new Error((uiWords?.uiWriteWait || '写入基座未就绪')));
                }
                return reader.readJSON(r).then(function (env) {
                    if (!r.ok || env.code !== 200) {
                        var err: MediaApiError = new Error(env.message || (uiWords?.uiRequestFail || '请求失败'));
                        err.code = env.code;
                        const data = env.data;
                        if (path === 'delete' && data && typeof data === 'object' && 'items' in data && Array.isArray(data.items)) {
                            for (const item of data.items) {
                                if (!item || typeof item.id !== 'string' || typeof item.message !== 'string') continue;
                                const name = typeof item.name === 'string' && item.name ? item.name + ' ' : '';
                                err.message += '\n' + name + '#' + item.id + ' · ' + item.message;
                            }
                        }
                        throw err;
                    }
                    return env.data as T;
                });
            });
    }

    // ---------- 分类树 ----------
    // renderTree(container, tree, opts)：递归渲染树节点。
    // opts.onSelect(id, name), opts.onAdd(parentId), opts.onEdit(node), opts.onDelete(node)
    MediaLib.renderTree = function (container: HTMLElement | HTMLUListElement, tree: MediaCategoryNode[], opts?: MediaTreeRenderOptions) {
        var o: MediaTreeRenderOptions = opts || {};
        container.innerHTML = '';
        function build(nodes: MediaCategoryNode[], ul: HTMLElement): void {
            nodes.forEach(function (n) {
                var li = document.createElement('li');
                var row = document.createElement('div');
                row.className = 'media-tree-node' + (o.selectedId === n.id ? ' is-selected' : '');
                row.dataset.id = String(n.id);
                // 展开/收起箭头（有子分类才显示）。
                var hasKids = !!(n.children && n.children.length);
                var caret = document.createElement('button');
                caret.type = 'button';
                caret.className = 'media-tree-caret' + (o.collapsed && o.collapsed[String(n.id)] ? ' is-collapsed' : '');
                caret.title = hasKids ? (uiWords?.uiExpandToggle || '展开/收起') : '';
                if (!hasKids) caret.style.visibility = 'hidden';
                caret.addEventListener('click', function (e) {
                    e.stopPropagation();
                    if (o.onToggle) o.onToggle(n.id, caret);
                });
                row.appendChild(caret);
                var label = document.createElement('span');
                label.className = 'media-tree-label';
                label.textContent = n.category_name;
                label.addEventListener('click', function () {
                    if (o.onSelect) o.onSelect(n.id, label.textContent);
                });
                row.appendChild(label);
                if (o.counts && o.counts[String(n.id)] !== undefined) {
                    var cnt = document.createElement('span');
                    cnt.className = 'media-tree-count';
                    cnt.textContent = String(o.counts[String(n.id)]);
                    row.appendChild(cnt);
                }
                // 管理操作按独立授权分别渲染：新建子分类 / 改名移动 / 删除。
                if (o.canAdd || o.canEdit || o.canDelete) {
                    var act = document.createElement('span');
                    act.className = 'media-tree-actions';
                    if (o.canAdd) {
                        var add = document.createElement('button'); add.type = 'button'; add.textContent = '＋'; add.title = (uiWords?.medSubCat || '新建子分类');
                        add.addEventListener('click', function (e) { e.stopPropagation(); if (o.onAdd) o.onAdd(n.id); });
                        act.appendChild(add);
                    }
                    if (o.canEdit) {
                        var edit = document.createElement('button'); edit.type = 'button'; edit.textContent = '✎'; edit.title = (uiWords?.medMoveCat || '改名/移动');
                        edit.addEventListener('click', function (e) { e.stopPropagation(); if (o.onEdit) o.onEdit(n); });
                        act.appendChild(edit);
                    }
                    if (o.canDelete) {
                        var del = document.createElement('button'); del.type = 'button'; del.textContent = '✕'; del.title = (uiWords?.medDeleteCat || '删除分类');
                        del.addEventListener('click', function (e) { e.stopPropagation(); if (o.onDelete) o.onDelete(n); });
                        act.appendChild(del);
                    }
                    row.appendChild(act);
                }
                li.appendChild(row);
                if (hasKids) {
                    var sub = document.createElement('ul');
                    sub.className = 'media-tree-children';
                    if (o.collapsed && o.collapsed[String(n.id)]) sub.classList.add('is-collapsed');
                    build(n.children || [], sub);
                    li.appendChild(sub);
                }
                ul.appendChild(li);
            });
        }
        build(tree || [], container);
    };

    // filterTree(nodes, keyword)：按名称过滤树（命中或后代命中保留整条链路）。
    MediaLib.filterTree = function (nodes: MediaCategoryNode[], keyword: string): MediaCategoryNode[] {
        var kw = (keyword || '').trim().toLowerCase();
        if (!kw) return nodes;
        function filterNodes(list: MediaCategoryNode[]): MediaCategoryNode[] {
            var out: MediaCategoryNode[] = [];
            for (var i = 0; i < list.length; i++) {
                var n = list[i];
                var self = (n.category_name || '').toLowerCase().indexOf(kw) >= 0;
                var kids = (n.children && n.children.length) ? filterNodes(n.children) : [];
                if (self || kids.length) {
                    out.push(Object.assign({}, n, { children: kids }));
                }
            }
            return out;
        }
        return filterNodes(nodes || []);
    };

    // ---------- 附件 ----------
    // list(opts)：加载附件分页。opts: {page, limit, type, categoryId, search}
    MediaLib.list = function (opts: MediaListOptions): Promise<MediaListResult> {
        var qs: string[] = [];
        qs.push('page=' + (opts.page || 1));
        qs.push('limit=' + (opts.limit || 24));
        if (opts.type && opts.type !== 'all') qs.push('file_type=' + encodeURIComponent(opts.type));
        if (opts.categoryId && opts.categoryId > 0) qs.push('category_id=' + opts.categoryId);
        if (opts.search) qs.push('search=' + encodeURIComponent(opts.search));
        return api<MediaListResult>('list?' + qs.join('&')).then(function (result) {
            if (!result || (result.list !== null && (!Array.isArray(result.list) ||
                result.list.some(item => !item || typeof item.id !== 'string' || !/^[1-9]\d*$/.test(item.id))))) {
                throw new Error(uiWords?.uiRequestFail || '请求失败');
            }
            return result;
        });
    };

    // typeLabel(fileType)：类型中文标签。
    MediaLib.typeLabel = function (t: string): string {
        return TYPE_LABELS[t] || t || (uiWords?.medTypeOther || '其他');
    };

    // formatSize(bytes)：人类可读大小。
    MediaLib.formatSize = function (bytes: number | null | undefined): string {
        if (bytes == null) return '';
        if (bytes < 1024) return bytes + ' B';
        if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + ' KB';
        return (bytes / 1024 / 1024).toFixed(1) + ' MB';
    };

    // formatTime(s)：后端时间字符串 → 展示。
    MediaLib.formatTime = function (s: string | null | undefined): string { return (s || '').replace('T', ' ').substring(0, 16); };

    // isImage(mime/fileType)：判断是否图片类。
    MediaLib.isImage = function (mime: string | null | undefined, type: string | null | undefined): boolean {
        if (type === 'image') return true;
        return IMAGE_MIME_PREFIX.test(mime || '');
    };

    // thumbUrl(item)：缩略图 URL（非图片返回 null）。
    MediaLib.thumbUrl = function (item: MediaAttachment | null | undefined): string | null {
        if (!item || !item.url) return null;
        if (MediaLib.isImage(item.mime_type, item.file_type)) return item.url;
        return null;
    };

    // api(path, opts)：统一 /api/media/* 请求（返回 data 或抛错）。
    MediaLib.api = api;

    // csrfToken / apiHeaders：供同页脚本（media-admin.js 等）复用写请求头。
    MediaLib.csrfToken = csrfToken;
    MediaLib.apiHeaders = apiHeaders;

    // parseExtra(item)：解析 ExtraInfo JSON（alt/title/description）。
    // extra_info 是上传方写入的不可信文本：按 unknown 收窄，只取字符串字段。
    MediaLib.parseExtra = function (item: MediaAttachment): MediaExtraInfo {
        var out: MediaExtraInfo = { alt: '', title: '', description: '' };
        try {
            var parsed: unknown = JSON.parse(item.extra_info || '{}');
            var extra: Record<string, unknown> =
                (parsed && typeof parsed === 'object') ? parsed as Record<string, unknown> : {};
            out.alt = textField(extra.alt);
            out.title = textField(extra.title);
            out.description = textField(extra.description);
        } catch (e) { /* 忽略 */ }
        return out;
    };

    /** 把 JSON 里的未知值按展示字段读取：沿用原 `v || ''` 语义，真值统一转字符串。 */
    function textField(v: unknown): string {
        return v ? String(v) : '';
    }

    window.MediaLib = MediaLib;

    // 上传页默认选项由模板提供。分类加载失败时仍允许不指定分类上传。
    const category = document.getElementById('ml-upload-category');
    if (category instanceof HTMLSelectElement && category.hasAttribute('data-uq-field-value')) {
        const loadCategories = () => api<unknown>('category/tree').then(function fill(nodes: unknown, depth = 0): void {
            if (!Array.isArray(nodes)) return;
            for (const n of nodes) {
                if (!n || !Number.isSafeInteger(n.id) || n.id <= 0) continue;
                const name = textField(n.category_name) || textField(n.name);
                if (!name) continue;
                category.add(new Option('　'.repeat(depth) + name, String(n.id)));
                fill(n.children, depth + 1);
            }
        }).catch(function () { /* 保留未分类 */ });
        if (document.readyState === 'loading') {
            document.addEventListener('DOMContentLoaded', loadCategories, { once: true });
        } else { loadCategories(); }
    }
})();
