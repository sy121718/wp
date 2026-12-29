/* 调拨凭证以媒体 ID 提交。每个选中的附件写入一个同名的 attachmentIds 隐藏域，
 * 由服务端按 []int64 绑定并校验。缩略图仅供预览，图集选择器返回的地址不能用作 ID。
 */
(function (global: WBUIGlobalHost) {
    'use strict';
    const uiWords = globalThis.document?.getElementById?.('words-ui')?.dataset;

    var WBUI = (global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime);

    // elementOf 事件目标收窄：只有 Element 才有 closest。
    function elementOf(target: EventTarget | null): Element | null {
        return target instanceof Element ? target : null;
    }

    function cellsOf(root: Element): Element[] {
        var grid = root.querySelector('[data-attach-grid]');
        return grid ? (Array.prototype.slice.call(grid.querySelectorAll('[data-attach-cell]')) as Element[]) : [];
    }

    // syncInputs 按缩略图重写隐藏域（顺序 = 选择顺序）。
    function syncInputs(root: Element) {
        var box = root.querySelector<HTMLElement>('[data-attach-values]');
        if (!box) { return; }
        var valuesBox = box;
        var name = valuesBox.getAttribute('data-attach-name') || 'attachmentIds';
        valuesBox.innerHTML = '';
        cellsOf(root).forEach(function (cell) {
            var id = cell.getAttribute('data-id');
            if (!id) { return; }
            var input = document.createElement('input');
            input.type = 'hidden';
            input.name = name;
            input.value = id;
            valuesBox.appendChild(input);
        });
    }

    function syncEmpty(root: Element) {
        var empty = root.querySelector<HTMLElement>('[data-attach-empty]');
        if (empty) { empty.hidden = cellsOf(root).length > 0; }
    }

    function addCell(root: Element, id: string, url: string | null, label: string, size: string) {
        if (cellsOf(root).some(function (c) { return c.getAttribute('data-id') === id; })) { return; }
        var grid = root.querySelector('[data-attach-grid]');
        if (!grid) { return; }
        var cell = document.createElement('figure');
        cell.className = 'attach-cell';
        cell.setAttribute('data-attach-cell', '');
        cell.setAttribute('data-id', id);

        var link = document.createElement('a');
        link.href = url || '#';
        link.target = '_blank';
        link.rel = 'noopener';
        var isImage = /\.(png|jpe?g|webp|gif|avif|bmp)$/i.test(url || '');
        if (isImage) {
            var img = document.createElement('img');
            img.alt = label || '';
            img.loading = 'lazy';
            // url 可能为 null：赋给 src 等价于清空，保持原行为。
            img.src = url as string;
            link.appendChild(img);
        } else {
            // 非图片（PDF 交货单 / 拍照压缩包）显示文件名而不是一个碎图图标。
            var tip = document.createElement('span');
            tip.className = 'attach-file';
            tip.textContent = label || url || id;
            link.appendChild(tip);
        }
        cell.appendChild(link);

        var meta = document.createElement('figcaption');
        meta.className = 'attach-meta';
        meta.textContent = isImage ? (label || '') : '';
        if (size) {
            meta.textContent = (meta.textContent ? meta.textContent + ' · ' : '') + size;
        }
        cell.appendChild(meta);

        var del = document.createElement('button');
        del.type = 'button';
        del.className = 'btn btn-sm btn-ghost attach-del';
        del.setAttribute('data-attach-remove', '');
        del.setAttribute('aria-label', label ? (uiWords?.uiRemoveNamed || '移除 {name}').replace('{name}', () => String(label)) : (document.body?.getAttribute?.('data-wbs-remove') || '移除'));
        del.textContent = '×';
        cell.appendChild(del);
        grid.appendChild(cell);
    }

    function sizeText(bytes: number | undefined) {
        if (!bytes || bytes <= 0) { return ''; }
        if (bytes < 1024) { return bytes + ' B'; }
        if (bytes < 1024 * 1024) { return Math.round(bytes / 1024) + ' KB'; }
        return (bytes / 1024 / 1024).toFixed(1) + ' MB';
    }

    WBUI.register(function (scope) {
        WBUI.$$('[data-attach-pick]', scope).forEach(function (root) {
            if (!WBUI.markOnce(root, 'AttachPick')) { return; }
            var add = root.querySelector('[data-attach-add]');
            if (add) {
                add.addEventListener('click', function () {
                    if (typeof WBUI.openMediaPickerMulti !== 'function') { return; }
                    // fileType 'all'：交货单常是 PDF、拍照可能是 HEIC —— 只筛图片会把真实凭证挡在外面。
                    WBUI.openMediaPickerMulti(function (urls, items) {
                        // 控件基座可能只给 url 数组：退化成最小条目，后续按「无 id」跳过。
                        var picked: WBMediaItem[] = items && items.length ? items : (urls || []).map(function (u) { return { url: u }; });
                        picked.forEach(function (it) {
                            if (!it || !it.id) { return; }
                            addCell(root, String(it.id), it.url, it.file_name || it.name || '', sizeText(it.file_size));
                        });
                        syncInputs(root);
                        syncEmpty(root);
                    }, { fileType: 'all' });
                });
            }
            root.addEventListener('click', function (e) {
                var target = elementOf(e.target);
                var del = target && target.closest ? target.closest('[data-attach-remove]') : null;
                if (!del) { return; }
                var cell = del.closest('[data-attach-cell]');
                if (cell) { cell.remove(); }
                syncInputs(root);
                syncEmpty(root);
            });
            syncEmpty(root);
        });
    });
})(window as WBUIGlobalHost);
