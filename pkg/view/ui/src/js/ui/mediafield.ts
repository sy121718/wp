/* ui/mediafield.js — 原始控件：媒体字段（缩略图预览 + 媒体库选择 + 外链粘贴）。
 *
 * 用法（admin/partials/media_field.html 产出这套标记）：
 *   <div data-media-field data-media-pick-label="媒体库" data-media-clear-label="清除">
 *     <div class="media-field-preview" data-media-preview>
 *       <img alt="" data-media-img hidden>
 *       <span class="media-field-tip" data-media-tip></span>
 *     </div>
 *     <div class="media-field-row">
 *       <input class="form-input" type="text" data-media-input name="...">
 *       <button type="button" data-media-pick></button>
 *       <button type="button" data-media-clear></button>
 *     </div>
 *   </div>
 *
 * 四条约定：
 *   · **input 是唯一真值来源**：媒体库选中只做「写回 input + 派发 change」，
 *     不另存一份状态 —— 页面既有的表单收集逻辑（按 name 取值、监听 change）
 *     一行都不用改；
 *   · 预览只认「能直接当 src 的值」：以 / http(s): // data: 开头的当地址，其余一律
 *     显示未选择 —— 猜错会把「路径写错」渲染成一张 404 图，比空着更难排查；
 *   · 弹窗**按需创建一次**并挂在 body 上，局部替换后不重复建
 *     （后台大量片段刷新，重复 append 会一层层叠出多个遮罩）；
 *   · MediaLib 不是依赖：本控件直接打 /api/media/list（只读 GET，不需要 CSRF），
 *     免得为了一个选图框把 media-lib.js 的加载顺序绑进公共入口。
 *
 * 选择面板的版式（2026-09-30 改）：**左分类树 + 中网格 + 右详情**，与媒体库列表页同构。
 * 原来的弹窗只有「搜索 + 网格」两件套 —— 417 张图翻 9 页找一张、看不到分类，
 * 点一下就选中并关窗、连图有多大都不知道。现在的行为：
 *   · 点网格里的图 → 选中它并在**右侧显示详情**（大图 + 文件名 + 尺寸 + 体积），不关窗；
 *   · 详情区的按钮确认（单选）或加入多选（多选模式）；
 *   · 左侧分类树按 category/tree 过滤，顶部搜索按文件名过滤 —— 两条收窄路径都要有，
 *     417 张的库只靠搜索等于没有导航。
 */
(function (global: WBUIGlobalHost) {
    'use strict';
    const uiWords = globalThis.document?.getElementById?.('words-picker')?.dataset;

    var WBUI = (global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime);
    global.WBUI = WBUI;
    WBUI.controls = WBUI.controls || [];

    // 弹窗内部选择的回调形状：单选传 (url, item)，多选传 (urls, items)，
    // 两个调用方各自按约定使用自己的那一支。
    type MediaPickFn = (first: string | string[], second?: WBMediaItem | WBMediaItem[] | null) => void;

    const treePath = '/api/media/category/tree';
    type Categories = WPBrowserEndpoints[`GET ${typeof treePath}`];
    const listPath = '/api/media/list';
    type MediaList = WPBrowserEndpoints[`GET ${typeof listPath}`];
    const uploadPath = '/api/media/upload';
    type Upload = WPBrowserEndpoints[`POST ${typeof uploadPath}`];
    type MediaCategoryNode = Pick<NonNullable<Categories['data']>[number], 'id' | 'category_name'> & {children?: MediaCategoryNode[]};
    type Attachment = Pick<NonNullable<Upload['data']>, 'id' | 'file_name' | 'url' | 'file_size' | 'mime_type' | 'extra_info'>;
    type ListResult = NonNullable<MediaList['data']>;
    type MediaListResult = {
        list: Pick<NonNullable<ListResult['list']>[number], keyof Attachment>[] | null;
        pagination: Pick<ListResult['pagination'], 'Page' | 'Pages' | 'Total' | 'Limit' | 'HasPrev' | 'HasNext' | 'PrevPage' | 'NextPage'>;
    };

    function validTree(v: unknown): v is MediaCategoryNode[] {
        return Array.isArray(v) && v.every(node => node && Number.isSafeInteger(node.id) &&
            typeof node.category_name === 'string' && (node.children === undefined || validTree(node.children)));
    }

    function validItem(v: unknown): v is Attachment {
        return !!v && typeof v === 'object' && 'id' in v && typeof v.id === 'string' && /^[1-9]\d*$/.test(v.id) &&
            'url' in v && typeof v.url === 'string' && !!v.url && 'file_name' in v && typeof v.file_name === 'string' &&
            'file_size' in v && Number.isSafeInteger(v.file_size) && 'mime_type' in v && typeof v.mime_type === 'string' &&
            'extra_info' in v && typeof v.extra_info === 'string';
    }

    function validList(v: unknown): v is MediaListResult {
        if (!v || typeof v !== 'object' || !('list' in v) || (v.list !== null &&
            (!Array.isArray(v.list) || !v.list.every(validItem))) || !('pagination' in v)) return false;
        const pg = v.pagination;
        return !!pg && typeof pg === 'object' && 'Total' in pg && 'Page' in pg && 'Limit' in pg &&
            'Pages' in pg && 'PrevPage' in pg && 'NextPage' in pg &&
            [pg.Total, pg.Page, pg.Limit, pg.Pages, pg.PrevPage, pg.NextPage].every(Number.isSafeInteger) &&
            'HasPrev' in pg && typeof pg.HasPrev === 'boolean' && 'HasNext' in pg && typeof pg.HasNext === 'boolean';
    }

    // 弹窗共享状态（字段在 openModal 里按需填写）。
    interface MediaPickerState {
        page: number;
        search: string;
        paging?: MediaListResult["pagination"];
        limit: number;
        multi?: boolean;
        fileType?: string;
        picked?: string[];
        categoryId?: number;
    }

    // srcOf 值 → 预览地址；判不出来返回空串（不猜）。
    function srcOf(value: unknown): string {
        var v = String(value == null ? '' : value).trim();
        if (!v) { return ''; }
        if (/^https?:\/\//i.test(v) || v.charAt(0) === '/' || /^data:/i.test(v)) { return v; }
        return '';
    }

    // renderPreview 按当前值刷新图像框：有图显示缩略图、无图显示提示；
    // 地址行与「移除」只在有图时出现（空框上挂一个「移除」没有意义）。
    function renderPreview(root: HTMLElement): void {
        var input = root.querySelector<HTMLInputElement>('[data-media-input]');
        var img = root.querySelector<HTMLImageElement>('[data-media-img]');
        var tip = root.querySelector<HTMLElement>('[data-media-tip]');
        var urlText = root.querySelector<HTMLElement>('[data-media-url]');
        var clear = root.querySelector<HTMLElement>('[data-media-clear]');
        var value = input ? String(input.value || '').trim() : '';
        var src = srcOf(value);
        if (img) {
            if (src) {
                img.src = src;
                img.hidden = false;
            } else {
                img.removeAttribute('src');
                img.hidden = true;
            }
        }
        if (tip) {
            tip.hidden = !!src;
        }
        if (urlText) {
            urlText.textContent = value;
            urlText.hidden = !value;
        }
        if (clear) {
            clear.hidden = !value;
        }
        root.classList.toggle('is-filled', !!src);
    }

    function applyValue(root: HTMLElement, value: string, item?: WBMediaItem | null): void {
        var input = root.querySelector<HTMLInputElement>('[data-media-input]');
        if (!input) { return; }
        input.value = value;
        // 仅为显式声明替代文字输入的宿主预填附件说明；之后的手工修改仍属于本表单。
        var alt = root.closest<HTMLElement>('[data-media-with-alt]')?.querySelector<HTMLInputElement>('[data-media-alt]');
        if (alt) {
            var extra: { alt?: unknown } | null;
            try { extra = JSON.parse(item?.extra_info || '{}'); } catch (_) { extra = null; }
            alt.value = typeof extra?.alt === 'string' ? extra.alt : '';
            alt.dispatchEvent(new Event('input', { bubbles: true }));
        }
        renderPreview(root);
        input.dispatchEvent(new Event('input', { bubbles: true }));
        input.dispatchEvent(new Event('change', { bubbles: true }));
    }

    // ---------- 媒体库弹窗（全局单例） ----------

    var modal: HTMLElement | null = null;
    // 分类树数据（loadTree 写、renderTreeBox 读）。**必须声明**：它是闭包内共享状态，
    // 漏了声明时严格模式下直接 ReferenceError —— 而它被 catch 吞掉，表现成
    // 「分类加载失败」，看上去像接口或权限问题（实际接口 200、数据也在）。
    var tree: MediaCategoryNode[] | null = null;
    var pickHandler: MediaPickFn | null = null;
    var state: MediaPickerState = { page: 1, search: '', limit: 48 };
    // pickedItems 按 url 记住被选中的完整 item（含 id / file_name / file_size）。
    // 为什么需要：多选回调原来只给 url 数组，而「附件」这类字段要的是**媒体 id**
    // （后端存 attachment_id，不是地址）。多给一个 items 参数是对既有回调的兼容扩展：
    // 只声明一个形参的调用方（图集）不受影响。
    var pickedItems: Record<string, WBMediaItem | undefined> = {};

    function buildModal(): HTMLElement {
        var wrap = document.createElement('div');
        wrap.className = 'media-pick-mask';
        wrap.hidden = true;
        wrap.setAttribute('role', 'dialog');
        wrap.setAttribute('aria-modal', 'true');
        const escapeLabel = (value: string) => value.replace(/&/g, '&amp;').replace(/"/g, '&quot;').replace(/</g, '&lt;');
        const selected = uiWords?.uiBulkSelected || '已选 {n} 项';
        const countLabel = escapeLabel(selected.includes('{n}') ? selected : selected + ' {n}')
            .replace('{n}', '<b data-pick-count>0</b>');
        wrap.innerHTML = [
            '<div class="media-pick-panel">',
            '  <header class="media-pick-head">',
            '    <input type="search" class="form-input media-pick-search" data-pick-search placeholder="' + escapeLabel((uiWords?.medSearch || '搜索媒体')) + '" aria-label="' + escapeLabel((uiWords?.medSearch || '搜索媒体')) + '">',
            '    <input type="file" data-pick-file multiple hidden>',
            '    <button type="button" class="btn btn-sm btn-primary" data-pick-upload>' + escapeLabel((uiWords?.uiUpload || '上传')) + '</button>',
            '    <button type="button" class="btn btn-sm btn-ghost" data-pick-refresh title="' + escapeLabel((uiWords?.uiViewRefresh || '刷新')) + '">' + escapeLabel((uiWords?.uiViewRefresh || '刷新')) + '</button>',
            '    <button type="button" class="btn btn-sm" data-pick-close aria-label="' + escapeLabel((uiWords?.uiActClose || '关闭')) + '">×</button>',
            '  </header>',
            '  <div class="media-pick-body" data-pick-body>',
            '    <aside class="media-pick-tree" data-pick-tree-panel>',
            '      <input type="search" class="form-input media-pick-tree-search" data-pick-tree-search placeholder="' + escapeLabel((uiWords?.medCatSearch || '搜索分类')) + '" aria-label="' + escapeLabel((uiWords?.medCatSearch || '搜索分类')) + '">',
            '      <div class="media-pick-tree-box" data-pick-tree></div>',
            '    </aside>',
            '    <div class="media-pick-main">',
            '      <div class="media-pick-grid" data-pick-grid></div>',
            '      <footer class="media-pick-foot">',
            '        <span data-pick-info></span>',
            '        <span class="media-pick-spacer"></span>',
            '        <nav class="pagination-pages" aria-label="' + escapeLabel(uiWords?.pagerLabel || '分页') + '">',
            '          <button type="button" class="pagination-btn" data-pick-prev disabled aria-label="' + escapeLabel(uiWords?.pagerPrevPage || '上一页') + '">‹</button>',
            '          <button type="button" class="pagination-btn" data-pick-next disabled aria-label="' + escapeLabel(uiWords?.pagerNextPage || '下一页') + '">›</button>',
            '        </nav>',
            '        <span class="media-pick-multi" data-pick-multi hidden>',
            '          <span class="media-pick-count">' + countLabel + '</span>',
            '          <button type="button" class="btn btn-sm btn-ghost" data-pick-clear>' + escapeLabel((uiWords?.medClearPick || '清空')) + '</button>',
            '          <button type="button" class="btn btn-sm btn-primary" data-pick-confirm disabled>' + escapeLabel((uiWords?.uiConfirm || '确定')) + '</button>',
            '        </span>',
            '      </footer>',
            '    </div>',
            '    <aside class="media-pick-detail" data-pick-detail hidden>',
            '      <div data-pick-detail-body></div>',
            '    </aside>',
            '  </div>',
            '</div>'
        ].join('');
        document.body.appendChild(wrap);
        var treeSearch = wrap.querySelector<HTMLInputElement>('[data-pick-tree-search]');
        if (treeSearch) {
            treeSearch.addEventListener('input', renderTreeBox);
        }
        var clearPicked = wrap.querySelector<HTMLButtonElement>('[data-pick-clear]');
        if (clearPicked) {
            clearPicked.addEventListener('click', function () {
                state.picked = [];
                pickedItems = {};
                syncPickedCells();
                syncMultiBar();
            });
        }
        var confirm = wrap.querySelector<HTMLButtonElement>('[data-pick-confirm]');
        if (confirm) {
            confirm.addEventListener('click', function () {
                if (!state.multi || !state.picked!.length) { return; }
                var picked = state.picked!.slice();
                // **先取出 handler 再关窗**：closeModal 会把 pickHandler 置空，
                // 反过来的话回调永远不会执行 —— 表现是「选了 7 张、点了确定，什么都没发生」。
                var handler = pickHandler;
                // items 与 picked 同序同长：需要 id 的字段（附件）按 url 取回完整项。
                // 只声明一个形参的调用方（图集）不受影响。
                var items = picked.map(function (url): WBMediaItem { return pickedItems[url] || ({} as WBMediaItem); });
                closeModal();
                if (handler) { handler(picked, items); }
            });
        }

        wrap.addEventListener('click', function (e) { if (e.target === wrap) { closeModal(); } });
        wrap.querySelector('[data-pick-close]')!.addEventListener('click', closeModal);
        wrap.querySelector('[data-pick-refresh]')!.addEventListener('click', function () {
            loadTree();
            loadGrid();
        });
        var fileInput = wrap.querySelector<HTMLInputElement>('[data-pick-file]')!;
        var uploadBtn = wrap.querySelector<HTMLButtonElement>('[data-pick-upload]')!;
        uploadBtn.addEventListener('click', function () {
            fileInput.value = '';
            fileInput.click();
        });
        fileInput.addEventListener('change', function () {
            if (fileInput.files && fileInput.files.length) {
                uploadPickedFiles(fileInput.files);
            }
        });
        wrap.querySelector('[data-pick-prev]')!.addEventListener('click', function () {
            if (state.paging?.HasPrev) { state.page = state.paging.PrevPage; loadGrid(); }
        });
        wrap.querySelector('[data-pick-next]')!.addEventListener('click', function () {
            if (state.paging?.HasNext) { state.page = state.paging.NextPage; loadGrid(); }
        });
        var search = wrap.querySelector<HTMLInputElement>('[data-pick-search]')!;
        var composing = false;
        var scheduleSearch = function () {
            clearTimeout(searchTimer);
            searchTimer = setTimeout(function () {
                state.search = search.value.trim();
                state.page = 1;
                loadGrid();
            }, 250);
        };
        search.addEventListener('compositionstart', function () { composing = true; });
        search.addEventListener('compositionend', function () {
            composing = false;
            scheduleSearch();
        });
        search.addEventListener('input', function () {
            if (composing) { return; }
            scheduleSearch();
        });
        search.addEventListener('keydown', function (e) {
            if (composing || e.isComposing) { return; }
            if (e.key === 'Escape') {
                e.preventDefault();
                e.stopPropagation();
                closeModal();
            }
        });
        document.addEventListener('keydown', function (e) {
            if (e.key === 'Escape' && modal && !modal.hidden) { closeModal(); }
        });
        return wrap;
    }

    // openModal(onPick, opts)：opts.multi = true 进入多选 —— 点图累积选中、不关窗，
    // 按「确定」一次性把 url 数组回调出去。多图字段（商品图集）用这个模式；
    // 单选（封面图 / 富文本插图）行为不变。
    function openModal(onPick: MediaPickFn, opts?: WBMediaPickerOptions): void {
        if (!modal) { modal = buildModal(); }
        lastOpener = document.activeElement instanceof HTMLElement ? document.activeElement : null;
        pickHandler = onPick;
        state.multi = !!(opts && opts.multi);
        // 文件类型过滤：默认只看图片（绝大多数字段要的就是图），
        // 富文本的附件要能挑任意文件（PDF/压缩包…），由调用方给 'all'。
        state.fileType = (opts && opts.fileType) || 'image';
        state.picked = [];
        pickedItems = {};
        state.categoryId = state.categoryId || 0;
        modal.hidden = false;
        state.page = 1;
        var search = modal.querySelector<HTMLInputElement>('[data-pick-search]');
        if (search) { search.value = ''; state.search = ''; }
        var fileInput = modal.querySelector<HTMLInputElement>('[data-pick-file]');
        if (fileInput) {
            fileInput.accept = state.fileType === 'all' ? '' : 'image/*';
        }
        showTreePanel();
        syncMultiBar();
        renderDetail(null);
        loadTree();
        loadGrid();
        if (search) {
            try { search.focus({ preventScroll: true }); } catch (_) { search.focus(); }
        }
    }

    function uploadPickedFiles(files: FileList): void {
        if (!modal || !files || !files.length) { return; }
        var btn = modal.querySelector<HTMLButtonElement>('[data-pick-upload]');
        var origText = btn ? btn.textContent : (uiWords?.uiUpload || '上传');
        if (btn) {
            btn.disabled = true;
            btn.textContent = (uiWords?.uqUploading || '上传中…');
        }
        var token = WBUI.pageToken('input');
        var list = Array.prototype.slice.call(files) as File[];
        var uploaded: WBMediaItem[] = [];
        var failed = 0;

        var chain: Promise<void> = Promise.resolve();
        list.forEach(function (file) {
            chain = chain.then(function () {
                const method: Upload['method'] = 'POST';
                const fields: Upload['input'] = {file};
                if (state.categoryId) fields.category_id = String(state.categoryId);
                var form = new FormData();
                for (const [key, value] of Object.entries(fields)) form.append(key, value);
                var headers: Record<string, string> = {};
                if (token) { headers['X-CSRF-Token'] = token; }
                return fetch(uploadPath, {
                    method, redirect: 'error',
                    credentials: 'same-origin',
                    headers: headers,
                    body: form
                })
                    .then(function (r) {
                        return WBUI.writeBase!.readJSON(r).then(function (body) {
                            if (!r.ok || !validItem(body.data)) {
                                failed += 1;
                                var msg = (!r.ok && body.message) || (uiWords?.wbUploadFail || '上传失败');
                                if (typeof WBUI.toast === 'function') {
                                    WBUI.toast(file.name + '：' + msg, { type: 'error' });
                                }
                                return;
                            }
                            uploaded.push(body.data);
                        });
                    })
                    .catch(function () {
                        failed += 1;
                        if (typeof WBUI.toast === 'function') {
                            WBUI.toast((uiWords?.medUploadNet || '{name}：网络错误，上传失败').replace('{name}', () => String(file.name)), { type: 'error' });
                        }
                    });
            });
        });

        chain.then(function () {
            if (btn) {
                btn.disabled = false;
                btn.textContent = origText || (uiWords?.uiUpload || '上传');
            }
            if (uploaded.length) {
                state.page = 1;
                if (state.multi) {
                    uploaded.forEach(function (it) {
                        if (state.picked!.indexOf(it.url) < 0) {
                            state.picked!.push(it.url);
                        }
                        pickedItems[it.url] = it;
                    });
                } else {
                    var first = uploaded[0];
                    state.picked = [first.url];
                    pickedItems = {};
                    pickedItems[first.url] = first;
                }
                syncMultiBar();
                renderDetail(uploaded[0]);
                loadGrid();
                if (typeof WBUI.toast === 'function') {
                    WBUI.toast(failed ? (uiWords?.medUploadSome || '已上传 {n} 个文件，失败 {failed} 个').replace('{n}', () => String(uploaded.length)).replace('{failed}', () => String(failed)) : (uiWords?.medUploaded || '已上传 {n} 个文件').replace('{n}', () => String(uploaded.length)), { type: 'success' });
                }
            }
        });
    }

    // syncMultiBar 刷新多选状态条（单选模式下整条隐藏）。
    function syncMultiBar(): void {
        if (!modal) { return; }
        var bar = modal.querySelector<HTMLElement>('[data-pick-multi]');
        if (!bar) { return; }
        bar.hidden = !state.multi;
        if (!state.multi) { return; }
        var count = bar.querySelector<HTMLElement>('[data-pick-count]');
        if (count) { count.textContent = String(state.picked!.length); }
        var confirm = bar.querySelector<HTMLButtonElement>('[data-pick-confirm]');
        if (confirm) { confirm.disabled = state.picked!.length === 0; }
    }

    function closeModal(): void {
        clearTimeout(searchTimer);
        searchTimer = undefined;
        if (gridAbort) { gridAbort.abort(); gridAbort = null; }
        gridReqSeq += 1;
        if (modal) { modal.hidden = true; }
        renderDetail(null);
        pickHandler = null;
        if (lastOpener && lastOpener.isConnected) {
            try { lastOpener.focus({ preventScroll: true }); } catch (_) { lastOpener.focus(); }
        }
        lastOpener = null;
    }

    var gridReqSeq = 0;
    var gridAbort: AbortController | null = null;
    var searchTimer: number | undefined;
    var lastOpener: HTMLElement | null = null;

    function loadGrid(): void {
        if (!modal) { return; }
        var grid = modal.querySelector<HTMLElement>('[data-pick-grid]')!;
        var info = modal.querySelector<HTMLElement>('[data-pick-info]')!;
        var prev = modal.querySelector<HTMLButtonElement>('[data-pick-prev]')!;
        var next = modal.querySelector<HTMLButtonElement>('[data-pick-next]')!;
        prev.disabled = next.disabled = true;
        if (gridAbort) { gridAbort.abort(); gridAbort = null; }
        var ac = typeof AbortController === 'function' ? new AbortController() : null;
        gridAbort = ac;
        var seq = ++gridReqSeq;
        grid.innerHTML = '<p class="media-pick-empty">…</p>';
        if (!Number.isSafeInteger(state.page) || !Number.isSafeInteger(state.limit) ||
            (state.categoryId !== undefined && !Number.isSafeInteger(state.categoryId))) return;
        const params: MediaList['input'] = {page: `${BigInt(state.page)}`, limit: `${BigInt(state.limit)}`};
        // all 表示不加类型过滤。
        if (state.fileType && state.fileType !== 'all') params.file_type = state.fileType;
        if (state.search) params.search = state.search;
        if (state.categoryId) params.category_id = `${BigInt(state.categoryId)}`;
        fetch(listPath + '?' + new URLSearchParams(params), { credentials: 'same-origin', redirect: 'error', signal: ac ? ac.signal : undefined })
            .then(WBUI.writeBase!.readJSON)
            .then(function (j) {
                if (seq !== gridReqSeq) { return; }
                if (j.code !== 200 || !validList(j.data)) throw new Error();
                var list = j.data.list || [];
                var paging = j.data.pagination;
                state.paging = paging;
                state.page = paging.Page;
                state.limit = paging.Limit;
                prev.disabled = !paging.HasPrev;
                next.disabled = !paging.HasNext;
                grid.innerHTML = '';
                if (!list.length) {
                    var emptyWrap = document.createElement('div');
                    emptyWrap.className = 'media-pick-empty';
                    var emptyText = document.createElement('p');
                    emptyText.textContent = state.search ? (uiWords?.medNoMatches || '没有匹配的媒体') : (uiWords?.medPickerEmpty || '媒体库还是空的，先上传一张吧');
                    var emptyBtn = document.createElement('button');
                    emptyBtn.type = 'button';
                    emptyBtn.className = 'btn btn-sm btn-primary';
                    emptyBtn.textContent = (uiWords?.medUpload || '上传媒体');
                    emptyBtn.addEventListener('click', function () {
                        var fi = modal && modal.querySelector<HTMLInputElement>('[data-pick-file]');
                        if (fi) { fi.value = ''; fi.click(); }
                    });
                    emptyWrap.appendChild(emptyText);
                    emptyWrap.appendChild(emptyBtn);
                    grid.appendChild(emptyWrap);
                }
                list.forEach(function (item) {
                    var cell = document.createElement('button');
                    cell.type = 'button';
                    cell.className = 'media-pick-cell';
                    cell.title = item.file_name || '';
                    var img = document.createElement('img');
                    img.alt = item.file_name || '';
                    img.loading = 'lazy';
                    img.src = item.url;
                    cell.appendChild(img);

                    // 文件名行：搜索之后要能一眼核对「这张是不是我要的」，只靠 hover 提示不够
                    //（鼠标常驻在图上的时候看不到别的图叫什么）。长名单行截断 + title 给全称。
                    var name = document.createElement('span');
                    name.className = 'media-pick-name';
                    name.textContent = item.file_name || '';
                    name.title = item.file_name || '';
                    cell.appendChild(name);
                    if (state.picked!.indexOf(item.url) >= 0) {
                        cell.classList.add('is-picked');
                    }
                    cell.setAttribute('data-pick-url', item.url);
                    cell.addEventListener('click', function () {
                        // 点图 = 选中它 + 右侧显示详情（大图与尺寸），**不关窗**。
                        // 要不要用这张，由详情区的按钮决定 —— 原来的「点一下就选中并关闭」
                        // 让人来不及看图有多大、是不是要找的那张。
                        var at = state.picked!.indexOf(item.url);
                        if (state.multi) {
                            if (at >= 0) {
                                state.picked!.splice(at, 1);
                                delete pickedItems[item.url];
                            } else {
                                state.picked!.push(item.url);
                                pickedItems[item.url] = item;
                            }
                        } else {
                            state.picked = at >= 0 ? [] : [item.url];
                            pickedItems = {};
                            if (at < 0) { pickedItems[item.url] = item; }
                        }
                        syncPickedCells();
                        syncMultiBar();
                        renderDetail(at >= 0 && !state.multi ? null : item);
                    });
                    grid.appendChild(cell);
                });
                info.textContent = (uiWords?.medPickerPage || '共 {count} 项 · 第 {page}/{pages} 页').replace('{page}', () => String(paging.Page)).replace('{pages}', () => String(paging.Pages)).replace('{count}', () => String(paging.Total));
            })
            .catch(function (err) {
                if (seq !== gridReqSeq) { return; }
                if (err && (err as { name?: string }).name === 'AbortError') { return; }
                grid.innerHTML = '';
                var errWrap = document.createElement('div');
                errWrap.className = 'media-pick-empty';
                errWrap.setAttribute('role', 'alert');
                var errMsg = document.createElement('p');
                errMsg.textContent = (uiWords?.medLoadFail || '媒体库加载失败');
                var retryBtn = document.createElement('button');
                retryBtn.type = 'button';
                retryBtn.className = 'btn btn-sm';
                retryBtn.setAttribute('data-pick-retry', '');
                retryBtn.textContent = (uiWords?.ufRetry || '重试');
                retryBtn.addEventListener('click', function () { loadGrid(); });
                errWrap.appendChild(errMsg);
                errWrap.appendChild(retryBtn);
                grid.appendChild(errWrap);
            });
    }


    // ---------- 分类树（左栏）----------
    // 自己渲染而不是复用 media-lib.js 的 renderTree：那一份要在页面里先加载 media-lib.js，
    // 而本控件的约定是「不依赖 MediaLib」（见文件头）—— 一个选图框不该绑定别的脚本的加载顺序。
    // loadTree 加载分类树。
    //
    // 权限：/api/media/category/tree 要 media:category_tree —— 而本面板的调用方是
    // **任意后台编辑页**（商品 / 文章 / 图集），编辑者不一定有这个权限。
    // 所以拿不到时**整栏隐去**（退回两栏），而不是把 403 显示成「分类加载失败」：
    // 对他而言那不是错误，只是「没有分类可筛」。报错会让人以为面板坏了。
    function loadTree(): void {
        if (!modal) { return; }
        var box = modal.querySelector<HTMLElement>('[data-pick-tree]');
        if (!box) { return; }
        fetch(treePath, { credentials: 'same-origin', redirect: 'error' })
            .then(WBUI.writeBase!.readJSON)
            .then(function (j) {
                const nodes = j.data === null ? [] : j.data;
                if (j.code !== 200 || !validTree(nodes)) throw new Error();
                tree = nodes;
                showTreePanel();
                try {
                    renderTreeBox();
                } catch (err) {
                    // 「渲染出错」与「没有分类」是两件事：混在一个 catch 里会让前者静默变成后者 ——
                    // 分类明明有（接口 200），面板却当自己没权限。日志分开是为了下次能一眼分清。
                    console.error('[media-pick] 分类树渲染失败', err);
                    hideTreePanel();
                }
            })
            .catch(function (err) {
                console.error('[media-pick] 分类树加载失败', err);
                hideTreePanel();
            });
    }

    function showTreePanel(): void {
        if (!modal) { return; }
        var panel = modal.querySelector<HTMLElement>('[data-pick-tree-panel]');
        if (panel) {
            panel.hidden = false;
        }
        var body = modal.querySelector<HTMLElement>('[data-pick-body]');
        if (body) {
            body.classList.remove('is-no-tree');
        }
    }

    // hideTreePanel 隐去左栏（三栏变两栏，仅在无分类树权限或接口失败时调用）。
    function hideTreePanel(): void {
        if (!modal) { return; }
        var panel = modal.querySelector<HTMLElement>('[data-pick-tree-panel]');
        if (panel) {
            panel.hidden = true;
        }
        var body = modal.querySelector<HTMLElement>('[data-pick-body]');
        if (body) {
            body.classList.add('is-no-tree');
        }
    }

    function renderTreeBox(): void {
        if (!modal) { return; }
        var box = modal.querySelector<HTMLElement>('[data-pick-tree]');
        if (!box) { return; }
        // 闭包里会再用到，先固定成非空别名（var 的收窄在回调里会失效）。
        var boxEl: HTMLElement = box;
        var search = modal.querySelector<HTMLInputElement>('[data-pick-tree-search]');
        var kw = (search && search.value ? search.value : '').trim().toLowerCase();
        boxEl.innerHTML = '';

        var all = document.createElement('button');
        all.type = 'button';
        all.className = 'media-pick-tree-node' + (state.categoryId ? '' : ' is-selected');
        all.textContent = (uiWords?.medTreeAll || '全部');
        all.addEventListener('click', function () { selectCategory(0); });
        boxEl.appendChild(all);

        var rendered = 0;
        function appendNodes(nodes: MediaCategoryNode[], depth: number): void {
            (nodes || []).forEach(function (node) {
                var name = node.category_name || '';
                var matched = !kw || name.toLowerCase().indexOf(kw) >= 0;
                if (matched) {
                    var btn = document.createElement('button');
                    btn.type = 'button';
                    btn.className = 'media-pick-tree-node' + (state.categoryId === node.id ? ' is-selected' : '');
                    btn.textContent = (depth > 0 ? '  '.repeat(depth) + '└ ' : '') + name;
                    btn.addEventListener('click', function () { selectCategory(node.id); });
                    boxEl.appendChild(btn);
                    rendered += 1;
                }
                if (Array.isArray(node.children) && node.children.length) {
                    appendNodes(node.children, depth + 1);
                }
            });
        }
        appendNodes(tree || [], 0);

        if (!rendered && !(tree && tree.length)) {
            var hint = document.createElement('p');
            hint.className = 'text-mute text-sm';
            hint.textContent = (uiWords?.medNoCats || '暂无分类');
            boxEl.appendChild(hint);
        }
    }

    function selectCategory(id?: number): void {
        state.categoryId = id || 0;
        state.page = 1;
        renderTreeBox();
        loadGrid();
    }

    // ---------- 详情（右栏）----------
    function fmtSize(bytes?: number | null): string {
        var n = Number(bytes || 0);
        if (!n) { return '—'; }
        if (n < 1024) { return n + ' B'; }
        if (n < 1024 * 1024) { return (n / 1024).toFixed(1) + ' KB'; }
        return (n / 1024 / 1024).toFixed(1) + ' MB';
    }

    function renderDetail(item: WBMediaItem | null): void {
        if (!modal) { return; }
        var panel = modal.querySelector<HTMLElement>('[data-pick-detail]');
        var body = modal.querySelector<HTMLElement>('[data-pick-detail-body]');
        if (!panel || !body) { return; }
        if (!item) {
            panel.hidden = true;
            body.innerHTML = '';
            return;
        }
        panel.hidden = false;
        body.innerHTML = '';

        var img = document.createElement('img');
        img.className = 'media-pick-detail-img';
        img.src = item.url;
        img.alt = item.file_name || '';
        body.appendChild(img);

        // 尺寸不取接口字段：列表接口不返回 width/height（详情接口才返回），
        // 显示成「0 × 0」比不显示更误导。改从图片自身读（load 后就有了），
        // 读不到就留「—」——它标的是「这张图的像素尺寸」，前端本来就知道得更准。
        var kv: Array<[string, string, string?]> = [
            [(uiWords?.medFilterLabel || '文件名'), item.file_name || ''],
            [(uiWords?.medColType || '类型'), item.mime_type || ''],
            [(uiWords?.medDimensions || '尺寸'), '—', 'dimensions'],
            [(uiWords?.medFileSize || '体积'), fmtSize(item.file_size)]
        ];
        var dl = document.createElement('dl');
        dl.className = 'media-pick-detail-kv';
        var sizeDD: HTMLElement | null = null;
        kv.forEach(function (pair) {
            var dt = document.createElement('dt');
            dt.textContent = pair[0];
            var dd = document.createElement('dd');
            dd.textContent = pair[1] || '—';
            if (pair[2] === 'dimensions') { sizeDD = dd; }
            dl.appendChild(dt);
            dl.appendChild(dd);
        });
        body.appendChild(dl);
        img.addEventListener('load', function () {
            if (sizeDD && img.naturalWidth) {
                sizeDD.textContent = img.naturalWidth + ' × ' + img.naturalHeight;
            }
        });

        var act = document.createElement('button');
        act.type = 'button';
        act.className = 'btn btn-primary media-pick-detail-act';
        act.textContent = state.multi ? (uiWords?.wbAddSelection || '加入选择') : (uiWords?.medUse || '选用这张');
        act.addEventListener('click', function () {
            if (state.multi) {
                if (state.picked!.indexOf(item.url) < 0) {
                    state.picked!.push(item.url);
                }
                syncPickedCells();
                syncMultiBar();
                return;
            }
            // 回调带完整 item：附件行要拿文件名当链接文字，光有 url 不够。
            if (pickHandler) { pickHandler(item.url, item); }
            closeModal();
        });
        body.appendChild(act);
    }

    // syncPickedCells 按 state.picked 刷新网格里的选中态。
    function syncPickedCells(): void {
        if (!modal) { return; }
        var cells = modal.querySelectorAll('[data-pick-url]');
        Array.prototype.forEach.call(cells, function (cell: Element) {
            var url = cell.getAttribute('data-pick-url');
            if (state.picked!.indexOf(url as string) >= 0) {
                cell.classList.add('is-picked');
            } else {
                cell.classList.remove('is-picked');
            }
        });
    }

    // ---------- 对外接口 ----------
    // 打开媒体选择器（onPick(相对URL)）。两个调用方：本文件的媒体字段控件、富文本插图的
    // rich-editor/image.js —— 图片选择器只该有一份 UI，两边各写一套会立刻分叉
    //（一边能搜能翻页、另一边只能粘贴地址）。
    // opts.fileType：'image'（默认）| 'all' | 'video' | 'document'。
    // 回调第二个参数是完整 item（文件名/类型/体积），附件插入要用它。
    WBUI.openMediaPicker = function (onPick, opts?) {
        openModal(onPick as MediaPickFn, opts || {});
    };
    // 多选入口（onPick(urls, items)）。图集只用 urls；附件要 id，读第二个参数。
    WBUI.openMediaPickerMulti = function (onPick, opts?) {
        var merged = opts || {};
        merged.multi = true;
        openModal(onPick as MediaPickFn, merged);
    };

    // ---------- 控件注册 ----------

    WBUI.register(function (scope) {
        WBUI.$$('[data-media-field]', scope).forEach(function (root) {
            if (!WBUI.markOnce(root, 'MediaField')) { return; }
            var pick = root.querySelector<HTMLElement>('[data-media-pick]');
            var clear = root.querySelector<HTMLElement>('[data-media-clear]');
            var input = root.querySelector<HTMLInputElement>('[data-media-input]');
            if (pick) {
                pick.addEventListener('click', function () {
                    openModal(function (url, item) { applyValue(root, url as string, item as WBMediaItem | undefined); });
                });
            }
            if (clear) {
                clear.addEventListener('click', function () { applyValue(root, ''); });
            }
            if (input) {
                // 手敲/粘贴地址后立即出预览，不用等保存。
                input.addEventListener('change', function () { renderPreview(root); });
                input.addEventListener('blur', function () { renderPreview(root); });
            }
            renderPreview(root);
        });
    });
})(window as WBUIGlobalHost);
