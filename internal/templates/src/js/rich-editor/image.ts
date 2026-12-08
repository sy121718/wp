// 图片复用 Trix 内容附件，保留受控属性（alt / width），支持媒体库插入与单击编辑属性。
(function () {
    'use strict';
    var SRE = (window.SkyRichEditor = window.SkyRichEditor || {});
    if (SRE.image) return;
    var MIME = 'application/vnd.go-wp.rich-editor.image+json';
    var WIDTH_RE = /^[0-9]+(%|px|em|rem|vw|vh)?$/;

    function buildImageEl(src: string, alt: string, width: string): HTMLImageElement {
        var img = document.createElement('img');
        img.src = src;
        img.alt = alt;
        if (width && WIDTH_RE.test(width)) {
            img.setAttribute('width', width);
        }
        return img;
    }

    function imageHTML(payload: RichEditorPayload | null): string | null {
        if (!payload || payload.type !== 'image' || typeof payload.html !== 'string') return null;
        var holder = document.createElement('div');
        holder.innerHTML = SRE.cleanHTML!(payload.html);
        return holder.querySelector('img')?.outerHTML || null;
    }

    function contentFor(image: HTMLImageElement): string {
        var preview = document.createElement('span');
        preview.dataset.srePayload = SRE.util!.encodePayload({ type: 'image', html: image.outerHTML });
        preview.appendChild(image.cloneNode(true));
        return preview.outerHTML;
    }

    function parseImagePayload(payload: RichEditorPayload | null): { src: string; alt: string; width: string } {
        var out = { src: '', alt: '', width: '' };
        if (!payload || typeof payload.html !== 'string') return out;
        var holder = document.createElement('div');
        holder.innerHTML = payload.html;
        var img = holder.querySelector('img');
        if (!img) return out;
        out.src = img.getAttribute('src') || '';
        out.alt = img.getAttribute('alt') || '';
        out.width = img.getAttribute('width') || '';
        return out;
    }

    function replaceAttachment(editor: RichTrixEditorController, range: [number, number] | null, img: HTMLImageElement): void {
        var Trix = window.Trix as RichTrixApi | undefined;
        if (!Trix) return;
        if (range) {
            editor.setSelectedRange(range);
        }
        editor.insertAttachment(new Trix.Attachment({
            contentType: MIME,
            content: contentFor(img),
            filename: img.alt || '图片'
        }));
    }

    function editImage(editor: RichTrixEditorController, range: [number, number], payload: RichEditorPayload | null): void {
        var info = parseImagePayload(payload);
        if (!SRE.dialog) return;
        var extra: RichDialogExtra[] = [
            { label: '宽度 50%', onClick: function (_v, api) { api.set('width', '50%'); } },
            { label: '宽度 75%', onClick: function (_v, api) { api.set('width', '75%'); } },
            { label: '宽度 100%', onClick: function (_v, api) { api.set('width', '100%'); } },
            { label: '原始尺寸', onClick: function (_v, api) { api.set('width', ''); } }
        ];
        if (typeof window.WBUI?.openMediaPicker === 'function') {
            extra.push({
                label: '从媒体库换图',
                onClick: function (_v, api) {
                    window.WBUI!.openMediaPicker!(function (url) {
                        if (url) api.set('src', url);
                    });
                }
            });
        }
        SRE.dialog.open({
            title: '编辑图片属性',
            fields: [
                { name: 'src', label: '图片地址', value: info.src, placeholder: 'https://... 或 /storage/...' },
                { name: 'alt', label: '替代文字（Alt / SEO 描述）', value: info.alt, placeholder: '简述图片内容' },
                { name: 'width', label: '显示宽度（如 100%、75%、480px，留空为原始尺寸）', value: info.width, placeholder: '例如 100% 或 480px' }
            ],
            extra: extra,
            submitLabel: '应用',
            onSubmit: function (values) {
                var nextSrc = String(values.src || '').trim() || info.src;
                if (!nextSrc) return;
                var nextAlt = String(values.alt || '').trim();
                var rawW = String(values.width || '').trim();
                var nextW = WIDTH_RE.test(rawW) ? rawW : '';
                replaceAttachment(editor, range, buildImageEl(nextSrc, nextAlt, nextW));
            }
        });
    }

    SRE.image = {
        mime: MIME,
        toDocumentHTML: imageHTML,
        hydrate: function (image) {
            var figure = document.createElement('figure');
            var content = contentFor(image);
            figure.dataset.trixAttachment = JSON.stringify({
                contentType: MIME,
                content: content,
                filename: image.alt || '图片'
            });
            figure.dataset.trixContentType = MIME;
            figure.innerHTML = content;
            return figure;
        },
        insert: function (editor) {
            var picker = window.WBUI?.openMediaPicker;
            if (typeof picker !== 'function') return;
            picker(function (url) {
                if (!url) return;
                replaceAttachment(editor, null, buildImageEl(url, '', ''));
            });
        },
        edit: editImage
    };

    document.addEventListener('trix-attachment-add', function (event) {
        var att = (event as Event & { attachment?: RichTrixAttachment }).attachment;
        if (!att || att.file) return;
        if (!att.getAttribute('url') && !att.getAttribute('content')) att.remove();
    });
})();
