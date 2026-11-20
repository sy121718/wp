// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function() {
  "use strict";
  var TYPE_LABELS = {
    image: "图片",
    video: "视频",
    document: "文档",
    other: "其他"
  };
  var IMAGE_MIME_PREFIX = /^image\//;
  var MediaLib = {};
  function csrfToken() {
    var m = document.querySelector('meta[name="csrf-token"]');
    if (m && m.getAttribute("content")) return m.getAttribute("content");
    try {
      return sessionStorage.getItem("csrf_token") || "";
    } catch (e) {
      return "";
    }
  }
  function apiHeaders(extra) {
    var h = extra || {};
    var t = csrfToken();
    if (t) h["X-CSRF-Token"] = t;
    return h;
  }
  function api(path, opts) {
    var o = opts || {};
    var url = "/api/media/" + path;
    var headers = { "Content-Type": "application/json" };
    var init = { method: o.method || "GET", headers };
    if (init.method && init.method.toUpperCase() !== "GET") {
      var t = csrfToken();
      if (t) headers["X-CSRF-Token"] = t;
    }
    if (o.body) init.body = JSON.stringify(o.body);
    return fetch(url, init).then(function(r) {
      return r.json();
    }).then(function(j) {
      if (j.code && j.code >= 400) {
        var err = new Error(j.message || "请求失败");
        err.code = j.code;
        throw err;
      }
      return j.data;
    });
  }
  MediaLib.renderTree = function(container, tree, opts) {
    var o = opts || {};
    container.innerHTML = "";
    function build(nodes, ul) {
      nodes.forEach(function(n) {
        var li = document.createElement("li");
        var row = document.createElement("div");
        row.className = "media-tree-node" + (o.selectedId === n.id ? " is-selected" : "");
        row.dataset.id = String(n.id);
        var hasKids = !!(n.children && n.children.length);
        var caret = document.createElement("button");
        caret.type = "button";
        caret.className = "media-tree-caret" + (o.collapsed && o.collapsed[String(n.id)] ? " is-collapsed" : "");
        caret.title = hasKids ? "展开/收起" : "";
        if (!hasKids) caret.style.visibility = "hidden";
        caret.addEventListener("click", function(e) {
          e.stopPropagation();
          if (o.onToggle) o.onToggle(n.id, caret);
        });
        row.appendChild(caret);
        var label = document.createElement("span");
        label.className = "media-tree-label";
        label.textContent = n.category_name || n.name || "";
        label.addEventListener("click", function() {
          if (o.onSelect) o.onSelect(n.id, label.textContent);
        });
        row.appendChild(label);
        if (o.counts && o.counts[String(n.id)] !== void 0) {
          var cnt = document.createElement("span");
          cnt.className = "media-tree-count";
          cnt.textContent = String(o.counts[String(n.id)]);
          row.appendChild(cnt);
        }
        if (o.manage) {
          var act = document.createElement("span");
          act.className = "media-tree-actions";
          var add = document.createElement("button");
          add.type = "button";
          add.textContent = "＋";
          add.title = "新建子分类";
          add.addEventListener("click", function(e) {
            e.stopPropagation();
            if (o.onAdd) o.onAdd(n.id);
          });
          var edit = document.createElement("button");
          edit.type = "button";
          edit.textContent = "✎";
          edit.title = "改名/移动";
          edit.addEventListener("click", function(e) {
            e.stopPropagation();
            if (o.onEdit) o.onEdit(n);
          });
          var del = document.createElement("button");
          del.type = "button";
          del.textContent = "✕";
          del.title = "删除分类";
          del.addEventListener("click", function(e) {
            e.stopPropagation();
            if (o.onDelete) o.onDelete(n);
          });
          act.appendChild(add);
          act.appendChild(edit);
          act.appendChild(del);
          row.appendChild(act);
        }
        li.appendChild(row);
        if (hasKids) {
          var sub = document.createElement("ul");
          sub.className = "media-tree-children";
          if (o.collapsed && o.collapsed[String(n.id)]) sub.classList.add("is-collapsed");
          build(n.children || [], sub);
          li.appendChild(sub);
        }
        ul.appendChild(li);
      });
    }
    build(tree || [], container);
  };
  MediaLib.filterTree = function(nodes, keyword) {
    if (!keyword) return nodes;
    function hit(n) {
      var self = (n.category_name || n.name || "").toLowerCase().indexOf(keyword) >= 0;
      if (n.children && n.children.length) {
        var kids = n.children.filter(hit);
        if (kids.length) {
          n = Object.assign({}, n, { children: kids });
          return true;
        }
      }
      return self;
    }
    return nodes.filter(hit);
  };
  MediaLib.list = function(opts) {
    var qs = [];
    qs.push("page=" + (opts.page || 1));
    qs.push("limit=" + (opts.limit || 24));
    if (opts.type && opts.type !== "all") qs.push("file_type=" + encodeURIComponent(opts.type));
    if (opts.categoryId && opts.categoryId > 0) qs.push("category_id=" + opts.categoryId);
    if (opts.search) qs.push("search=" + encodeURIComponent(opts.search));
    return api("list?" + qs.join("&"));
  };
  MediaLib.typeLabel = function(t) {
    return TYPE_LABELS[t] || t || "其他";
  };
  MediaLib.formatSize = function(bytes) {
    if (bytes == null) return "";
    if (bytes < 1024) return bytes + " B";
    if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + " KB";
    return (bytes / 1024 / 1024).toFixed(1) + " MB";
  };
  MediaLib.formatTime = function(s) {
    return (s || "").replace("T", " ").substring(0, 16);
  };
  MediaLib.isImage = function(mime, type) {
    if (type === "image") return true;
    return IMAGE_MIME_PREFIX.test(mime || "");
  };
  MediaLib.thumbUrl = function(item) {
    if (!item || !item.url) return null;
    if (MediaLib.isImage(item.mime_type, item.file_type)) return item.url;
    return null;
  };
  MediaLib.api = api;
  MediaLib.csrfToken = csrfToken;
  MediaLib.apiHeaders = apiHeaders;
  MediaLib.parseExtra = function(item) {
    var out = { alt: "", title: "", description: "" };
    try {
      var parsed = JSON.parse(item.extra_info || "{}");
      var extra = parsed && typeof parsed === "object" ? parsed : {};
      out.alt = textField(extra.alt);
      out.title = textField(extra.title);
      out.description = textField(extra.description);
    } catch (e) {
    }
    return out;
  };
  function textField(v) {
    return v ? String(v) : "";
  }
  window.MediaLib = MediaLib;
})();
