// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import { flushGeometryEdits } from "../geometry-inspector.js";
import { cancelGeometry } from "../geometry-canvas.js";
import { getHost } from "../core.js";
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
    if (!await flushGeometryEdits(this)) return false;
    cancelGeometry(this);
    if (this.busy) return false;
    var savedDocument = JSON.stringify(this.doc);
    this.busy = true;
    if (!this.notice.startsWith("已自动调整继承值：")) this.notice = "";
    this.renderUI();
    try {
      var data = await this.persistDraft(savedDocument);
      this.afterSave(data, savedDocument);
      getHost().afterSave(this, savedDocument);
      return true;
    } catch (error) {
      this.saveState = "error";
      this.setNotice(error.message || "网络连接失败，请重试；当前修改仍保留。");
      return false;
    } finally {
      this.busy = false;
      this.renderUI();
    }
  },
  afterSave(data, savedDocument) {
    data = data || {};
    this.draftVersion = Number(data["draftVersion"] || data["version"] || this.draftVersion);
    var unchanged = savedDocument === JSON.stringify(this.doc);
    this.saveState = unchanged ? "saved" : "dirty";
    if (unchanged) this.clearBackup();
    else this.backupDoc();
    getHost().onSaved(this, data);
    this.renderUI();
  },
  async publishFlow() {
    if (!await flushGeometryEdits(this)) return false;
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
