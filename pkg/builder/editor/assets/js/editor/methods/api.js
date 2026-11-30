// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import { flushGeometryEdits } from "../geometry-inspector.js";
import { cancelGeometry } from "../geometry-canvas.js";
import { getHost } from "../core.js";
function errorDetail(error, doc) {
  if (!error || typeof error !== "object") return "";
  var data = error.data;
  if (!data || typeof data !== "object") return "";
  var details = data.details;
  if (!Array.isArray(details)) return "";
  var parts = details.map(function(item) {
    if (!item || typeof item !== "object") return "";
    var args = item.args;
    if (!args || typeof args !== "object") return "";
    var pairs = Object.keys(args).map(function(key) {
      return key + "=" + String(args[key]);
    });
    var index = Number(args.index);
    if (Number.isInteger(index) && index >= 0 && doc) {
      var node = doc.root[index];
      if (node) pairs.push("节点=" + node.id);
    }
    return pairs.join(" ");
  }).filter(Boolean);
  return parts.join("；");
}
async function postJSON(url, body) {
  const response = await fetch(url, {
    method: "POST",
    credentials: "same-origin",
    headers: getHost().csrfHeaders({ "Content-Type": "application/json" }),
    body: JSON.stringify(body)
  });
  let result;
  try {
    result = await response.json();
  } catch {
    throw new Error("服务返回了无法识别的结果，请重试。");
  }
  if (!response.ok || !result || (result.code ?? 0) >= 400) {
    const error = new Error(result && result.message || "操作失败，请重试。");
    error.status = response.status;
    error.data = result && result.data;
    throw error;
  }
  return result.data || {};
}
const apiMethods = {
  async request(url, body) {
    return postJSON(url, body);
  },
  async persistDraft(savedDocument) {
    return getHost().save(this, savedDocument);
  },
  async saveDraft() {
    var self = this;
    if (self._saveRunning) {
      self._saveQueued = true;
      if (!this.notice.startsWith("已自动调整继承值：")) this.setNotice("正在保存，已排队，稍后自动提交最新修改。");
      return self._saveRunning.then(function() {
        if (self._saveQueued) return self.saveDraft();
        return true;
      });
    }
    self._saveQueued = false;
    var run = (async function() {
      if (!await flushGeometryEdits(self)) {
        console.warn("几何日志未收敛，已按当前文档保存");
      }
      cancelGeometry(self);
      if (!self._saveQueued) {
        if (!self.notice.startsWith("已自动调整继承值：")) self.notice = "";
        self.renderUI();
      }
      var savedDocument = JSON.stringify(self.doc);
      self.busy = true;
      self.renderUI();
      try {
        var data = await self.persistDraft(savedDocument);
        self.afterSave(data, savedDocument);
        getHost().afterSave(self, savedDocument);
        return true;
      } catch (error) {
        self.saveState = "error";
        var detail = errorDetail(error, self.doc);
        var message = error.message || "网络连接失败，请重试；当前修改仍保留。";
        self.setNotice(detail ? message + "：" + detail : message);
        return false;
      } finally {
        self.busy = false;
        self._saveRunning = void 0;
        self.renderUI();
      }
    })();
    self._saveRunning = run;
    return run;
  },
  afterSave(data, savedDocument) {
    data = data || {};
    this.draftVersion = Number(data["draftVersion"] || data["version"] || this.draftVersion);
    var unchanged = savedDocument === JSON.stringify(this.doc);
    this.saveState = unchanged ? "saved" : "dirty";
    if (unchanged) {
      this.clearBackup();
      this.notice = "已保存 · 版本 " + this.draftVersion;
    } else {
      this.backupDoc();
    }
    getHost().onSaved(this, data);
    this.renderUI();
  },
  async publishFlow() {
    if (!await flushGeometryEdits(this)) console.warn("几何日志未收敛，已按当前文档发布");
    cancelGeometry(this);
    if (this.busy) return false;
    return getHost().publish(this);
  },
  buildAndPublish() {
    var self = this;
    if (this.busy) return;
    getHost().confirmPublish(this, function() {
      self.publishFlow();
    });
  }
};
export {
  apiMethods
};
