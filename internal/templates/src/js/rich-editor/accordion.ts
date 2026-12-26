// rich-editor/accordion.js — 手风琴（details / summary 折叠块）。
//
// 走的扩展路径：与表格同理，**Trix 的 attachment（附件）机制**。
// Trix 的块模型里没有「容器块」：<details> 要包住 summary 与若干段落，而一个块只能有一个标签名，
// 解析时 Trix 会把 details/summary 当普通标签、把里面的文本合并进同一个块，结构活不下来。
// 所以折叠块在编辑器里是一个原子附件，content 里放 base64 的 JSON（标题 + 正文），
// 序列化到编辑器 HTML 时是 <figure data-trix-attachment='{"contentType":"…accordion+json",…}'>，
// 提交时展开成 <details><summary>标题</summary><p>正文</p></details>。
(function () {
    'use strict';
    const uiWords = globalThis.document?.getElementById?.('words-rich')?.dataset;

    var SRE = (window.SkyRichEditor = window.SkyRichEditor || {});
    if (SRE.accordion) {
        return;
    }

    // 标题一侧的空白修剪（summary 文本可能带换行缩进）。
    var TRIM_SPACE_RE = /^\s+|\s+$/g;

    function contentFor(title: string, body: string): string {
        var preview = document.createElement('div');
        preview.className = 'sre-accordion-preview';
        preview.dataset.srePayload = SRE.util!.encodePayload({
            type: 'accordion',
            title: title,
            body: body
        });
        preview.innerHTML =
            '<div class="sre-accordion-head">' +
                '<span class="sre-accordion-title">▸ ' + SRE.util!.escapeHTML(title) + '</span>' +
                '<span class="sre-block-hint">' + SRE.util!.escapeHTML((uiWords?.richAccHint || '折叠块 · 双击编辑')) + '</span>' +
            '</div>' +
            (body ? '<div class="sre-accordion-body">' + SRE.util!.plainTextToHTML(body) + '</div>' : '');
        return preview.outerHTML;
    }

    function attachmentFor(payload: RichEditorPayload | null | undefined): RichTrixAttachment | null {
        // Trix 可能晚于本模块加载，按调用时读取（与原脚本一致）。
        var Trix = window.Trix as RichTrixApi | undefined;
        if (!Trix) {
            return null;
        }
        var title = String((payload && payload.title) || (uiWords?.richAccordion || '折叠块'));
        var body = String((payload && payload.body) || '');
        return new Trix.Attachment({
            contentType: SRE.MIME!.ACCORDION,
            content: contentFor(title, body),
            filename: title
        });
    }

    function insert(editorController: RichTrixEditorController | null | undefined): void {
        SRE.dialog!.open({
            title: (uiWords?.richInsertAcc || '插入折叠块'),
            fields: [
                { name: 'title', label: (uiWords?.richAccTitle || '标题（点击展开的那一行）'), type: 'text', value: '', placeholder: (uiWords?.richAccSample || '例如：常见问题一') },
                { name: 'body', label: (uiWords?.richAccBody || '内容（空行分段）'), type: 'textarea', rows: 6, value: '' }
            ],
            onSubmit: function (values) {
                var att = attachmentFor({ title: String(values.title || (uiWords?.richAccordion || '折叠块')), body: String(values.body || '') });
                if (att && editorController) {
                    editorController.insertAttachment(att);
                }
            }
        });
    }

    function edit(editorController: RichTrixEditorController | null | undefined, range: [number, number] | null | undefined, payload: RichEditorPayload | null | undefined): void {
        SRE.dialog!.open({
            title: (uiWords?.richEditAcc || '编辑折叠块'),
            fields: [
                { name: 'title', label: (uiWords?.richAccTitle || '标题（点击展开的那一行）'), type: 'text', value: (payload && payload.title) || '' },
                { name: 'body', label: (uiWords?.richAccBody || '内容（空行分段）'), type: 'textarea', rows: 8, value: (payload && payload.body) || '' }
            ],
            onSubmit: function (values) {
                var att = attachmentFor({ title: String(values.title || (uiWords?.richAccordion || '折叠块')), body: String(values.body || '') });
                if (!att || !editorController) {
                    return;
                }
                if (range) {
                    editorController.setSelectedRange(range);
                }
                editorController.insertAttachment(att);
            }
        });
    }

    // hydrate：文档 HTML 里的 <details> → 附件形态。
    function hydrate(detailsEl: Element): HTMLElement {
        var summary = detailsEl.querySelector('summary');
        var title = summary ? String(summary.textContent || '').replace(TRIM_SPACE_RE, '') : (uiWords?.richAccordion || '折叠块');
        var clone = detailsEl.cloneNode(true) as Element;
        var cloneSummary = clone.querySelector('summary');
        if (cloneSummary) {
            cloneSummary.parentNode!.removeChild(cloneSummary);
        }
        var body = SRE.util!.toPlainText(clone.innerHTML);
        var figure = document.createElement('figure');
        var content = contentFor(title, body);
        figure.setAttribute('data-trix-attachment', JSON.stringify({
            contentType: SRE.MIME!.ACCORDION,
            content: content,
            filename: title
        }));
        figure.setAttribute('data-trix-content-type', SRE.MIME!.ACCORDION);
        figure.className = 'attachment attachment--preview sre-attachment';
        figure.innerHTML = content;
        return figure;
    }

    // toDocumentHTML：附件 payload → <details><summary>…</summary>…</details>。
    function toDocumentHTML(payload: RichEditorPayload | null | undefined): string | null {
        if (!payload || payload.type !== 'accordion') {
            return null;
        }
        var title = SRE.util!.escapeHTML(payload.title || (uiWords?.richAccordion || '折叠块'));
        var body = SRE.util!.plainTextToHTML(payload.body || '');
        return '<details><summary>' + title + '</summary>' + body + '</details>';
    }

    SRE.accordion = {
        mime: SRE.MIME!.ACCORDION,
        insert: insert,
        edit: edit,
        hydrate: hydrate,
        toDocumentHTML: toDocumentHTML
    };
})();
