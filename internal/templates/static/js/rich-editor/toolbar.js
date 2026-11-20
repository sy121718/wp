// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function() {
  "use strict";
  var SRE = window.SkyRichEditor = window.SkyRichEditor || {};
  if (SRE.toolbar) {
    return;
  }
  function attrButton(attribute, label, title) {
    return '<button type="button" class="trix-button sre-toolbar-btn" data-trix-attribute="' + attribute + '" title="' + title + '">' + label + "</button>";
  }
  function actionButton(action, label, title) {
    return '<button type="button" class="trix-button sre-toolbar-btn" data-trix-action="' + action + '" title="' + title + '">' + label + "</button>";
  }
  function toolbarHTML() {
    var html = [];
    html.push('<div class="trix-button-row sre-toolbar-row">');
    html.push('<span class="trix-button-group" data-trix-button-group="text-tools">');
    html.push(attrButton("bold", "B", "加粗"));
    html.push(attrButton("italic", "I", "斜体"));
    html.push(attrButton("strike", "S", "删除线"));
    html.push(attrButton("href", "链接", "插入或编辑链接"));
    html.push("</span>");
    html.push('<span class="trix-button-group" data-trix-button-group="block-tools">');
    for (var i = 0; i < SRE.blocks.LEVELS.length; i++) {
      var level = SRE.blocks.LEVELS[i];
      html.push('<button type="button" class="trix-button sre-toolbar-btn" data-sre-block="' + level.name + '" title="' + level.label + '" aria-pressed="false">H' + (i + 1) + "</button>");
    }
    html.push('<button type="button" class="trix-button sre-toolbar-btn" data-sre-block="paragraph" title="普通段落" aria-pressed="true">段落</button>');
    html.push("</span>");
    html.push('<span class="trix-button-group" data-trix-button-group="block-tools-extra">');
    html.push(attrButton("bullet", "• 列表", "无序列表"));
    html.push(attrButton("number", "1. 列表", "有序列表"));
    html.push(attrButton("quote", "引用", "引用块"));
    html.push(attrButton("code", "</> 代码", "代码块"));
    html.push("</span>");
    html.push('<span class="trix-button-group" data-trix-button-group="ext-tools">');
    html.push('<button type="button" class="trix-button sre-toolbar-btn" data-sre-insert="rule" title="插入水平线">水平线</button>');
    html.push('<button type="button" class="trix-button sre-toolbar-btn" data-sre-insert="table" title="插入表格">表格</button>');
    html.push('<button type="button" class="trix-button sre-toolbar-btn" data-sre-insert="accordion" title="插入折叠块">折叠块</button>');
    html.push('<button type="button" class="trix-button sre-toolbar-btn" data-sre-insert="image" title="插入图片">图片</button>');
    html.push('<button type="button" class="trix-button sre-toolbar-btn" data-sre-insert="attachment" title="插入附件">附件</button>');
    html.push("</span>");
    html.push('<span class="trix-button-group" data-trix-button-group="history-tools">');
    html.push(actionButton("undo", "撤销", "撤销"));
    html.push(actionButton("redo", "重做", "重做"));
    html.push("</span>");
    html.push("</div>");
    return html.join("");
  }
  function editorOfToolbar(toolbarEl) {
    var editor = toolbarEl.closest("trix-editor");
    if (editor) {
      return editor;
    }
    var editors = document.querySelectorAll("trix-editor");
    for (var i = 0; i < editors.length; i++) {
      if (editors[i].toolbarElement === toolbarEl) {
        return editors[i];
      }
    }
    return null;
  }
  function syncToolbar(editorEl) {
    if (!editorEl || !editorEl.editor) {
      return;
    }
    var toolbarEl = editorEl.toolbarElement;
    if (!toolbarEl) {
      return;
    }
    var current = SRE.blocks.currentBlock(editorEl.editor);
    var buttons = toolbarEl.querySelectorAll("[data-sre-block]");
    for (var i = 0; i < buttons.length; i++) {
      var on = buttons[i].getAttribute("data-sre-block") === current;
      buttons[i].setAttribute("aria-pressed", on ? "true" : "false");
      buttons[i].classList.toggle("sre-toolbar-btn--active", on);
    }
  }
  function bindEvents() {
    if (SRE.__toolbarBound) {
      return;
    }
    SRE.__toolbarBound = true;
    document.addEventListener("mousedown", function(event) {
      var target = event.target;
      if (target.closest && target.closest("trix-toolbar")) {
        event.preventDefault();
      }
    }, true);
    document.addEventListener("click", function(event) {
      var target = event.target;
      if (!target || !target.closest) {
        return;
      }
      var toolbarEl = target.closest("trix-toolbar");
      if (!toolbarEl) {
        return;
      }
      var editorEl = editorOfToolbar(toolbarEl);
      if (!editorEl || !editorEl.editor) {
        return;
      }
      var blockBtn = target.closest("[data-sre-block]");
      if (blockBtn) {
        event.preventDefault();
        editorEl.focus();
        SRE.blocks.switchBlock(editorEl.editor, blockBtn.getAttribute("data-sre-block"));
        syncToolbar(editorEl);
        return;
      }
      var insertBtn = target.closest("[data-sre-insert]");
      if (insertBtn) {
        event.preventDefault();
        editorEl.focus();
        var kind = insertBtn.getAttribute("data-sre-insert");
        if (kind === "image") {
          SRE.image.insert(editorEl.editor);
        } else if (kind === "attachment") {
          SRE.attachment.insert(editorEl.editor);
        } else if (kind === "rule") {
          SRE.rule.insert(editorEl.editor);
        } else if (kind === "table") {
          SRE.table.insert(editorEl.editor);
        } else if (kind === "accordion") {
          SRE.accordion.insert(editorEl.editor);
        }
      }
    });
    document.addEventListener("keydown", function(event) {
      var target = event.target;
      if (!target || !target.closest) {
        return;
      }
      var toolbarEl = target.closest("trix-toolbar");
      if (!toolbarEl || !target.matches || !target.matches("button")) {
        return;
      }
      var group = target.closest(".trix-button-group") || toolbarEl;
      var buttons = Array.prototype.slice.call(group.querySelectorAll("button"));
      var index = buttons.indexOf(target);
      if (index < 0) {
        return;
      }
      var next = -1;
      if (event.key === "ArrowRight" || event.key === "ArrowDown") {
        next = (index + 1) % buttons.length;
      } else if (event.key === "ArrowLeft" || event.key === "ArrowUp") {
        next = (index - 1 + buttons.length) % buttons.length;
      } else if (event.key === "Home") {
        next = 0;
      } else if (event.key === "End") {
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
    bindEvents,
    sync: syncToolbar
  };
})();
