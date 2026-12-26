// rich-editor/block-level.js — 块级元素（标题/段落/对齐）、行内扩展属性（下划线/行内代码/高亮）与清除格式。
(function () {
    'use strict';
    const uiWords = globalThis.document?.getElementById?.('words-rich')?.dataset;

    var SRE = (window.SkyRichEditor = window.SkyRichEditor || {});
    var Trix = window.Trix as RichTrixApi | undefined;
    if (!Trix || !Trix.config || !Trix.config.blockAttributes) {
        return;
    }
    if (SRE.blockLevelInstalled) {
        return;
    }
    SRE.blockLevelInstalled = true;

    // 1. 注册常用行内文本格式（Trix 原生仅提供 bold/italic/strike/href）。
    if (Trix.config.textAttributes) {
        if (!Trix.config.textAttributes.underline) {
            Trix.config.textAttributes.underline = {
                tagName: 'u',
                inheritable: true,
                parser: function (el) {
                    if (!el || el.nodeType !== 1) return false;
                    if (el.tagName === 'U') return true;
                    return /underline/i.test(window.getComputedStyle(el).textDecorationLine || '');
                }
            };
        }
        if (!Trix.config.textAttributes.inlineCode) {
            Trix.config.textAttributes.inlineCode = {
                tagName: 'code',
                inheritable: true,
                parser: function (el) {
                    return !!(el && el.nodeType === 1 && el.tagName === 'CODE' && !el.closest('pre'));
                }
            };
        }
        if (!Trix.config.textAttributes.highlight) {
            Trix.config.textAttributes.highlight = {
                tagName: 'mark',
                inheritable: true,
                parser: function (el) {
                    return !!(el && el.nodeType === 1 && el.tagName === 'MARK');
                }
            };
        }
    }

    var BLOCK_ATTRS = ['heading1', 'heading2', 'heading3', 'heading4', 'heading5', 'paragraph'];
    var LEVELS: RichBlockLevel[] = [
        { name: 'heading1', tag: 'h1', label: (uiWords?.richHeading1 || '标题 1') },
        { name: 'heading2', tag: 'h2', label: (uiWords?.richHeading2 || '标题 2') },
        { name: 'heading3', tag: 'h3', label: (uiWords?.richHeading3 || '标题 3') },
        { name: 'heading4', tag: 'h4', label: (uiWords?.richHeading4 || '标题 4') },
        { name: 'heading5', tag: 'h5', label: (uiWords?.richHeading5 || '标题 5') }
    ];

    // 2. 为块级元素放行 class 属性承载段落对齐（sre-align-left|center|right）。
    // CSP 禁止 style 属性写入；Trix 的 htmlAttributes 只支持属性名透传，
    // 因此用 align class 驱动编辑器内渲染，提交时再转回 style 供服务端白名单保存。
    function allowAlignClass(cfg: RichTrixBlockAttribute | undefined): void {
        if (!cfg) return;
        var list = Array.isArray(cfg.htmlAttributes) ? cfg.htmlAttributes.slice() : [];
        if (list.indexOf('class') < 0) {
            list.push('class');
        }
        cfg.htmlAttributes = list;
    }

    for (var i = 0; i < LEVELS.length; i++) {
        Trix.config.blockAttributes[LEVELS[i].name] = {
            tagName: LEVELS[i].tag,
            terminal: true,
            breakOnReturn: true,
            htmlAttributes: ['class']
        };
    }

    Trix.config.blockAttributes.paragraph = {
        tagName: 'p',
        terminal: true,
        breakOnReturn: true,
        htmlAttributes: ['class']
    };
    Trix.config.blockAttributes['default'].tagName = 'p';
    allowAlignClass(Trix.config.blockAttributes['default']);
    allowAlignClass(Trix.config.blockAttributes.quote);
    allowAlignClass(Trix.config.blockAttributes.bullet);
    allowAlignClass(Trix.config.blockAttributes.number);

    function parseAlign(value: string | undefined): 'left' | 'center' | 'right' {
        if (!value) return 'left';
        var m = /(?:^|\s)sre-align-(left|center|right)(?:\s|$)/.exec(value);
        if (!m) return 'left';
        var v = m[1].toLowerCase();
        if (v === 'center' || v === 'right') return v;
        return 'left';
    }

    function currentAlign(editor: RichTrixEditorController | null | undefined): 'left' | 'center' | 'right' {
        if (!editor || !editor.getDocument || !editor.getSelectedRange) return 'left';
        var range = editor.getSelectedRange();
        var doc = editor.getDocument();
        if (!range || !doc || !doc.getBlockAtPosition) return 'left';
        var block = doc.getBlockAtPosition(range[0]);
        if (!block || !block.htmlAttributes) return 'left';
        return parseAlign(block.htmlAttributes.class);
    }

    function setAlign(editor: RichTrixEditorController | null | undefined, align: 'left' | 'center' | 'right'): void {
        if (!editor || !editor.getDocument || !editor.setHTMLAtributeAtPosition) return;
        var doc = editor.getDocument();
        var range = editor.getSelectedRange ? editor.getSelectedRange() : ([0, 0] as [number, number]);
        if (!doc.getLocationFromPosition || !doc.getPositionFromLocation || !doc.getBlockAtIndex) return;

        var startLoc = doc.getLocationFromPosition(range[0]);
        var endLoc = doc.getLocationFromPosition(range[1]);
        var fromIdx = startLoc ? startLoc.blockIndex : 0;
        var toIdx = endLoc ? endLoc.blockIndex : fromIdx;
        if (toIdx < fromIdx) toIdx = fromIdx;

        if (editor.recordUndoEntry) {
            editor.recordUndoEntry((uiWords?.richAlign || '段落对齐'));
        }
        for (var idx = fromIdx; idx <= toIdx; idx++) {
            var latestDoc = editor.getDocument();
            var block = latestDoc.getBlockAtIndex ? latestDoc.getBlockAtIndex(idx) : null;
            var pos = latestDoc.getPositionFromLocation ? latestDoc.getPositionFromLocation({ blockIndex: idx, offset: 0 }) : 0;
            if (!block) continue;
            if (align !== 'left' && block.getAttributes().length === 0) {
                editor.setSelectedRange([pos, pos]);
                editor.activateAttribute('paragraph');
            }
            editor.setHTMLAtributeAtPosition(pos, 'class', align === 'left' ? '' : 'sre-align-' + align);
        }
        editor.setSelectedRange(range);
    }

    function switchBlock(editorController: RichTrixEditorController | null | undefined, name: string | null): void {
        if (!editorController) {
            return;
        }
        var align = currentAlign(editorController);
        for (var i = 0; i < BLOCK_ATTRS.length; i++) {
            editorController.deactivateAttribute(BLOCK_ATTRS[i]);
        }
        if (name && name !== 'paragraph') {
            editorController.activateAttribute(name);
            return;
        }
        if (align !== 'left') {
            editorController.activateAttribute('paragraph');
            setAlign(editorController, align);
        }
    }

    function currentBlock(editorController: RichTrixEditorController | null | undefined): string {
        if (!editorController) {
            return 'paragraph';
        }
        for (var i = 0; i < LEVELS.length; i++) {
            if (editorController.attributeIsActive(LEVELS[i].name)) {
                return LEVELS[i].name;
            }
        }
        return 'paragraph';
    }

    function clearFormat(editorController: RichTrixEditorController | null | undefined): void {
        if (!editorController) {
            return;
        }
        if (editorController.recordUndoEntry) {
            editorController.recordUndoEntry((uiWords?.richClearFmt || '清除格式'));
        }
        var inlineAttrs = ['bold', 'italic', 'underline', 'strike', 'inlineCode', 'highlight', 'href'];
        for (var i = 0; i < inlineAttrs.length; i++) {
            editorController.deactivateAttribute(inlineAttrs[i]);
        }
        var extraBlocks = ['quote', 'code', 'bullet', 'number'];
        for (var j = 0; j < extraBlocks.length; j++) {
            if (editorController.attributeIsActive(extraBlocks[j])) {
                editorController.deactivateAttribute(extraBlocks[j]);
            }
        }
        setAlign(editorController, 'left');
        switchBlock(editorController, 'paragraph');
    }

    SRE.blocks = {
        LEVELS: LEVELS,
        ATTRS: BLOCK_ATTRS,
        switchBlock: switchBlock,
        currentBlock: currentBlock,
        setAlign: setAlign,
        currentAlign: currentAlign,
        clearFormat: clearFormat
    };
})();
