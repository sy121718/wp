/**
 * media-admin.js — 后台媒体库页面逻辑（左树右库）。
 * 依赖 media-lib.js（MediaLib）。
 */

/** 媒体库页面状态。 */
interface MediaAdminState {
    page: number;
    limit: number;
    type: string;
    categoryId: number;
    categoryName: string;
    search: string;
    view: 'grid' | 'list';
    tree: MediaCategoryNode[];
    /** 分类折叠状态（id -> true）。 */
    collapsed: Record<string, boolean>;
    /** 详情侧栏附件。 */
    selected: MediaAttachment | null;
    /** 仅当前列表页的勾选集合（id -> true）。 */
    checked: Record<string, boolean>;
    items: MediaAttachment[];
    requestId: number;
    /** 分类 → 附件数（后续可按需扩展）。 */
    counts: Record<string, number>;
}

(function () {
    'use strict';
    // 运行时守卫保留原语义：库未加载就早退；收窄后的类型供下方直接使用。
    var lib = window.MediaLib as MediaLibApi | undefined;
    if (!lib) return;
    const M: MediaLibApi = lib;

    var state: MediaAdminState = {
        page: 1,
        limit: 24,
        type: 'all',
        categoryId: 0,
        categoryName: '全部',
        search: '',
        view: 'grid',
        tree: [],
        collapsed: {},   // 分类折叠状态（id -> true）
        selected: null,   // 详情侧栏附件
        checked: {},      // 仅当前列表页的勾选集合（id -> true）
        items: [],
        requestId: 0,
        counts: {}        // 分类 → 附件数（后续可按需扩展）
    };

    /** 按 id 取元素：调用点沿用「元素一定存在」的原假设，只补类型。 */
    function byId<T extends HTMLElement>(id: string): T {
        return document.getElementById(id) as T;
    }

    // ---------- 系统对话框收敛 ----------
    // 页面上只剩 confirm()/alert() 还是「系统原生」的样子：样式不可控、会冻结整页、
    // 在嵌入 / 自动化环境里直接被吞掉（用户点删除看到的就是它）。统一走基座控件
    // （js/ui/confirm.js 的同一个 <dialog>）；基座缺席时退回原生，功能不丢。
    // 两条反馈通道，强度不同：
    //   notify  —— 非模态轻提示（WBUI.toast）：操作做完了、复制成功这类顺带反馈；
    //   notifyError —— 模态（WBUI.alert）：失败必须被看到，不能几秒后自己溜走。
    // 两者都退回原生 alert 兜底，基座缺席时反馈不丢。
    function notify(message: string, opts?: WBToastOptions): void {
        if (window.WBUI && WBUI.toast) { WBUI.toast(message, opts); return; }
        window.alert(message);
    }
    function notifyError(message: string): void {
        if (window.WBUI && WBUI.alert) { WBUI.alert(message, { title: '操作失败' }); return; }
        window.alert(message);
    }
    // busy 薄封装：基座缺席时退回最朴素的「禁用 + 恢复」，至少挡住重复提交。
    function busy(btn: HTMLButtonElement, opts?: WBBusyOptions): () => void {
        if (window.WBUI && WBUI.busy) { return WBUI.busy(btn, opts); }
        btn.disabled = true;
        return function () { btn.disabled = false; };
    }
    function ask(message: string, onOk: () => void, opts?: WBConfirmOptions): void {
        if (window.WBUI && WBUI.confirm) { WBUI.confirm(message, onOk, opts); return; }
        if (window.confirm(message)) { onOk(); }
    }

    // ---------- 分类树 ----------
    function loadTree() {
        M.api<MediaCategoryNode[]>('category/tree').then(function (tree) {
            state.tree = tree || [];
            renderTree();
            renderCatOptions();
        }).catch(function (err: Error) { console.error(err); });
    }

    function renderTree() {
        var box = document.getElementById('ml-tree');
        if (!box) return;
        var kw = (document.getElementById('ml-tree-search') as HTMLInputElement | null)?.value || '';
        var tree = M.filterTree(state.tree, kw.trim().toLowerCase());
        // 「全部」根节点。
        var allRow = document.createElement('div');
        allRow.className = 'media-tree-node is-root' + (state.categoryId === 0 ? ' is-selected' : '');
        var allLabel = document.createElement('span');
        allLabel.className = 'media-tree-label';
        allLabel.textContent = '全部';
        allLabel.addEventListener('click', function () { selectCategory(0, '全部'); });
        allRow.appendChild(allLabel);
        box.innerHTML = '';
        box.appendChild(allRow);
        // 树（管理模式）。
        var ul = document.createElement('ul');
        ul.className = 'media-tree-children';
        M.renderTree(ul, tree, {
            selectedId: state.categoryId,
            collapsed: state.collapsed,
            manage: true,
            onToggle: function (id, caret) {
                state.collapsed[id] = !state.collapsed[id];
                caret.classList.toggle('is-collapsed', state.collapsed[id]);
                var sub = caret.parentElement!.nextElementSibling;
                if (sub) sub.classList.toggle('is-collapsed', state.collapsed[id]);
            },
            onSelect: selectCategory,
            onAdd: function (parentId) { openCatModal(null, parentId); },
            onEdit: function (node) { openCatModal(node); },
            onDelete: function (node) {
                ask('删除分类「' + ((node.category_name || node.name) as string) + '」？该分类下的附件将移入未分类。', function () {
                    M.api('category/delete', { method: 'POST', body: { id: node.id } }).then(function () {
                        if (state.categoryId === node.id) selectCategory(0, '全部');
                        loadTree();
                    }).catch(function (err: Error) { notifyError(err.message); });
                }, { title: '删除分类', ok: '删除', danger: true });
            }
        });
        box.appendChild(ul);
    }

    function selectCategory(id: number, name?: string) {
        state.categoryId = id;
        state.categoryName = name || '全部';
        state.page = 1;
        clearSelection();
        renderTree();
        loadList();
    }

    // ---------- 列表 ----------
    function loadList() {
        var requestId = ++state.requestId;
        var grid = document.getElementById('ml-grid');
        var tableBody = document.getElementById('ml-table-body');
        var empty = document.getElementById('ml-empty');
        if (grid) grid.innerHTML = '<p class="media-empty">加载中…</p>';
        M.list({
            page: state.page, limit: state.limit,
            type: state.type, categoryId: state.categoryId, search: state.search
        }).then(function (res) {
            if (requestId !== state.requestId) return;
            var list = res.list || [];
            var total = res.total || 0;
            state.items = list;
            var visibleIds = new Set(list.map(function (item) { return String(item.id); }));
            Object.keys(state.checked).forEach(function (id) {
                if (!visibleIds.has(id)) delete state.checked[id];
            });
            renderGrid(list);
            renderTable(list);
            refreshSelection();
            var has = list.length > 0;
            if (grid) grid.hidden = !has || state.view !== 'grid';
            if (tableBody) tableBody.closest<HTMLElement>('.media-table-wrap')!.hidden = !has || state.view !== 'list';
            if (empty) empty.hidden = has;
            document.querySelector<HTMLElement>('.media-grid-select')!.hidden = !has || state.view !== 'grid';
            renderPager(total);
        }).catch(function (err: Error) {
            if (requestId !== state.requestId) return;
            state.items = [];
            clearSelection();
            if (grid) { grid.textContent = '加载失败：' + err.message; grid.hidden = state.view !== 'grid'; }
            if (tableBody) tableBody.closest<HTMLElement>('.media-table-wrap')!.hidden = true;
            if (empty) empty.hidden = true;
            document.querySelector<HTMLElement>('.media-grid-select')!.hidden = true;
            document.getElementById('ml-pager')!.hidden = true;
        });
    }

    function renderGrid(list: MediaAttachment[]) {
        const grid = document.getElementById('ml-grid');
        if (!grid) return;
        grid.innerHTML = '';
        list.forEach(function (item) {
            var card = document.createElement('div');
            card.className = 'media-card';
            var check = document.createElement('input');
            check.type = 'checkbox';
            check.className = 'media-card-check';
            check.dataset.mlCheckItem = String(item.id);
            check.setAttribute('aria-label', '选择 ' + (item.file_name || '附件'));
            check.checked = !!state.checked[String(item.id)];
            card.appendChild(check);
            var thumb = document.createElement('div');
            thumb.className = 'media-card-thumb';
            var imgUrl = M.thumbUrl(item);
            if (imgUrl) {
                var img = document.createElement('img');
                // 非首屏缩略图交给浏览器原生懒加载：网格一次渲染 24 张，屏幕外的图
                // 没有理由和首屏抢带宽。尺寸与 URL、替代文本不变，布局靠
                // .media-card-thumb 的固定高度占位（资源未到时也不塌）。
                img.loading = 'lazy';
                img.decoding = 'async';
                img.src = imgUrl; img.alt = item.file_name || '';
                thumb.appendChild(img);
            } else {
                thumb.innerHTML = '<span class="media-card-type">' + M.typeLabel(item.file_type as string) + '</span>';
            }
            var name = document.createElement('div');
            name.className = 'media-card-name';
            name.textContent = item.file_name || '';
            card.appendChild(thumb); card.appendChild(name);
            card.addEventListener('click', function (e) {
                if (e.target !== check) openDetail(item);
            });
            grid.appendChild(card);
        });
    }

    function renderTable(list: MediaAttachment[]) {
        const body = document.getElementById('ml-table-body');
        if (!body) return;
        body.innerHTML = '';
        list.forEach(function (item) {
            var tr = document.createElement('tr');
            var tdCheck = document.createElement('td');
            var check = document.createElement('input');
            check.type = 'checkbox';
            check.dataset.mlCheckItem = String(item.id);
            check.setAttribute('aria-label', '选择 ' + (item.file_name || '附件'));
            check.checked = !!state.checked[String(item.id)];
            tdCheck.appendChild(check);
            tr.appendChild(tdCheck);
            var tdFile = document.createElement('td');
            tdFile.textContent = item.file_name || '';
            var tdCat = document.createElement('td');
            tdCat.textContent = catName(item.category_id);
            var tdType = document.createElement('td'); tdType.textContent = M.typeLabel(item.file_type as string);
            var tdSize = document.createElement('td'); tdSize.textContent = M.formatSize(item.file_size);
            var tdTime = document.createElement('td'); tdTime.textContent = M.formatTime(item.create_time);
            var tdOps = document.createElement('td');
            var btn = document.createElement('button'); btn.type = 'button'; btn.className = 'btn btn-sm'; btn.textContent = '详情';
            btn.addEventListener('click', function () { openDetail(item); });
            tdOps.className = 'col-actions';
            tdOps.appendChild(btn);
            tr.classList.toggle('is-selected', !!state.checked[String(item.id)]);
            tr.appendChild(tdFile); tr.appendChild(tdCat); tr.appendChild(tdType); tr.appendChild(tdSize); tr.appendChild(tdTime); tr.appendChild(tdOps);
            body.appendChild(tr);
        });
    }

    function catName(id?: number): string {
        function find(nodes: MediaCategoryNode[]): string | null {
            for (var i = 0; i < nodes.length; i++) {
                if (nodes[i].id === id) return nodes[i].category_name || nodes[i].name || null;
                var hit: string | null = find(nodes[i].children || []);
                if (hit) return hit;
            }
            return null;
        }
        return find(state.tree) || '未分类';
    }

    function renderPager(total: number) {
        var pager = document.getElementById('ml-pager');
        if (!pager) return;
        var pages = Math.max(1, Math.ceil(total / state.limit));
        pager.hidden = pages <= 1;
        byId<HTMLElement>('ml-page-info').textContent = '第 ' + state.page + ' / ' + pages + ' 页 · 共 ' + total + ' 项';
        byId<HTMLButtonElement>('ml-prev').disabled = state.page <= 1;
        byId<HTMLButtonElement>('ml-next').disabled = state.page >= pages;
    }

    // ---------- 详情侧栏 ----------
    // 详情面板里的控件外观统一走基座类（form-input / form-select / form-textarea）。
    // media-lib.css 不再为这个容器里的控件兜底外观：上一轮「清理容器兜底」漏掉的正是
    // 这批**动态生成**的控件 —— 模板门禁（admin_form_base_test.go）只扫模板，扫不到这里。
    // 新增字段一律经 mkBaseControl 创建，别再裸写 createElement；判据见
    // internal/templates/media_admin_js_base_test.go。
    function mkBaseControl(tag: string, baseClass: string): HTMLElement {
        var el = document.createElement(tag);
        el.className = baseClass;
        return el;
    }
    function openDetail(item: MediaAttachment) {
        state.selected = item;
        const panel = document.getElementById('ml-detail');
        const body = document.getElementById('ml-detail-body');
        if (!panel || !body) return;
        panel.hidden = false;
        var extra = M.parseExtra(item);
        var imgUrl = M.thumbUrl(item);
        body.innerHTML = '';
        if (imgUrl) {
            var img = document.createElement('img');
            img.className = 'media-detail-img';
            img.src = imgUrl; img.alt = item.file_name || '';
            body.appendChild(img);
        }
        // 字段表单。
        var fields = [
            { key: 'file_name', label: '文件名', type: 'text', value: item.file_name || '' },
            { key: 'category_id', label: '分类', type: 'category', value: item.category_id || 0 },
            { key: 'alt', label: '替代文本 (alt)', type: 'text', value: extra.alt },
            { key: 'title', label: '标题', type: 'text', value: extra.title },
            { key: 'description', label: '说明', type: 'textarea', value: extra.description }
        ];
        var form = document.createElement('div');
        var inputs: Record<string, HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement> = {};
        fields.forEach(function (f) {
            var wrap = document.createElement('div'); wrap.className = 'media-detail-field';
            var label = document.createElement('label'); label.textContent = f.label; wrap.appendChild(label);
            var input: HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement;
            if (f.type === 'textarea') {
                input = mkBaseControl('textarea', 'form-textarea') as HTMLTextAreaElement; input.rows = 3;
            } else if (f.type === 'category') {
                input = mkBaseControl('select', 'form-select') as HTMLSelectElement;
                var optAll = document.createElement('option'); optAll.value = '0'; optAll.textContent = '未分类';
                input.appendChild(optAll);
                (function fill(nodes: MediaCategoryNode[], depth: number) {
                    nodes.forEach(function (n) {
                        var o = document.createElement('option');
                        o.value = String(n.id);
                        o.textContent = (depth ? '　'.repeat(depth) : '') + (n.category_name || n.name || '');
                        input.appendChild(o);
                        fill(n.children || [], depth + 1);
                    });
                })(state.tree, 0);
                input.value = String(f.value || 0);
            } else {
                input = mkBaseControl('input', 'form-input') as HTMLInputElement; input.type = 'text';
            }
            input.value = f.value == null ? '' : String(f.value);
            inputs[f.key] = input;
            wrap.appendChild(input);
            form.appendChild(wrap);
        });
        body.appendChild(form);
        // 元数据与操作。
        var meta = document.createElement('div');
        meta.className = 'media-detail-meta';
        // mime_type 来自上传方提交的 multipart Content-Type（上传方可完全控制），
        // 属于不可信输入：必须用 textContent 逐格填充，绝不拼进 innerHTML。
        var metaType = document.createElement('div');
        metaType.textContent = '类型：' + M.typeLabel(item.file_type || '') + (item.mime_type ? '（' + item.mime_type + '）' : '');
        var metaSize = document.createElement('div');
        metaSize.textContent = '大小：' + M.formatSize(item.file_size);
        var metaTime = document.createElement('div');
        metaTime.textContent = '上传时间：' + M.formatTime(item.create_time);
        meta.appendChild(metaType);
        meta.appendChild(metaSize);
        meta.appendChild(metaTime);
        // 变体状态徽标行（thumb/medium/webp），数据来自 detail 接口的 variants。
        var variantRow = document.createElement('div');
        variantRow.className = 'media-variant-badges';
        meta.appendChild(variantRow);
        function renderVariantBadges(variants?: MediaVariant[]) {
            variantRow.innerHTML = '';
            var labels: Record<string, string> = { thumb: '缩略图', medium: 'medium', webp: 'webp' };
            var texts: Record<string, string> = { pending: '排队中', processing: '生成中', ready: '就绪', failed: '失败' };
            (variants || []).forEach(function (v) {
                var b = document.createElement('span');
                b.className = 'media-variant-badge is-' + (v.status || 'pending');
                b.title = (v.width && v.height ? v.width + '×' + v.height + ' ' : '') + M.formatSize(v.file_size);
                b.textContent = (labels[v.variant_type || ''] || v.variant_type) + '·' + (texts[v.status || ''] || v.status);
                variantRow.appendChild(b);
            });
        }
        // 拉详情拿变体状态（列表项不含 variants）。
        M.api<MediaAttachment>('detail?id=' + item.id).then(function (fresh) {
            item.variants = (fresh && fresh.variants) || [];
            renderVariantBadges(item.variants);
        }).catch(function () { /* 变体状态拉取失败不打断详情 */ });
        var urlRow = document.createElement('div');
        urlRow.className = 'media-detail-url';
        const urlInput = mkBaseControl('input', 'form-input') as HTMLInputElement;
        urlInput.type = 'text'; urlInput.readOnly = true; urlInput.value = item.url || '';
        var copyBtn = document.createElement('button'); copyBtn.type = 'button'; copyBtn.className = 'btn btn-sm'; copyBtn.textContent = '复制';
        copyBtn.addEventListener('click', function () { urlInput.select(); document.execCommand('copy'); notify('已复制 URL'); });
        urlRow.appendChild(urlInput); urlRow.appendChild(copyBtn);
        body.appendChild(meta); body.appendChild(urlRow);
        // 保存 / 删除。
        var actions = document.createElement('div');
        actions.className = 'media-detail-actions';
        var saveBtn = document.createElement('button'); saveBtn.type = 'button'; saveBtn.className = 'btn btn-primary'; saveBtn.textContent = '保存';
        saveBtn.addEventListener('click', function () {
            var body2 = {
                id: item.id,
                file_name: inputs.file_name.value.trim(),
                category_id: Number(inputs.category_id.value || 0),
                alt: inputs.alt.value.trim(),
                title: inputs.title.value.trim(),
                description: inputs.description.value.trim()
            };
            M.api('update', { method: 'POST', body: body2 }).then(function () {
                notify('已保存');
                state.selected = null;
                panel.hidden = true;
                loadList();
            }).catch(function (err: Error) { notifyError(err.message); });
        });
        var delBtn = document.createElement('button'); delBtn.type = 'button'; delBtn.className = 'btn btn-danger'; delBtn.textContent = '删除';
        delBtn.addEventListener('click', function () {
            ask('确定删除「' + (item.file_name || '') + '」？', function () {
                M.api('delete', { method: 'POST', body: { id: item.id } }).then(function () {
                    state.selected = null;
                    panel.hidden = true;
                    delete state.checked[String(item.id)];
                    loadList();
                }).catch(function (err: Error) { notifyError(err.message); });
            }, { title: '删除附件', ok: '删除', danger: true });
        });
        actions.appendChild(saveBtn); actions.appendChild(delBtn);
        body.appendChild(actions);
        // 变体与资源包操作（048 改造）。
        var varActions = document.createElement('div');
        varActions.className = 'media-detail-actions';
        var dlBtn = document.createElement('button');
        dlBtn.type = 'button'; dlBtn.className = 'btn btn-secondary';
        dlBtn.textContent = '下载资源包';
        dlBtn.title = '原图 + webp + 缩略图 + medium 打包 zip 下载';
        dlBtn.addEventListener('click', function () {
            window.open('/api/media/download?id=' + item.id, '_blank');
        });
        var regenBtn = document.createElement('button');
        regenBtn.type = 'button'; regenBtn.className = 'btn';
        regenBtn.textContent = '重新生成变体';
        regenBtn.addEventListener('click', function () {
            // 忙碌态交给基座：它记住「原来是否禁用」，且成功/失败都恢复 ——
            // 手写版在 catch 里漏一次，按钮就永久卡在禁用（这里原来靠 finally 兜）。
            var done = busy(regenBtn, { label: '生成中…' });
            M.api<MediaVariant[]>('variants/generate', { method: 'POST', body: { id: item.id } })
                .then(function (variants) {
                    notify('变体生成完成');
                    renderVariantBadges(variants || []);
                    loadList();
                })
                .catch(function (err: Error) { notifyError(err.message); })
                .finally(done);
        });
        varActions.appendChild(dlBtn); varActions.appendChild(regenBtn);
        body.appendChild(varActions);
    }

    // ---------- 上传 ----------
    async function uploadFiles(files: FileList | null | undefined, categoryID: number) {
        var list = document.getElementById('ml-upload-list');
        var saved = false;
        // 上传接口每次登记一个附件；多选时按文件分别确认，不能把第一条回执算作全部成功。
        for (var file of Array.from(files || []) as File[]) {
            var form = new FormData();
            form.append('file', file);
            if (categoryID) form.append('category_id', String(categoryID));
            var row = document.createElement('div');
            row.setAttribute('role', 'status');
            row.textContent = file.name + '：上传中…';
            list!.appendChild(row);
            try {
                var r = await fetch('/api/media/upload', { method: 'POST', headers: M.apiHeaders({}), body: form });
                var receipt: MediaApiEnvelope = await r.json();
                if (!r.ok || receipt.code !== 200) throw new Error(receipt.message || '上传未成功');
                var data = receipt.data as MediaAttachment | undefined;
                if (!data || !data.id) throw new Error('未收到附件记录');
                row.textContent = file.name + '：上传完成';
                saved = true;
            } catch (err) {
                row.textContent = file.name + '：上传失败：' + (err as Error).message;
            }
        }
        if (saved) { loadTree(); loadList(); }
    }

    // 弹窗开合交给基座控件（js/ui/modal.js）：焦点陷阱、Esc、遮罩点击、关闭后焦点归还
    // 都由它负责。这里只留「打开前先把选项渲染好」这类业务动作 —— 顺序不能反：
    // 先渲染选项再打开，打开时的扫描才能把新渲染的 select 一并增强。
    function openUpload() {
        byId<HTMLElement>('ml-upload-list').replaceChildren();
        renderCatOptions(byId<HTMLSelectElement>('ml-upload-category'));
        openModal('ml-upload-modal');
    }
    function closeUpload() {
        closeModal('ml-upload-modal');
    }

    // ---------- 分类弹窗 ----------
    function openCatModal(node: MediaCategoryNode | null, defaultParent?: number) {
        if (!document.getElementById('ml-cat-modal')) return;
        byId<HTMLElement>('ml-cat-title').textContent = node ? '编辑分类' : '新建分类';
        byId<HTMLInputElement>('ml-cat-id').value = node ? String(node.id) : '';
        renderCatOptions(byId<HTMLSelectElement>('ml-cat-parent'), node ? node.parent_id : (defaultParent || 0), node ? node.id : 0);
        byId<HTMLInputElement>('ml-cat-name').value = node ? (node.category_name || node.name || '') : '';
        openModal('ml-cat-modal');
    }
    function closeCatModal() {
        closeModal('ml-cat-modal');
    }

    // openModal/closeModal 薄封装：基座控件缺席时退回原生 <dialog> 语义 ——
    // 「少引一个脚本」不该变成「弹窗根本打不开」。
    function openModal(id: string) {
        var dlg = document.getElementById(id) as (HTMLElement & { showModal?(): void }) | null;
        if (!dlg) return;
        if (window.WBUI && WBUI.modal) { WBUI.modal.open(dlg); return; }
        if (dlg.showModal) { dlg.showModal(); } else { dlg.setAttribute('open', ''); }
    }
    function closeModal(id: string) {
        var dlg = document.getElementById(id) as (HTMLElement & { close?(): void }) | null;
        if (!dlg) return;
        if (window.WBUI && WBUI.modal) { WBUI.modal.close(dlg); return; }
        if (dlg.close) { dlg.close(); } else { dlg.removeAttribute('open'); }
    }

    function renderCatOptions(select?: HTMLSelectElement | null, selected?: number, excludeId?: number) {
        if (!select) return;
        var keep = select === document.getElementById('ml-upload-category');
        select.innerHTML = '';
        var optRoot = document.createElement('option');
        optRoot.value = keep ? '0' : '0';
        optRoot.textContent = keep ? '未分类' : '（顶级分类）';
        select.appendChild(optRoot);
        (function fill(nodes: MediaCategoryNode[], depth: number) {
            nodes.forEach(function (n) {
                if (excludeId && n.id === excludeId) return;
                var o = document.createElement('option');
                o.value = String(n.id);
                o.textContent = (depth ? '　'.repeat(depth) : '') + (n.category_name || n.name || '');
                select.appendChild(o);
                fill(n.children || [], depth + 1);
            });
        })(state.tree, 0);
        select.value = String(selected || 0);
    }

    function saveCategory() {
        var id = Number(byId<HTMLInputElement>('ml-cat-id').value || 0);
        var name = byId<HTMLInputElement>('ml-cat-name').value.trim();
        var parentId = Number(byId<HTMLSelectElement>('ml-cat-parent').value || 0);
        if (!name) { notify('请输入分类名称', { type: 'error' }); return; }
        var req = id
            ? M.api('category/update', { method: 'POST', body: { id: id, category_name: name, parent_id: parentId } })
            : M.api('category/create', { method: 'POST', body: { parent_id: parentId, category_name: name } });
        req.then(function () {
            closeCatModal();
            loadTree();
        }).catch(function (err: Error) { notifyError(err.message); });
    }

    // ---------- 事件绑定 ----------
    function bind() {
        // 顶栏：名称搜索（分类维度由左侧树承担，不再设类型下拉）。
        var searchInput = byId<HTMLInputElement>('ml-search');
        var searchTimer: ReturnType<typeof setTimeout> | null = null;
        searchInput.addEventListener('input', function () {
            clearTimeout(searchTimer ?? undefined);
            searchTimer = setTimeout(function () {
                state.search = searchInput.value.trim();
                state.page = 1;
                clearSelection();
                loadList();
            }, 300);
        });
        // 树搜索（过滤节点，不请求）。
        byId<HTMLInputElement>('ml-tree-search').addEventListener('input', function () { renderTree(); });
        // 分页。
        byId<HTMLButtonElement>('ml-prev').addEventListener('click', function () { if (state.page > 1) { state.page--; clearSelection(); loadList(); } });
        byId<HTMLButtonElement>('ml-next').addEventListener('click', function () { state.page++; clearSelection(); loadList(); });
        // 视图切换。
        byId<HTMLButtonElement>('ml-view-grid').addEventListener('click', function () { state.view = 'grid'; refreshView(); });
        byId<HTMLButtonElement>('ml-view-list').addEventListener('click', function () { state.view = 'list'; refreshView(); });
        var library = byId<HTMLElement>('media-lib');
        library.addEventListener('change', function (e) {
            var check = e.target as HTMLInputElement;
            if (check.dataset.mlCheckItem) {
                if (check.checked) state.checked[check.dataset.mlCheckItem] = true;
                else delete state.checked[check.dataset.mlCheckItem];
            } else if (check.id === 'ml-check-all-grid' || check.id === 'ml-check-all-table') {
                state.items.forEach(function (item) {
                    if (check.checked) state.checked[String(item.id)] = true;
                    else delete state.checked[String(item.id)];
                });
            } else return;
            refreshSelection();
        });
        byId<HTMLButtonElement>('ml-batch-download').addEventListener('click', function () {
            var ids = selectedIds();
            if (!ids.length) return;
            var unsupported = state.items.filter(function (item) {
                return state.checked[String(item.id)] && item.storage_type !== 'local';
            });
            if (unsupported.length) {
                notifyError('选中项包含非本地存储附件，资源包下载只支持本地存储');
                return;
            }
            window.open('/api/media/download/batch?ids=' + ids.join(','), '_blank');
        });
        byId<HTMLButtonElement>('ml-batch-delete').addEventListener('click', deleteSelected);
        // 上传。
        byId<HTMLButtonElement>('ml-upload-btn').addEventListener('click', openUpload);
        // 关闭按钮 / 遮罩 / Esc 都归基座（data-modal-close + <dialog> 原生行为），这里不再逐个绑。
        var fileInput = byId<HTMLInputElement>('ml-file-input');
        var drop = byId<HTMLElement>('ml-drop');
        drop.addEventListener('click', function () { fileInput.click(); });
        // drop 区此前是纯 div：键盘用户够不到「选择文件」，补 Enter/Space 与 role=button 对齐。
        drop.addEventListener('keydown', function (e) {
            if (e.key === 'Enter' || e.key === ' ' || e.key === 'Spacebar') {
                e.preventDefault();
                fileInput.click();
            }
        });
        fileInput.addEventListener('change', function () {
            uploadFiles(fileInput.files, Number(byId<HTMLSelectElement>('ml-upload-category').value || 0));
            fileInput.value = '';
        });
        byId<HTMLElement>('ml-drop').addEventListener('dragover', function (e) { e.preventDefault(); });
        byId<HTMLElement>('ml-drop').addEventListener('drop', function (e) {
            e.preventDefault();
            uploadFiles(e.dataTransfer!.files, Number(byId<HTMLSelectElement>('ml-upload-category').value || 0));
        });
        // 分类管理。
        byId<HTMLButtonElement>('ml-category-add').addEventListener('click', function () { openCatModal(null, 0); });
        byId<HTMLButtonElement>('ml-cat-save').addEventListener('click', saveCategory);
        // 详情。
        byId<HTMLButtonElement>('ml-detail-close').addEventListener('click', function () {
            byId<HTMLElement>('ml-detail').hidden = true;
            state.selected = null;
        });
    }

    function refreshView() {
        byId<HTMLElement>('ml-view-grid').classList.toggle('is-active', state.view === 'grid');
        byId<HTMLElement>('ml-view-list').classList.toggle('is-active', state.view === 'list');
        byId<HTMLElement>('ml-view-grid').setAttribute('aria-pressed', String(state.view === 'grid'));
        byId<HTMLElement>('ml-view-list').setAttribute('aria-pressed', String(state.view === 'list'));
        document.querySelector<HTMLElement>('.media-grid-select')!.hidden = state.view !== 'grid' || !state.items.length;
        loadList();
    }

    // 两种视图各有一份勾选框，但选择集合只保存当前 AJAX 页。
    function refreshSelection() {
        var ids = state.items.map(function (item) { return String(item.id); });
        var count = ids.filter(function (id) { return !!state.checked[id]; }).length;
        document.querySelectorAll<HTMLInputElement>('#media-lib [data-ml-check-item]').forEach(function (check) {
            check.checked = !!state.checked[check.dataset.mlCheckItem || ''];
            var row = check.closest('tr, .media-card');
            if (row) row.classList.toggle('is-selected', check.checked);
        });
        ['ml-check-all-grid', 'ml-check-all-table'].forEach(function (id) {
            var box = byId<HTMLInputElement>(id);
            box.checked = ids.length > 0 && count === ids.length;
            box.indeterminate = count > 0 && count < ids.length;
            box.disabled = ids.length === 0;
        });
        byId<HTMLElement>('ml-bulk-bar').hidden = count === 0;
        byId<HTMLElement>('ml-bulk-count').textContent = '已选 ' + count + ' 项';
    }

    function clearSelection() {
        state.checked = {};
        refreshSelection();
    }

    function selectedIds(): string[] {
        return state.items.map(function (item) { return String(item.id); })
            .filter(function (id) { return !!state.checked[id]; });
    }

    function buttonBusy(): boolean {
        return byId<HTMLButtonElement>('ml-batch-delete').disabled;
    }

    function deleteSelected() {
        var ids = selectedIds();
        if (!ids.length || buttonBusy()) return;
        var requestId = state.requestId;
        ask('删除选中的 ' + ids.length + ' 个附件？被页面引用的附件会保留。', function () {
            if (requestId !== state.requestId || ids.join(',') !== selectedIds().join(',') || buttonBusy()) {
                notifyError('列表或选择已变化，请重新选择后再删除');
                return;
            }
            var button = byId<HTMLButtonElement>('ml-batch-delete');
            var done = busy(button, { label: '删除中…' });
            var success = 0;
            var failed: string[] = [];
            var failedIds: string[] = [];
            // 沿用单条删除服务的引用保护与权限判断，失败项不阻断其余项。
            ids.reduce(function (chain: Promise<void>, id) {
                return chain.then(function () {
                    return M.api('delete', { method: 'POST', body: { id: Number(id) } })
                        .then(function () { success++; })
                        .catch(function (err: Error) { failedIds.push(id); failed.push(id + '：' + err.message); });
                });
            }, Promise.resolve()).then(function () {
                clearSelection();
                if (state.selected && ids.indexOf(String(state.selected.id)) !== -1 &&
                    failedIds.indexOf(String(state.selected.id)) === -1) {
                    byId<HTMLElement>('ml-detail').hidden = true;
                    state.selected = null;
                }
                loadList();
                if (failed.length) notifyError('已删除 ' + success + ' 项，跳过 ' + failed.length + ' 项：' + failed.join('；'));
                else notify('已删除 ' + success + ' 项');
            }).finally(done);
        }, { title: '批量删除附件', ok: '删除', danger: true });
    }

    // ---------- 启动 ----------
    function init() {
        bind();
        loadTree();
        loadList();
    }

    function safeInit() {
        try { init(); }
        catch (e) { window.__mediaInitError = String((e as Error | null)?.stack || e); }
    }
    if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', safeInit);
    else safeInit();
})();
