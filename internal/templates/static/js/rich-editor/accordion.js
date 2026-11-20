// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function() {
  "use strict";
  var SRE = window.SkyRichEditor = window.SkyRichEditor || {};
  if (SRE.accordion) {
    return;
  }
  var TRIM_SPACE_RE = /^\s+|\s+$/g;
  function attachmentFor(payload) {
    var Trix = window.Trix;
    if (!Trix) {
      return null;
    }
    var title = String(payload && payload.title || "折叠块");
    return new Trix.Attachment({
      contentType: SRE.MIME.ACCORDION,
      content: SRE.util.encodePayload({
        type: "accordion",
        title,
        body: String(payload && payload.body || "")
      }),
      filename: title
    });
  }
  function insert(editorController) {
    SRE.dialog.open({
      title: "插入折叠块",
      fields: [
        { name: "title", label: "标题（点击展开的那一行）", type: "text", value: "", placeholder: "例如：常见问题一" },
        { name: "body", label: "内容（空行分段）", type: "textarea", rows: 6, value: "" }
      ],
      onSubmit: function(values) {
        var att = attachmentFor({ title: String(values.title || "折叠块"), body: String(values.body || "") });
        if (att && editorController) {
          editorController.insertAttachment(att);
        }
      }
    });
  }
  function edit(editorController, range, payload) {
    SRE.dialog.open({
      title: "编辑折叠块",
      fields: [
        { name: "title", label: "标题（点击展开的那一行）", type: "text", value: payload && payload.title || "" },
        { name: "body", label: "内容（空行分段）", type: "textarea", rows: 8, value: payload && payload.body || "" }
      ],
      onSubmit: function(values) {
        var att = attachmentFor({ title: String(values.title || "折叠块"), body: String(values.body || "") });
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
  function hydrate(detailsEl) {
    var summary = detailsEl.querySelector("summary");
    var title = summary ? String(summary.textContent || "").replace(TRIM_SPACE_RE, "") : "折叠块";
    var clone = detailsEl.cloneNode(true);
    var cloneSummary = clone.querySelector("summary");
    if (cloneSummary) {
      cloneSummary.parentNode.removeChild(cloneSummary);
    }
    var body = SRE.util.toPlainText(clone.innerHTML);
    var figure = document.createElement("figure");
    figure.setAttribute("data-trix-attachment", JSON.stringify({
      contentType: SRE.MIME.ACCORDION,
      content: SRE.util.encodePayload({ type: "accordion", title, body }),
      filename: title
    }));
    figure.setAttribute("data-trix-content-type", SRE.MIME.ACCORDION);
    figure.className = "attachment attachment--preview sre-attachment";
    figure.innerHTML = '<span class="sre-attachment__badge">折叠块：' + SRE.util.escapeHTML(title) + "</span>";
    return figure;
  }
  function toDocumentHTML(payload) {
    if (!payload || payload.type !== "accordion") {
      return null;
    }
    var title = SRE.util.escapeHTML(payload.title || "折叠块");
    var body = SRE.util.plainTextToHTML(payload.body || "");
    return "<details><summary>" + title + "</summary>" + body + "</details>";
  }
  SRE.accordion = {
    mime: SRE.MIME.ACCORDION,
    insert,
    edit,
    hydrate,
    toDocumentHTML
  };
})();
