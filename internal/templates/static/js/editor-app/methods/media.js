// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import { meta, csrfHeaders } from "../../editor/core.js";
import { normalizeMediaURL } from "../../editor/media-url.js";
function recordOf(value) {
  return typeof value === "object" && value !== null ? value : null;
}
function assetList(value) {
  if (!Array.isArray(value)) return [];
  const out = [];
  for (const row of value) {
    const record = recordOf(row);
    if (record) out.push(record);
  }
  return out;
}
function treeOf(value) {
  if (!Array.isArray(value)) return [];
  const out = [];
  for (const row of value) {
    const record = recordOf(row);
    if (record) out.push(record);
  }
  return out;
}
function uploadedAsset(body) {
  if (!body) return {};
  const data = recordOf(body["data"]);
  if (!data) return {};
  const file = recordOf(data["file"]);
  return file || data;
}
function textOf(value) {
  return typeof value === "string" ? value : "";
}
const mediaMethods = {
  // initMediaPicker 绑定媒体弹层（关闭/遮罩/上传/搜索），由编辑器 init 调用。
  initMediaPicker() {
    var self = this;
    var close = document.getElementById("wb-media-close");
    if (close) close.addEventListener("click", function() {
      self.closeMediaPicker();
    });
    var search = document.getElementById("wb-media-search");
    var timer;
    if (search instanceof HTMLInputElement) {
      const searchInput = search;
      searchInput.addEventListener("input", function() {
        if (timer !== void 0) clearTimeout(timer);
        timer = setTimeout(function() {
          self._mediaSearch = searchInput.value.trim();
          self.loadMediaList();
        }, 300);
      });
    }
    var treeSearch = document.getElementById("wb-media-tree-search");
    if (treeSearch) treeSearch.addEventListener("input", function() {
      self.renderMediaTree();
    });
    var mask = document.querySelector("#wb-media-modal .wb-media-mask");
    if (mask) mask.addEventListener("click", function() {
      self.closeMediaPicker();
    });
    var uploadBtn = document.getElementById("wb-media-upload-btn");
    var uploadInput = document.getElementById("wb-media-upload-input");
    if (uploadBtn && uploadInput instanceof HTMLInputElement) {
      var input = uploadInput;
      uploadBtn.addEventListener("click", function() {
        input.click();
      });
      input.addEventListener("change", function() {
        if (input.files && input.files[0]) self.uploadMedia(input.files[0]);
        input.value = "";
      });
    }
  },
  // ---------------- 媒体库选择器 ----------------
  _mediaPickTarget: null,
  _mediaCache: null,
  _mediaCategory: 0,
  // 媒体弹窗当前分类筛选（0=全部）
  _mediaSearch: "",
  // 媒体弹窗名称搜索
  _mediaTree: [],
  resolveAssetUrl(assetIdOrUrl) {
    if (!assetIdOrUrl) return "";
    var normalized = normalizeMediaURL(assetIdOrUrl, meta.mediaBaseUrl || "");
    if (normalized && !/^\d+$/.test(String(assetIdOrUrl))) return normalized;
    var list = this._mediaCache || [];
    for (var i = 0; i < list.length; i++) {
      if (String(list[i].id) === String(assetIdOrUrl)) return normalizeMediaURL(list[i].url, meta.mediaBaseUrl || "");
    }
    return "";
  },
  openMediaPicker(onPick) {
    this._mediaPickTarget = onPick;
    var modal = document.getElementById("wb-media-modal");
    if (!modal) return;
    modal.hidden = false;
    this.loadMediaTree();
    this.loadMediaList();
  },
  // 媒体弹窗：加载分类树（左栏，复用 MediaLib 渲染；可搜索过滤）。
  loadMediaTree() {
    var self = this;
    fetch("/api/media/category/tree").then(function(r) {
      return r.json();
    }).then(function(raw) {
      var body = recordOf(raw);
      self._mediaTree = treeOf(body && body["data"]);
      self.renderMediaTree();
    }).catch(function() {
    });
  },
  renderMediaTree() {
    var self = this;
    var box = document.getElementById("wb-media-tree-list");
    if (!box) return;
    var lib = window.MediaLib;
    if (!lib) return;
    var search = document.getElementById("wb-media-tree-search");
    var kw = (search instanceof HTMLInputElement ? search.value : "").trim().toLowerCase();
    var tree = lib.filterTree(this._mediaTree, kw);
    box.innerHTML = "";
    var all = document.createElement("div");
    all.className = "wb-media-tree-node" + (this._mediaCategory === 0 ? " is-selected" : "");
    all.textContent = "全部";
    all.addEventListener("click", function() {
      self._mediaCategory = 0;
      self.renderMediaTree();
      self.loadMediaList();
    });
    box.appendChild(all);
    var ul = document.createElement("ul");
    ul.className = "wb-media-tree-children";
    var collapsed = this._mediaCollapsed || (this._mediaCollapsed = {});
    lib.renderTree(ul, tree, {
      selectedId: this._mediaCategory,
      collapsed,
      onToggle: function(id, caret) {
        collapsed[id] = !collapsed[id];
        caret.classList.toggle("is-collapsed", collapsed[id]);
        var sub = caret.parentElement ? caret.parentElement.nextElementSibling : null;
        if (sub) sub.classList.toggle("is-collapsed", collapsed[id]);
      },
      onSelect: function(id) {
        self._mediaCategory = id;
        self.renderMediaTree();
        self.loadMediaList();
      }
    });
    box.appendChild(ul);
  },
  closeMediaPicker() {
    var modal = document.getElementById("wb-media-modal");
    if (modal) modal.hidden = true;
    this._mediaPickTarget = null;
  },
  loadMediaList() {
    var gridNode = document.getElementById("wb-media-grid");
    if (!gridNode) return;
    const grid = gridNode;
    var self = this;
    if (!grid.firstChild) grid.innerHTML = '<p class="wb-empty">加载中…</p>';
    var seq = self._mediaReq = (self._mediaReq || 0) + 1;
    var qs = "page=1&limit=120";
    if (self._mediaCategory > 0) qs += "&category_id=" + self._mediaCategory;
    if (self._mediaSearch) qs += "&search=" + encodeURIComponent(self._mediaSearch);
    fetch("/api/media/list?" + qs).then(function(r) {
      return r.json();
    }).then(function(raw) {
      if (seq !== self._mediaReq) return;
      var body = recordOf(raw);
      var data = body && recordOf(body["data"]);
      grid.innerHTML = "";
      var list = assetList(data && data["list"]);
      self._mediaCache = list;
      if (!list.length) {
        grid.innerHTML = '<p class="wb-empty">媒体库为空，点右上「上传图片」</p>';
        return;
      }
      list.forEach(function(item) {
        var imageURL = normalizeMediaURL(item.url, meta.mediaBaseUrl || "");
        item.url = imageURL;
        if (!imageURL) return;
        var cell = document.createElement("button");
        cell.type = "button";
        cell.className = "wb-media-cell";
        cell.title = item.file_name || "";
        var isImg = /^image\//.test(item.mime_type || "") || item.file_type === "image";
        if (isImg) {
          var img = document.createElement("img");
          img.src = imageURL;
          img.alt = item.file_name || "";
          cell.appendChild(img);
        } else {
          var badge = document.createElement("span");
          badge.className = "wb-media-cell-badge";
          var typeLabels = { video: "视频", document: "文档", other: "文件" };
          var fileType = textOf(item.file_type);
          badge.textContent = typeLabels[fileType] || "文件";
          cell.appendChild(badge);
        }
        var cap = document.createElement("span");
        cap.textContent = item.file_name || "";
        cell.appendChild(cap);
        cell.addEventListener("click", function() {
          if (self._mediaPickTarget) self._mediaPickTarget(imageURL, String(item.id), item);
          self.closeMediaPicker();
        });
        grid.appendChild(cell);
      });
    }).catch(function() {
      if (seq === self._mediaReq) grid.innerHTML = '<p class="wb-empty">加载失败</p>';
    });
  },
  uploadMedia(file) {
    if (!file) return;
    var self = this;
    var form = new FormData();
    form.append("file", file);
    fetch("/api/media/upload", { method: "POST", headers: csrfHeaders({}), body: form }).then(function(r) {
      return r.json();
    }).then(function(raw) {
      var body = recordOf(raw);
      var code = body && typeof body["code"] === "number" ? body["code"] : 0;
      if (code && code >= 400) {
        alert(body && textOf(body["message"]) || "上传失败");
        return;
      }
      var item = uploadedAsset(body);
      var imageURL = normalizeMediaURL(item.url, meta.mediaBaseUrl || "");
      item.url = imageURL;
      if (!imageURL) {
        alert("上传响应缺少有效的完整媒体地址");
        return;
      }
      if (self._mediaPickTarget) {
        var pick = self._mediaPickTarget;
        self._mediaPickTarget = null;
        self.closeMediaPicker();
        pick(imageURL, String(item.id || ""), item);
        return;
      }
      self.loadMediaList();
    }).catch(function() {
      alert("上传失败");
    });
  }
};
export {
  mediaMethods
};
