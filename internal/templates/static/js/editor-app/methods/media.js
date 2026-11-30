// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import { meta, csrfHeaders } from "../../editor/core.js";
import { normalizeMediaURL } from "../../editor/media-url.js";
function textOf(value) {
  return typeof value === "string" ? value : "";
}
function isUploadableImage(file) {
  return /\.(jpe?g|png|gif|webp)$/i.test(file.name) || /^image\//.test(file.type);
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
  _mediaMultiPickTarget: null,
  _mediaMulti: false,
  _mediaPicked: /* @__PURE__ */ new Map(),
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
    this._mediaMulti = false;
    this._mediaMultiPickTarget = null;
    this._mediaPicked = /* @__PURE__ */ new Map();
    this._mediaPickTarget = onPick;
    var modal = document.getElementById("wb-media-modal");
    if (!modal) return;
    modal.hidden = false;
    this.loadMediaTree();
    this.loadMediaList();
    this.syncMediaPickBar();
  },
  // openMediaPickerMulti 多选：同一个弹窗，点格子是切换选中而不是回填关闭。
  openMediaPickerMulti(onPick) {
    this.openMediaPicker(null);
    this._mediaMulti = true;
    this._mediaMultiPickTarget = onPick;
    this._mediaPicked = /* @__PURE__ */ new Map();
    this.syncMediaPickBar();
  },
  // 多选模式下点格子：切换该张的选中态，不关窗。
  toggleMediaPicked(cell, item, imageURL) {
    var key = String(item.id);
    item.url = imageURL;
    if (this._mediaPicked.has(key)) {
      this._mediaPicked.delete(key);
      cell.classList.remove("is-picked");
    } else {
      this._mediaPicked.set(key, item);
      cell.classList.add("is-picked");
    }
    this.syncMediaPickBar();
  },
  // 底部选择条：只在多选模式下存在，动态插进面板末尾（不改 layout.html，避免与并行改动冲突）。
  syncMediaPickBar() {
    var panel = document.querySelector("#wb-media-modal .wb-media-panel");
    if (!panel) return;
    var bar = panel.querySelector(".wb-media-pickbar");
    if (!this._mediaMulti) {
      if (bar) bar.remove();
      return;
    }
    var self = this;
    if (!bar) {
      bar = document.createElement("div");
      bar.className = "wb-media-pickbar";
      var count = document.createElement("span");
      count.className = "wb-media-pickcount";
      var spacer = document.createElement("span");
      spacer.className = "wb-flex-spacer";
      var cancel = document.createElement("button");
      cancel.type = "button";
      cancel.className = "wb-btn wb-btn-secondary wb-btn-sm";
      cancel.textContent = "取消";
      cancel.addEventListener("click", function() {
        self.closeMediaPicker();
      });
      var ok = document.createElement("button");
      ok.type = "button";
      ok.className = "wb-btn wb-btn-primary wb-btn-sm";
      ok.textContent = "加入选择";
      ok.addEventListener("click", function() {
        self.confirmMediaPick();
      });
      bar.append(count, spacer, cancel, ok);
      panel.appendChild(bar);
    }
    var label = bar.querySelector(".wb-media-pickcount");
    if (label) {
      label.textContent = this._mediaPicked.size ? "已选 " + this._mediaPicked.size + " 张" : "点选要加入的图片";
    }
    var confirm = bar.querySelector(".wb-btn-primary");
    if (confirm) confirm.disabled = this._mediaPicked.size === 0;
  },
  // 加入选择：先取快照再关窗（关窗会清空选中集），空选不回调。
  confirmMediaPick() {
    var pick = this._mediaMultiPickTarget;
    var picked = Array.from(this._mediaPicked.values());
    this.closeMediaPicker();
    if (!pick || !picked.length) return;
    var urls = [];
    picked.forEach(function(it) {
      if (it.url) urls.push(it.url);
    });
    pick(urls, picked);
  },
  // 媒体弹窗：加载分类树（左栏，复用 MediaLib 渲染；可搜索过滤）。
  loadMediaTree() {
    var self = this;
    fetch("/api/media/category/tree").then(function(r) {
      return r.json();
    }).then(function(body) {
      self._mediaTree = Array.isArray(body?.data) ? body.data : [];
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
    this._mediaMulti = false;
    this._mediaMultiPickTarget = null;
    this._mediaPicked = /* @__PURE__ */ new Map();
    this.syncMediaPickBar();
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
    }).then(function(body) {
      if (seq !== self._mediaReq) return;
      grid.innerHTML = "";
      var list = Array.isArray(body?.data?.list) ? body.data.list : [];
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
        if (self._mediaMulti && self._mediaPicked.has(String(item.id))) cell.classList.add("is-picked");
        cell.addEventListener("click", function() {
          if (self._mediaMulti) {
            self.toggleMediaPicked(cell, item, imageURL);
            return;
          }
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
    if (!isUploadableImage(file)) {
      alert("仅支持 JPG/PNG/GIF/WebP 图片");
      return;
    }
    var form = new FormData();
    form.append("file", file);
    fetch("/api/media/upload", { method: "POST", headers: csrfHeaders({}), body: form }).then(function(r) {
      if (!r.ok) throw new Error("上传失败，请稍后重试");
      return r.json();
    }).then(function(body) {
      if (body && body.code >= 400) {
        alert(body.message || "上传失败");
        return;
      }
      var item = body?.data;
      var imageURL = normalizeMediaURL(item?.url, meta.mediaBaseUrl || "");
      if (!item || !imageURL) {
        alert("上传响应缺少有效的完整媒体地址");
        return;
      }
      item.url = imageURL;
      if (self._mediaMulti) {
        self._mediaPicked.set(String(item.id || ""), item);
        self.syncMediaPickBar();
        self.loadMediaList();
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
      alert("上传失败，请检查网络后重试");
    });
  }
};
export {
  isUploadableImage,
  mediaMethods
};
