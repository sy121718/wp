// rich-editor/toolbar.js — 自定义工具条（行内格式/标题/对齐/列表缩进/扩展块/链接与全屏）。
(function () {
    'use strict';
    const uiWords = globalThis.document?.getElementById?.('words-rich')?.dataset;

    var SRE = (window.SkyRichEditor = window.SkyRichEditor || {});
    if (SRE.toolbar) {
        return;
    }

    function attrButton(attribute: string, label: string, title: string): string {
        return '<button type="button" class="trix-button sre-toolbar-btn" data-trix-attribute="' + attribute +
            '" title="' + title + '">' + label + '</button>';
    }

    function actionButton(action: string, label: string, title: string): string {
        return '<button type="button" class="trix-button sre-toolbar-btn" data-trix-action="' + action +
            '" title="' + title + '">' + label + '</button>';
    }

    function safeHref(value: string): boolean {
        var probe = value.replace(/[\u0000-\u0020\u007f\u180e\s]/g, '');
        return /^(#|\/)/.test(probe) || /^(https?|ftps?|mailto|tel|callto|sms|cid|xmpp|matrix):/i.test(probe);
    }

    function escAttr(s: string): string {
        return s.replace(/&/g, '&amp;').replace(/"/g, '&quot;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
    }

    function escText(s: string): string {
        return s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
    }

    function toolbarHTML(): string {
        var html: string[] = [];
        html.push('<div class="trix-button-row sre-toolbar-row">');

        // 1. 行内格式：粗体 / 斜体 / 下划线 / 删除线 / 行内代码 / 高亮 / 链接 / 清除格式
        html.push('<span class="trix-button-group" data-trix-button-group="text-tools">');
        html.push(attrButton('bold', 'B', escAttr((uiWords?.richBold || '加粗 (Ctrl+B)'))));
        html.push(attrButton('italic', 'I', escAttr((uiWords?.richItalic || '斜体 (Ctrl+I)'))));
        html.push(attrButton('underline', 'U', escAttr((uiWords?.richUnderline || '下划线 (Ctrl+U)'))));
        html.push(attrButton('strike', 'S', escAttr((uiWords?.richStrike || '删除线'))));
        html.push(attrButton('inlineCode', '&lt;/&gt;', escAttr((uiWords?.richInlineCode || '行内代码'))));
        html.push(attrButton('highlight', escAttr((uiWords?.richHighlight || '高亮')), escAttr((uiWords?.richMarker || '荧光笔高亮'))));
        html.push('<button type="button" class="trix-button sre-toolbar-btn" data-sre-action="link" title="' + escAttr((uiWords?.richLinkKey || '插入或编辑链接 (Ctrl+K)')) + '" aria-pressed="false">' + escAttr((uiWords?.richLink || '链接')) + '</button>');
        html.push('<button type="button" class="trix-button sre-toolbar-btn" data-sre-action="clearFormat" title="' + escAttr((uiWords?.richClearFmt || '清除格式')) + '">' + escAttr((uiWords?.uiClearMedia || '清除')) + '</button>');
        html.push('</span>');

        // 2. 块级格式：H1~H5 与段落
        html.push('<span class="trix-button-group" data-trix-button-group="block-tools">');
        for (var i = 0; i < SRE.blocks!.LEVELS.length; i++) {
            var level = SRE.blocks!.LEVELS[i];
            html.push('<button type="button" class="trix-button sre-toolbar-btn" data-sre-block="' + level.name +
                '" title="' + escAttr(level.label) + '" aria-pressed="false">H' + (i + 1) + '</button>');
        }
        html.push('<button type="button" class="trix-button sre-toolbar-btn" data-sre-block="paragraph"' +
            ' title="' + escAttr((uiWords?.richNormal || '普通段落')) + '" aria-pressed="true">' + escAttr((uiWords?.richParagraph || '段落')) + '</button>');
        html.push('</span>');

        // 3. 段落对齐
        html.push('<span class="trix-button-group trix-button-group--align-tools" data-trix-button-group="align-tools">');
        html.push('<button type="button" class="trix-button sre-toolbar-btn" data-sre-align="left" title="' + escAttr((uiWords?.richLeft || '左对齐')) + '" aria-pressed="true">' + escAttr((uiWords?.richLeft || '左对齐')) + '</button>');
        html.push('<button type="button" class="trix-button sre-toolbar-btn" data-sre-align="center" title="' + escAttr((uiWords?.richCenter || '居中对齐')) + '" aria-pressed="false">' + escAttr((uiWords?.richCentered || '居中')) + '</button>');
        html.push('<button type="button" class="trix-button sre-toolbar-btn" data-sre-align="right" title="' + escAttr((uiWords?.richRight || '右对齐')) + '" aria-pressed="false">' + escAttr((uiWords?.richRight || '右对齐')) + '</button>');
        html.push('</span>');

        // 4. 列表 / 缩进 / 引用 / 代码块
        html.push('<span class="trix-button-group" data-trix-button-group="block-tools-extra">');
        html.push(attrButton('bullet', escAttr((uiWords?.richBullet || '• 列表')), escAttr((uiWords?.richBulletList || '无序列表'))));
        html.push(attrButton('number', escAttr((uiWords?.richNumber || '1. 列表')), escAttr((uiWords?.richNumList || '有序列表'))));
        html.push(actionButton('decreaseNestingLevel', escAttr((uiWords?.richOutdent || '⇤ 缩进')), escAttr((uiWords?.richDecIndent || '减少缩进'))));
        html.push(actionButton('increaseNestingLevel', escAttr((uiWords?.richIndent || '⇥ 缩进')), escAttr((uiWords?.richIncIndent || '增加缩进'))));
        html.push(attrButton('quote', escAttr((uiWords?.artNodeQuote || '引用')), escAttr((uiWords?.richBlockQuote || '引用块'))));
        html.push(attrButton('code', escAttr((uiWords?.richCodeBlock || '代码块')), escAttr((uiWords?.richCodeBlock || '代码块'))));
        html.push('</span>');

        // 5. 扩展块与媒体
        html.push('<span class="trix-button-group" data-trix-button-group="ext-tools">');
        html.push('<button type="button" class="trix-button sre-toolbar-btn" data-sre-insert="rule" title="' + escAttr((uiWords?.richInsertRule || '插入水平线')) + '">' + escAttr((uiWords?.richRule || '水平线')) + '</button>');
        html.push('<button type="button" class="trix-button sre-toolbar-btn" data-sre-insert="table" title="' + escAttr((uiWords?.richInsertTable || '插入表格')) + '">' + escAttr((uiWords?.tablelabel || '表格')) + '</button>');
        html.push('<button type="button" class="trix-button sre-toolbar-btn" data-sre-insert="accordion" title="' + escAttr((uiWords?.richInsertAcc || '插入折叠块')) + '">' + escAttr((uiWords?.richAccordion || '折叠块')) + '</button>');
        html.push('<button type="button" class="trix-button sre-toolbar-btn" data-sre-insert="image" title="' + escAttr((uiWords?.richInsertImg || '插入图片（插入后单击图片可调尺寸/Alt）')) + '">' + escAttr((uiWords?.mcImage || '图片')) + '</button>');
        html.push('<button type="button" class="trix-button sre-toolbar-btn" data-sre-insert="attachment" title="' + escAttr((uiWords?.richInsertFile || '插入附件')) + '">' + escAttr((uiWords?.uiAttachment || '附件')) + '</button>');
        html.push('</span>');

        // 6. 撤销 / 重做 / 全屏
        html.push('<span class="trix-button-group" data-trix-button-group="history-tools">');
        html.push(actionButton('undo', escAttr((uiWords?.wbBottomUndo || '撤销')), escAttr((uiWords?.richUndoKey || '撤销 (Ctrl+Z)'))));
        html.push(actionButton('redo', escAttr((uiWords?.wbBottomRedo || '重做')), escAttr((uiWords?.richRedoKey || '重做 (Ctrl+Shift+Z)'))));
        html.push('<button type="button" class="trix-button sre-toolbar-btn" data-sre-action="fullscreen" title="' + escAttr((uiWords?.richFocus || '全屏专注编辑')) + '" aria-pressed="false">' + escAttr((uiWords?.richFull || '全屏')) + '</button>');
        html.push('</span>');

        html.push('</div>');
        return html.join('');
    }

    function editorOfToolbar(toolbarEl: Element): RichTrixEditorElement | null {
        var editor = toolbarEl.closest<RichTrixEditorElement>('trix-editor');
        if (editor) {
            return editor;
        }
        var editors = document.querySelectorAll<RichTrixEditorElement>('trix-editor');
        for (var i = 0; i < editors.length; i++) {
            if (editors[i].toolbarElement === toolbarEl) {
                return editors[i];
            }
        }
        return null;
    }

    function currentHrefAtSelection(editorEl: RichTrixEditorElement): string {
        var sel = window.getSelection();
        if (!sel || !sel.anchorNode) return '';
        var node: Node | null = sel.anchorNode;
        var el = node.nodeType === 1 ? (node as Element) : node.parentElement;
        if (!el || !editorEl.contains(el)) return '';
        return el.closest('a[href]')?.getAttribute('href') || '';
    }

    function openLinkDialog(editorEl: RichTrixEditorElement): void {
        var editor = editorEl.editor;
        if (!editor || !SRE.dialog) return;
        var range = editor.getSelectedRange();
        var doc = editor.getDocument();
        var selectedText = '';
        if (doc && typeof doc.toString === 'function' && range[1] > range[0]) {
            selectedText = doc.toString().slice(range[0], range[1]).trim();
        }
        var existingHref = currentHrefAtSelection(editorEl);
        var hasSelection = range[1] > range[0];
        var fields: RichDialogField[] = [
            { name: 'url', label: (uiWords?.slotUrl || '链接地址'), value: existingHref, placeholder: (uiWords?.richLinkHint || 'https://example.com 或 /blog/article') }
        ];
        if (!hasSelection) {
            fields.push({ name: 'label', label: (uiWords?.richLinkText || '显示文字'), value: '', placeholder: (uiWords?.richLinkEmpty || '留空则直接显示链接地址') });
        }
        var extra: RichDialogExtra[] = [];
        if (editor.attributeIsActive('href') || existingHref) {
            extra.push({
                label: (uiWords?.richUnlink || '取消链接'),
                onClick: function () {
                    editorEl.focus();
                    editor!.setSelectedRange(range);
                    editor!.deactivateAttribute('href');
                    document.querySelector('dialog.sre-dialog')?.remove();
                    syncToolbar(editorEl);
                }
            });
        }
        SRE.dialog.open({
            title: existingHref ? (uiWords?.richEditLink || '编辑链接') : (uiWords?.richAddLink || '插入链接'),
            fields: fields,
            extra: extra,
            submitLabel: (uiWords?.uiConfirm || '确定'),
            onSubmit: function (values) {
                var url = String(values.url || '').trim();
                if (!url) {
                    if (editor!.attributeIsActive('href')) {
                        editorEl.focus();
                        editor!.setSelectedRange(range);
                        editor!.deactivateAttribute('href');
                        syncToolbar(editorEl);
                    }
                    return;
                }
                if (!safeHref(url)) {
                    window.WBUI?.toast?.((uiWords?.richLinkBad || '链接仅支持站内路径（/、#）或 http(s)/mailto/tel 等安全协议'), { type: 'error' });
                    return;
                }
                editorEl.focus();
                editor!.setSelectedRange(range);
                if (hasSelection) {
                    editor!.activateAttribute('href', url);
                } else {
                    var label = String(values.label || '').trim() || url;
                    editor!.insertHTML('<a href="' + escAttr(url) + '">' + escText(label) + '</a>');
                }
                syncToolbar(editorEl);
            }
        });
    }

    function toggleFullscreen(editorEl: RichTrixEditorElement, btn: Element | null): void {
        var host = editorEl.closest('.rich-editor-field') || editorEl.parentElement;
        if (!host) return;
        var next = !host.classList.contains('rich-editor-field--fullscreen');
        host.classList.toggle('rich-editor-field--fullscreen', next);
        if (btn) {
            btn.setAttribute('aria-pressed', next ? 'true' : 'false');
            btn.classList.toggle('sre-toolbar-btn--active', next);
            btn.textContent = next ? (uiWords?.richExitFull || '退出全屏') : (uiWords?.richFull || '全屏');
        }
        editorEl.focus();
    }

    function syncToolbar(editorEl: RichTrixEditorElement | null | undefined): void {
        if (!editorEl || !editorEl.editor) {
            return;
        }
        var toolbarEl = editorEl.toolbarElement;
        if (!toolbarEl) {
            return;
        }
        var current = SRE.blocks!.currentBlock(editorEl.editor);
        var buttons = toolbarEl.querySelectorAll('[data-sre-block]');
        for (var i = 0; i < buttons.length; i++) {
            var on = buttons[i].getAttribute('data-sre-block') === current;
            buttons[i].setAttribute('aria-pressed', on ? 'true' : 'false');
            buttons[i].classList.toggle('sre-toolbar-btn--active', on);
        }
        var align = SRE.blocks!.currentAlign(editorEl.editor);
        var alignBtns = toolbarEl.querySelectorAll('[data-sre-align]');
        for (var j = 0; j < alignBtns.length; j++) {
            var aOn = alignBtns[j].getAttribute('data-sre-align') === align;
            alignBtns[j].setAttribute('aria-pressed', aOn ? 'true' : 'false');
            alignBtns[j].classList.toggle('sre-toolbar-btn--active', aOn);
        }
        var linkBtn = toolbarEl.querySelector('[data-sre-action="link"]');
        if (linkBtn) {
            var lOn = editorEl.editor.attributeIsActive('href');
            linkBtn.setAttribute('aria-pressed', lOn ? 'true' : 'false');
            linkBtn.classList.toggle('sre-toolbar-btn--active', lOn);
        }
    }

    function bindEvents(): void {
        if (SRE.__toolbarBound) {
            return;
        }
        SRE.__toolbarBound = true;

        document.addEventListener('mousedown', function (event) {
            var target = event.target as Element;
            if (target.closest && target.closest('trix-toolbar')) {
                event.preventDefault();
            }
        }, true);

        document.addEventListener('click', function (event) {
            var target = event.target as Element | null;
            if (!target || !target.closest) {
                return;
            }
            var toolbarEl = target.closest('trix-toolbar');
            if (!toolbarEl) {
                return;
            }
            var editorEl = editorOfToolbar(toolbarEl);
            if (!editorEl || !editorEl.editor) {
                return;
            }

            var blockBtn = target.closest('[data-sre-block]');
            if (blockBtn) {
                event.preventDefault();
                editorEl.focus();
                SRE.blocks!.switchBlock(editorEl.editor, blockBtn.getAttribute('data-sre-block'));
                syncToolbar(editorEl);
                return;
            }

            var alignBtn = target.closest('[data-sre-align]');
            if (alignBtn) {
                event.preventDefault();
                editorEl.focus();
                var rawAlign = alignBtn.getAttribute('data-sre-align');
                var align: 'left' | 'center' | 'right' = rawAlign === 'center' || rawAlign === 'right' ? rawAlign : 'left';
                SRE.blocks!.setAlign(editorEl.editor, align);
                syncToolbar(editorEl);
                return;
            }

            var actionBtn = target.closest('[data-sre-action]');
            if (actionBtn) {
                event.preventDefault();
                var act = actionBtn.getAttribute('data-sre-action');
                if (act === 'link') {
                    openLinkDialog(editorEl);
                } else if (act === 'clearFormat') {
                    editorEl.focus();
                    SRE.blocks!.clearFormat(editorEl.editor);
                    syncToolbar(editorEl);
                } else if (act === 'fullscreen') {
                    toggleFullscreen(editorEl, actionBtn);
                }
                return;
            }

            var insertBtn = target.closest('[data-sre-insert]');
            if (insertBtn) {
                event.preventDefault();
                editorEl.focus();
                var kind = insertBtn.getAttribute('data-sre-insert');
                if (kind === 'image') {
                    SRE.image!.insert(editorEl.editor);
                } else if (kind === 'attachment') {
                    SRE.attachment!.insert(editorEl.editor);
                } else if (kind === 'rule') {
                    SRE.rule!.insert(editorEl.editor);
                } else if (kind === 'table') {
                    SRE.table!.insert(editorEl.editor);
                } else if (kind === 'accordion') {
                    SRE.accordion!.insert(editorEl.editor);
                }
            }
        });

        // 编辑器内快捷键（Ctrl/Cmd+K 插入链接，Ctrl/Cmd+U 下划线，Esc 退出全屏）
        document.addEventListener('keydown', function (event) {
            if (event.key === 'Escape' && !document.querySelector('dialog.sre-dialog[open]')) {
                var full = document.querySelectorAll('.rich-editor-field--fullscreen');
                if (full.length > 0) {
                    event.preventDefault();
                    full.forEach(function (field) {
                        var ed = field.querySelector<RichTrixEditorElement>('trix-editor');
                        var btn = ed?.toolbarElement?.querySelector('[data-sre-action="fullscreen"]') || null;
                        if (ed) toggleFullscreen(ed, btn);
                        else field.classList.remove('rich-editor-field--fullscreen');
                    });
                    return;
                }
            }
            var target = event.target as Element | null;
            if (!target || !target.closest) {
                return;
            }
            var editorEl = target.closest<RichTrixEditorElement>('trix-editor');
            if (editorEl && editorEl.editor && (event.ctrlKey || event.metaKey) && !event.altKey) {
                var k = event.key.toLowerCase();
                if (k === 'k') {
                    event.preventDefault();
                    openLinkDialog(editorEl);
                    return;
                }
                if (k === 'u') {
                    event.preventDefault();
                    if (editorEl.editor.attributeIsActive('underline')) {
                        editorEl.editor.deactivateAttribute('underline');
                    } else {
                        editorEl.editor.activateAttribute('underline');
                    }
                    syncToolbar(editorEl);
                    return;
                }
            }

            var toolbarEl = target.closest('trix-toolbar');
            if (!toolbarEl || !target.matches || !target.matches('button')) {
                return;
            }
            var group = target.closest('.trix-button-group') || toolbarEl;
            var buttons = Array.prototype.slice.call(group.querySelectorAll('button')) as HTMLElement[];
            var index = buttons.indexOf(target);
            if (index < 0) {
                return;
            }
            var next = -1;
            if (event.key === 'ArrowRight' || event.key === 'ArrowDown') {
                next = (index + 1) % buttons.length;
            } else if (event.key === 'ArrowLeft' || event.key === 'ArrowUp') {
                next = (index - 1 + buttons.length) % buttons.length;
            } else if (event.key === 'Home') {
                next = 0;
            } else if (event.key === 'End') {
                next = buttons.length - 1;
            }
            if (next >= 0) {
                event.preventDefault();
                buttons[next].focus();
            }
        });
    }

    SRE.toolbar = {
        html: toolbarHTML,
        bindEvents: bindEvents,
        sync: syncToolbar
    };
})();
