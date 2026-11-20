// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function() {
  "use strict";
  var SRE = window.SkyRichEditor = window.SkyRichEditor || {};
  if (SRE.ruleInstalled) {
    return;
  }
  SRE.ruleInstalled = true;
  function attachmentFor() {
    var Trix = window.Trix;
    if (!Trix) {
      return null;
    }
    return new Trix.Attachment({
      contentType: SRE.MIME.RULE,
      content: SRE.util.encodePayload({ type: "rule" }),
      filename: "分隔线"
    });
  }
  function insert(editorController) {
    var att = attachmentFor();
    if (!att || !editorController) {
      return false;
    }
    editorController.insertAttachment(att);
    return true;
  }
  function hydrate(node) {
    var Trix = window.Trix;
    var figure = document.createElement("figure");
    figure.setAttribute("data-trix-attachment", JSON.stringify({
      contentType: SRE.MIME.RULE,
      content: SRE.util.encodePayload({ type: "rule" }),
      filename: "分隔线"
    }));
    figure.setAttribute("data-trix-content-type", SRE.MIME.RULE);
    figure.className = "attachment attachment--preview sre-attachment";
    figure.innerHTML = '<span class="sre-attachment__badge">分隔线</span>';
    void Trix;
    void node;
    return figure;
  }
  function toDocumentHTML(payload) {
    if (!payload || payload.type !== "rule") {
      return null;
    }
    return "<hr>";
  }
  SRE.rule = {
    mime: SRE.MIME.RULE,
    hydrate,
    toDocumentHTML,
    insert,
    label: "分隔线"
  };
})();
