// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function() {
  "use strict";
  var SRE = window.SkyRichEditor = window.SkyRichEditor || {};
  if (SRE.util) {
    return;
  }
  var MIME = {
    TABLE: "application/vnd.go-wp.rich-editor.table+json",
    ACCORDION: "application/vnd.go-wp.rich-editor.accordion+json",
    RULE: "application/vnd.go-wp.rich-editor.rule+json"
  };
  var TAG_RE = /<[a-zA-Z!/?][^>]*>/;
  function hasRichMarkup(src) {
    return TAG_RE.test(String(src == null ? "" : src));
  }
  var AMP_RE = /&/g;
  var LT_RE = /</g;
  var GT_RE = />/g;
  var DQUOTE_RE = /"/g;
  var SQUOTE_RE = /'/g;
  function escapeHTML(src) {
    return String(src == null ? "" : src).replace(AMP_RE, "&amp;").replace(LT_RE, "&lt;").replace(GT_RE, "&gt;").replace(DQUOTE_RE, "&#34;").replace(SQUOTE_RE, "&#39;");
  }
  var CRLF_RE = /\r\n/g;
  var CR_RE = /\r/g;
  var PARAGRAPH_SPLIT_RE = /\n[ \t]*\n+/;
  var BLOCK_TRIM_RE = /^[ \t\n]+|[ \t\n]+$/g;
  var NEWLINE_RE = /\n/g;
  function plainTextToHTML(src) {
    var s = String(src == null ? "" : src).replace(CRLF_RE, "\n").replace(CR_RE, "\n");
    var blocks = s.split(PARAGRAPH_SPLIT_RE);
    var out = [];
    for (var i = 0; i < blocks.length; i++) {
      var block = blocks[i].replace(BLOCK_TRIM_RE, "");
      if (!block) {
        continue;
      }
      out.push("<p>" + escapeHTML(block).replace(NEWLINE_RE, "<br>") + "</p>");
    }
    return out.join("");
  }
  function safeEditorHTML(src) {
    var s = String(src == null ? "" : src);
    if (!s) {
      return "";
    }
    return hasRichMarkup(s) ? s : plainTextToHTML(s);
  }
  function encodePayload(obj) {
    var json = JSON.stringify(obj);
    var bytes = new TextEncoder().encode(json);
    var bin = "";
    for (var i = 0; i < bytes.length; i++) {
      bin += String.fromCharCode(bytes[i]);
    }
    return btoa(bin);
  }
  function decodePayload(text) {
    try {
      var bin = atob(String(text || ""));
      var bytes = new Uint8Array(bin.length);
      for (var i = 0; i < bin.length; i++) {
        bytes[i] = bin.charCodeAt(i);
      }
      return JSON.parse(new TextDecoder().decode(bytes));
    } catch (err) {
      return null;
    }
  }
  var BLANK_LINE_RUN_RE = /\n{3,}/g;
  var EDGE_NEWLINES_RE = /^\n+|\n+$/g;
  function toPlainText(html) {
    var holder = document.createElement("div");
    holder.innerHTML = String(html == null ? "" : html);
    var blocks = holder.querySelectorAll("p,div,h1,h2,h3,h4,h5,h6,li,blockquote,pre,tr,summary");
    for (var i = 0; i < blocks.length; i++) {
      blocks[i].appendChild(document.createTextNode("\n"));
    }
    return String(holder.textContent || "").replace(BLANK_LINE_RUN_RE, "\n\n").replace(EDGE_NEWLINES_RE, "");
  }
  function focusEnd(el) {
    if (!el) {
      return;
    }
    var range = document.createRange();
    range.selectNodeContents(el);
    range.collapse(false);
    var sel = window.getSelection();
    sel.removeAllRanges();
    sel.addRange(range);
  }
  SRE.MIME = MIME;
  SRE.util = {
    hasRichMarkup,
    escapeHTML,
    plainTextToHTML,
    safeEditorHTML,
    encodePayload,
    decodePayload,
    toPlainText,
    focusEnd
  };
})();
