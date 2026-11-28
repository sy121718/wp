// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function() {
  "use strict";
  var SRE = window.SkyRichEditor = window.SkyRichEditor || {};
  if (SRE.image) return;
  var MIME = "application/vnd.go-wp.rich-editor.image+json";
  function imageHTML(payload) {
    if (!payload || payload.type !== "image" || typeof payload.html !== "string") return null;
    var holder = document.createElement("div");
    holder.innerHTML = SRE.cleanHTML(payload.html);
    return holder.querySelector("img")?.outerHTML || null;
  }
  function contentFor(image) {
    var preview = document.createElement("span");
    preview.dataset.srePayload = SRE.util.encodePayload({ type: "image", html: image.outerHTML });
    preview.appendChild(image.cloneNode(true));
    return preview.outerHTML;
  }
  SRE.image = {
    mime: MIME,
    toDocumentHTML: imageHTML,
    hydrate: function(image) {
      var figure = document.createElement("figure"), content = contentFor(image);
      figure.dataset.trixAttachment = JSON.stringify({ contentType: MIME, content, filename: image.alt || "图片" });
      figure.dataset.trixContentType = MIME;
      figure.innerHTML = content;
      return figure;
    },
    insert: function(editor) {
      var picker = window.WBUI?.openMediaPicker;
      if (typeof picker !== "function") return;
      picker(function(url) {
        if (!url) return;
        var image = document.createElement("img");
        image.src = url;
        image.alt = "";
        var Trix = window.Trix;
        if (Trix) editor.insertAttachment(new Trix.Attachment({ contentType: MIME, content: contentFor(image), filename: "图片" }));
      });
    }
  };
  document.addEventListener("trix-attachment-add", function(event) {
    var att = event.attachment;
    if (!att || att.file) return;
    if (!att.getAttribute("url") && !att.getAttribute("content")) att.remove();
  });
})();
