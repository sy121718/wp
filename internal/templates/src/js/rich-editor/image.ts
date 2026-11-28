// 图片复用 Trix 内容附件，保留受控属性，不依赖其有损的文件附件映射。
(function () {
    'use strict';
    var SRE = (window.SkyRichEditor = window.SkyRichEditor || {});
    if (SRE.image) return;
    var MIME = 'application/vnd.go-wp.rich-editor.image+json';
    function imageHTML(payload: RichEditorPayload | null): string | null {
        if (!payload || payload.type !== 'image' || typeof payload.html !== 'string') return null;
        var holder = document.createElement('div'); holder.innerHTML = SRE.cleanHTML!(payload.html);
        return holder.querySelector('img')?.outerHTML || null;
    }
    function contentFor(image: HTMLImageElement): string {
        var preview = document.createElement('span');
        preview.dataset.srePayload = SRE.util!.encodePayload({type: 'image', html: image.outerHTML});
        preview.appendChild(image.cloneNode(true)); return preview.outerHTML;
    }
    SRE.image = {mime: MIME, toDocumentHTML: imageHTML,
        hydrate: function (image) {
            var figure = document.createElement('figure'), content = contentFor(image);
            figure.dataset.trixAttachment = JSON.stringify({contentType: MIME, content: content, filename: image.alt || '图片'});
            figure.dataset.trixContentType = MIME; figure.innerHTML = content;
            return figure;
        },
        insert: function (editor) {
            var picker = window.WBUI?.openMediaPicker;
            if (typeof picker !== 'function') return;
            picker(function (url) {
                if (!url) return;
                var image = document.createElement('img'); image.src = url; image.alt = '';
                var Trix = window.Trix as RichTrixApi | undefined;
                if (Trix) editor.insertAttachment(new Trix.Attachment({contentType: MIME, content: contentFor(image), filename: '图片'}));
            });
        }
    };
    document.addEventListener('trix-attachment-add', function (event) {
        var att = (event as Event & {attachment?: RichTrixAttachment}).attachment;
        if (!att || att.file) return;
        if (!att.getAttribute('url') && !att.getAttribute('content')) att.remove();
    });
})();
