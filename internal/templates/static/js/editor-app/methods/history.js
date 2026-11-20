// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import { meta, csrfHeaders, morphHTML, wbBusy } from "../../editor/core.js";
const historyMethods = {
  // ---- 修订历史面板：草稿快照列表 + 一键恢复 ----
  // 列表由服务端渲染（fragments/history_list）；恢复动作服务端覆盖保存后整页刷新。
  loadHistoryHtmx() {
    var bodyNode = document.getElementById("wb-history-body");
    if (!bodyNode) return;
    const body = bodyNode;
    var self = this;
    if (!body.firstChild) body.innerHTML = '<p class="wb-empty">加载中…</p>';
    var form = new URLSearchParams();
    form.append("pageId", meta.pageId || "");
    fetch("/workbench/history", {
      method: "POST",
      credentials: "same-origin",
      headers: csrfHeaders({ "Content-Type": "application/x-www-form-urlencoded" }),
      body: form.toString()
    }).then(function(r) {
      return r.text();
    }).then(function(html) {
      morphHTML(body, html);
      self.bindHistoryHtmx(body);
    }).catch(function() {
      morphHTML(body, '<p class="wb-empty">加载失败</p>');
    });
  },
  bindHistoryHtmx(body) {
    var self = this;
    body.onclick = function(e) {
      var target = e.target;
      var btn = target instanceof Element ? target.closest("[data-wb-restore]") : null;
      if (!btn) return;
      var version = String(btn.getAttribute("data-wb-restore"));
      if (!confirm("恢复到 v" + version + "？当前草稿将覆盖保存为新修订。")) return;
      var form = new URLSearchParams();
      form.append("pageId", meta.pageId || "");
      form.append("version", version);
      var done = wbBusy(btn);
      fetch("/workbench/history/restore", {
        method: "POST",
        credentials: "same-origin",
        headers: csrfHeaders({ "Content-Type": "application/x-www-form-urlencoded" }),
        body: form.toString()
      }).then(function(r) {
        return r.json();
      }).then(function(j) {
        if (!j || j.code !== 200) {
          done();
          alert(j && j.message || "恢复失败");
          return;
        }
        window.location.reload();
      }).catch(function() {
        done();
        alert("恢复失败");
      });
    };
  },
  // 修订历史：列表与恢复均由服务端渲染（loadHistoryHtmx）。
  loadHistory() {
    this.loadHistoryHtmx();
  }
};
export {
  historyMethods
};
