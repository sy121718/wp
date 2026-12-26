// 表格在 Trix 中作为一个附件；真实 table HTML 是唯一内容模型。
(function () {
    'use strict';
    const uiWords = globalThis.document?.getElementById?.('words-rich')?.dataset;
    var SRE = (window.SkyRichEditor = window.SkyRichEditor || {});
    if (SRE.table) return;

    function tableOf(payload: RichEditorPayload | null | undefined): HTMLTableElement | null {
        if (!payload || payload.type !== 'table' || typeof payload.html !== 'string') return null;
        var holder = document.createElement('div');
        holder.innerHTML = SRE.cleanHTML!(payload.html);
        return holder.querySelector('table');
    }

    function contentFor(table: HTMLTableElement): string {
        var preview = document.createElement('div');
        preview.className = 'sre-table-preview';
        preview.dataset.srePayload = SRE.util!.encodePayload({type: 'table', html: table.outerHTML});
        var head = document.createElement('div');
        head.className = 'sre-table-head';
        head.innerHTML = '<span>' + SRE.util!.escapeHTML((uiWords?.tablelabel || '表格')) + '</span><span class="sre-block-hint">' + SRE.util!.escapeHTML((uiWords?.richTableHint || '双击编辑单元格 / 增删行列')) + '</span>';
        preview.appendChild(head);
        preview.appendChild(table.cloneNode(true));
        return preview.outerHTML;
    }

    function attachmentFor(table: HTMLTableElement): RichTrixAttachment | null {
        var Trix = window.Trix as RichTrixApi | undefined;
        if (!Trix) return null;
        return new Trix.Attachment({contentType: SRE.MIME!.TABLE, content: contentFor(table), filename: (uiWords?.tablelabel || '表格')});
    }

    function emptyTable(rows: number, cols: number): HTMLTableElement {
        var table = document.createElement('table');
        var head = table.createTHead(), body = table.createTBody();
        for (var r = 0; r < rows; r++) {
            var row = (r === 0 ? head : body).insertRow();
            for (var c = 0; c < cols; c++) {
                var cell = document.createElement(r === 0 ? 'th' : 'td');
                if (r === 0) cell.textContent = (uiWords?.richColumn || '列 {n}').replace('{n}', () => String(c + 1));
                row.appendChild(cell);
            }
        }
        return table;
    }

    function insert(editor: RichTrixEditorController): void {
        SRE.dialog!.open({title: (uiWords?.richInsertTable || '插入表格'), fields: [
            {name: 'rows', label: (uiWords?.richRows || '行数（含表头行）'), type: 'number', value: 3, min: 1, max: 12},
            {name: 'cols', label: (uiWords?.richColumns || '列数'), type: 'number', value: 3, min: 1, max: 12}
        ], onSubmit: function (values) {
            var rows = Math.max(1, Math.min(12, Number(values.rows) || 3));
            var cols = Math.max(1, Math.min(12, Number(values.cols) || 3));
            var att = attachmentFor(emptyTable(rows, cols));
            if (att) editor.insertAttachment(att);
        }});
    }

    function edit(editor: RichTrixEditorController, range: [number, number], payload: RichEditorPayload | null): void {
        var table = tableOf(payload);
        if (!table) return;
        var owner = Array.from(document.querySelectorAll<RichTrixEditorElement>('trix-editor')).find(function (el) { return el.editor === editor; });
        var original = table.outerHTML;
        var body = document.createElement('div');
        body.className = 'sre-table-editor';
        var caption = document.createElement('label');
        caption.className = 'sre-dialog-field';
        var label = document.createElement('span'); label.textContent = (uiWords?.richCaption || '表格标题');
        // 表格标题输入属 .sre-dialog-field 族，外观真源是 rich-editor.css（同 dialog.ts）
        var title = document.createElement('input');
        title.className = 'sre-dialog-input';
        title.value = table.caption?.textContent || ''; title.setAttribute('aria-label', (uiWords?.richCaption || '表格标题'));
        caption.append(label, title); body.appendChild(caption);
        var scroll = document.createElement('div'); scroll.className = 'sre-table-scroll';
        scroll.tabIndex = 0; scroll.setAttribute('role', 'region'); scroll.setAttribute('aria-label', (uiWords?.richEditTable || '编辑表格'));
        scroll.appendChild(table); body.appendChild(scroll);
        var active: HTMLTableCellElement | null = null;
        function wire(): void {
            Array.from(table!.rows).forEach(function (row, r) {
                Array.from(row.cells).forEach(function (cell, c) {
                    cell.contentEditable = 'true'; cell.tabIndex = 0;
                    cell.setAttribute('aria-label', (uiWords?.richCell || '第 {row} 行，第 {col} 列').replace('{row}', () => String(r + 1)).replace('{col}', () => String(c + 1)));
                    cell.onfocus = function () { active = cell; };
                });
            });
        }
        wire();
        body.addEventListener('click', function (e) {
            if ((e.target as Element).closest('a')) e.preventDefault();
        });
        body.addEventListener('paste', function (e) {
            // 粘贴只落文字；已有单元格的链接、强调和图片保持原结构。
            if (!(e.target as Element).closest('th,td')) return;
            e.preventDefault(); document.execCommand('insertText', false, e.clipboardData?.getData('text/plain') || '');
        });
        function selectedRow(): HTMLTableRowElement { return active?.parentElement as HTMLTableRowElement || table!.rows[table!.rows.length - 1]; }
        function change(action: string): void {
            var row = selectedRow();
            if (action === 'row-add' && table!.rows.length < 100) {
                var next = document.createElement('tr');
                for (var c = 0; c < row.cells.length; c++) next.appendChild(document.createElement(row.cells[c].tagName.toLowerCase()));
                row.after(next);
            } else if (action === 'row-remove' && table!.rows.length > 1) { row.remove(); active = null;
            } else if (action === 'col-add' && row.cells.length < 20) {
                var at = active?.cellIndex ?? row.cells.length - 1;
                Array.from(table!.rows).forEach(function (r) {
                    var cell = document.createElement(r.parentElement?.tagName === 'THEAD' ? 'th' : 'td');
                    r.insertBefore(cell, r.cells[at + 1] || null);
                });
            } else if (action === 'col-remove' && row.cells.length > 1) {
                var index = active?.cellIndex ?? row.cells.length - 1;
                Array.from(table!.rows).forEach(function (r) { if (r.cells.length > 1) r.cells[index]?.remove(); }); active = null;
            }
            wire();
        }
        SRE.dialog!.open({title: (uiWords?.richEditTable || '编辑表格'), body: body, extra: [
            {label: (uiWords?.richAddRow || '＋ 行'), onClick: function () { change('row-add'); }},
            {label: (uiWords?.richDropRow || '－ 行'), onClick: function () { change('row-remove'); }},
            {label: (uiWords?.richAddCol || '＋ 列'), onClick: function () { change('col-add'); }},
            {label: (uiWords?.richDropCol || '－ 列'), onClick: function () { change('col-remove'); }}
        ], onSubmit: function () {
            if (!owner?.isConnected || owner.editor !== editor) return;
            var clone = table!.cloneNode(true) as HTMLTableElement;
            clone.querySelectorAll('th,td').forEach(function (cell) {
                cell.removeAttribute('contenteditable'); cell.removeAttribute('tabindex'); cell.removeAttribute('aria-label');
            });
            if (title.value !== (table!.caption?.textContent || '')) {
                if (title.value) clone.createCaption().textContent = title.value;
                else clone.caption?.remove();
            }
            var clean = tableOf({type: 'table', html: clone.outerHTML});
            if (!clean || clean.outerHTML === original) return;
            var att = attachmentFor(clean);
            if (att) { editor.setSelectedRange(range); editor.insertAttachment(att); }
        }});
    }

    function hydrate(el: HTMLTableElement): HTMLElement | null {
        var table = tableOf({type: 'table', html: el.outerHTML});
        if (!table) return null;
        var figure = document.createElement('figure');
        var content = contentFor(table);
        figure.dataset.trixAttachment = JSON.stringify({contentType: SRE.MIME!.TABLE, content: content, filename: (uiWords?.tablelabel || '表格')});
        figure.dataset.trixContentType = SRE.MIME!.TABLE;
        figure.className = 'attachment sre-attachment'; figure.innerHTML = content;
        return figure;
    }
    SRE.table = {mime: SRE.MIME!.TABLE, insert: insert, edit: edit, hydrate: hydrate,
        toDocumentHTML: function (payload) { return tableOf(payload)?.outerHTML || null; }};
})();
