// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function() {
  "use strict";
  var SRE = window.SkyRichEditor = window.SkyRichEditor || {};
  var BASE = "/static/js/rich-editor/";
  if (SRE.__booting) {
    if (SRE.boot) {
      SRE.boot();
    }
    if (SRE.rescan) {
      SRE.rescan();
    }
    return;
  }
  var MODULES = ["util.js", "block-level.js", "dialog.js", "horizontal-rule.js", "table.js", "accordion.js", "image.js", "attachment.js", "toolbar.js"];
  function loadOne(name) {
    return new Promise(function(resolve) {
      var script = document.createElement("script");
      script.src = BASE + name;
      script.async = false;
      script.onload = function() {
        resolve();
      };
      script.onerror = function() {
        console.error("[rich-editor] 模块加载失败：" + name);
        resolve();
      };
      document.head.appendChild(script);
    });
  }
  function loadAll() {
    return MODULES.reduce(function(chain, name) {
      return chain.then(function() {
        return loadOne(name);
      });
    }, Promise.resolve());
  }
  SRE.__booting = true;
  SRE.boot = boot;
  loadAll().then(boot).catch(function(err) {
    console.error("[rich-editor] 启动失败", err);
  });
  var CONVERTIBLE_BLOCK_TAG_RE = /<(table|details|hr)[\s/>]/i;
  function hydrateValue(raw) {
    var html = SRE.util.safeEditorHTML(raw);
    if (!html || !SRE.util.hasRichMarkup(html) || !html.match(CONVERTIBLE_BLOCK_TAG_RE)) {
      return html;
    }
    var doc = new DOMParser().parseFromString('<div id="sre-hydrate-root">' + html + "</div>", "text/html");
    var root = doc.getElementById("sre-hydrate-root");
    if (!root) {
      return html;
    }
    var details = root.querySelectorAll("details");
    for (var i = 0; i < details.length; i++) {
      var acc = SRE.accordion.hydrate(details[i]);
      if (acc) {
        details[i].parentNode.replaceChild(acc, details[i]);
      }
    }
    var tables = root.querySelectorAll("table");
    for (var j = 0; j < tables.length; j++) {
      var fig = SRE.table.hydrate(tables[j]);
      if (fig) {
        tables[j].parentNode.replaceChild(fig, tables[j]);
      }
    }
    var rules = root.querySelectorAll("hr");
    for (var k = 0; k < rules.length; k++) {
      var rule = SRE.rule.hydrate(rules[k]);
      if (rule) {
        rules[k].parentNode.replaceChild(rule, rules[k]);
      }
    }
    return root.innerHTML;
  }
  var ATTACHMENT_HANDLERS = {
    "application/vnd.go-wp.rich-editor.table+json": function() {
      return SRE.table;
    },
    "application/vnd.go-wp.rich-editor.accordion+json": function() {
      return SRE.accordion;
    },
    "application/vnd.go-wp.rich-editor.rule+json": function() {
      return SRE.rule;
    }
  };
  function documentHTML(editorValue) {
    var value = String(editorValue == null ? "" : editorValue);
    if (value.indexOf("data-trix-attachment") < 0) {
      return value;
    }
    var doc = new DOMParser().parseFromString('<div id="sre-doc-root">' + value + "</div>", "text/html");
    var root = doc.getElementById("sre-doc-root");
    if (!root) {
      return value;
    }
    var figures = root.querySelectorAll("figure[data-trix-attachment]");
    for (var i = 0; i < figures.length; i++) {
      var figure = figures[i];
      var attributes;
      try {
        attributes = JSON.parse(figure.getAttribute("data-trix-attachment") || "{}");
      } catch (err) {
        continue;
      }
      var factory = ATTACHMENT_HANDLERS[String(attributes.contentType)];
      if (!factory) {
        continue;
      }
      var payload = SRE.util.decodePayload(attributes.content);
      var html = factory().toDocumentHTML(payload);
      if (html == null) {
        continue;
      }
      var holder = doc.createElement("div");
      holder.innerHTML = html;
      var fragment = doc.createDocumentFragment();
      while (holder.firstChild) {
        fragment.appendChild(holder.firstChild);
      }
      figure.parentNode.replaceChild(fragment, figure);
    }
    return root.innerHTML;
  }
  function hydrateElement(editorEl) {
    if (!editorEl || editorEl.__sreHydrated) {
      return false;
    }
    var input = editorEl.inputElement;
    if (!input) {
      return false;
    }
    var next = hydrateValue(input.value);
    var changed = next !== input.value;
    if (changed) {
      input.value = next;
    }
    editorEl.__sreHydrated = true;
    return changed;
  }
  function adopt(editorEl) {
    if (!editorEl || editorEl.tagName !== "TRIX-EDITOR") {
      return;
    }
    if (editorEl.editor) {
      if (hydrateElement(editorEl)) {
        editorEl.editor.loadHTML(editorEl.inputElement.value);
      }
      SRE.toolbar.sync(editorEl);
    }
    if (!editorEl.__sreAdopted) {
      editorEl.__sreAdopted = true;
      editorEl.addEventListener("trix-selection-change", function() {
        SRE.toolbar.sync(editorEl);
      });
    }
  }
  function bindAttachmentEditing() {
    document.addEventListener("click", function(event) {
      var target = event.target;
      if (!target || !target.closest) {
        return;
      }
      var figure = target.closest("figure[data-trix-attachment]");
      if (!figure) {
        return;
      }
      const editorEl = figure.closest("trix-editor");
      if (!editorEl || !editorEl.editor) {
        return;
      }
      var attributes;
      try {
        attributes = JSON.parse(figure.getAttribute("data-trix-attachment") || "{}");
      } catch (err) {
        return;
      }
      var isTable = attributes.contentType === SRE.MIME.TABLE;
      var isAccordion = attributes.contentType === SRE.MIME.ACCORDION;
      if (!isTable && !isAccordion) {
        return;
      }
      var payload = SRE.util.decodePayload(attributes.content);
      setTimeout(function() {
        var editor = editorEl.editor;
        var range = editor.getSelectedRange();
        if (isTable) {
          SRE.table.edit(editor, range, payload);
        } else {
          SRE.accordion.edit(editor, range, payload);
        }
      }, 0);
    });
  }
  function bindFormSubmit() {
    document.addEventListener("submit", function(event) {
      var form = event.target;
      if (!form || form.tagName !== "FORM") {
        return;
      }
      var editors = document.querySelectorAll("trix-editor");
      for (var i = 0; i < editors.length; i++) {
        var editorEl = editors[i];
        var input = editorEl.inputElement;
        if (!input || input.form !== form) {
          continue;
        }
        input.value = documentHTML(input.value);
      }
    }, true);
  }
  function scanTree(node) {
    if (!node || node.nodeType !== 1) {
      return;
    }
    var el = node;
    if (el.matches && el.matches("trix-editor")) {
      adopt(el);
    }
    if (el.querySelectorAll) {
      var found = el.querySelectorAll("trix-editor");
      for (var i = 0; i < found.length; i++) {
        adopt(found[i]);
      }
    }
  }
  var rebootTries = 0;
  function scheduleReboot() {
    if (rebootTries >= 3) {
      return;
    }
    rebootTries++;
    setTimeout(function() {
      loadAll().then(boot);
    }, 100 * rebootTries);
  }
  function boot() {
    if (SRE.__booted) {
      return;
    }
    var Trix = window.Trix;
    if (!Trix || !Trix.config || !SRE.toolbar || !SRE.blocks) {
      console.error("[rich-editor] Trix 未加载或扩展模块缺失，重跑扩展模块");
      scheduleReboot();
      return;
    }
    SRE.__booted = true;
    Trix.config.toolbar.getDefaultHTML = SRE.toolbar.html;
    var toolbars = document.querySelectorAll("trix-toolbar");
    for (var i = 0; i < toolbars.length; i++) {
      toolbars[i].innerHTML = SRE.toolbar.html();
    }
    SRE.toolbar.bindEvents();
    bindAttachmentEditing();
    bindFormSubmit();
    document.addEventListener("trix-before-initialize", function(event) {
      var editorEl = event.target;
      if (!editorEl || editorEl.tagName !== "TRIX-EDITOR") {
        return;
      }
      hydrateElement(editorEl);
    });
    document.addEventListener("trix-initialize", function(event) {
      adopt(event.target);
    });
    var observer = new MutationObserver(function(records) {
      for (var j = 0; j < records.length; j++) {
        var added = records[j].addedNodes;
        for (var k = 0; k < added.length; k++) {
          scanTree(added[k]);
        }
      }
    });
    observer.observe(document.documentElement, { childList: true, subtree: true });
    SRE.rescan = function() {
      var editors = document.querySelectorAll("trix-editor");
      for (var n = 0; n < editors.length; n++) {
        adopt(editors[n]);
      }
      var bars = document.querySelectorAll("trix-toolbar");
      for (var m = 0; m < bars.length; m++) {
        if (!bars[m].querySelector(".sre-toolbar-row")) {
          bars[m].innerHTML = SRE.toolbar.html();
        }
      }
    };
    SRE.rescan();
  }
  SRE.rescan = SRE.rescan || function() {
  };
})();
