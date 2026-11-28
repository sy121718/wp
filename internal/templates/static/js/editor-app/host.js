// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function createEditorHost(deps) {
  var meta = deps.meta || { pageId: "", version: 0 };
  var request = deps.request;
  var csrfHeaders = deps.csrfHeaders;
  var normalizeMedia = deps.normalizeMedia || function(v) {
    return String(v == null ? "" : v);
  };
  var openBusinessPreset = deps.openBusinessPreset;
  function requestPreviewURL(path, state) {
    var url = new URL(path, window.location.href);
    if (state && state !== "default")
      url.searchParams.set("previewState", state);
    else url.searchParams.delete("previewState");
    return url.pathname + url.search;
  }
  function saveBody(wb, savedDocument) {
    var spec = meta.target?.saveBody || {};
    var body = {};
    body[spec.idKey || "id"] = meta.pageId;
    body[spec.documentKey || "draftDocument"] = JSON.parse(savedDocument);
    if (spec.versionKey || !meta.target)
      body[spec.versionKey || "expectedVersion"] = wb.draftVersion;
    if (spec.pathKey && meta.draftPath !== void 0)
      body[spec.pathKey] = meta.draftPath;
    if (!meta.target) body.draftPath = meta.draftPath;
    var fields = meta;
    Object.entries(spec.extras || {}).forEach(function([key, from]) {
      var value = fields[from];
      if (value !== void 0) body[key] = value;
    });
    return body;
  }
  function saveBlock(url, body) {
    return fetch(url, {
      method: "POST",
      credentials: "same-origin",
      headers: csrfHeaders({ "Content-Type": "application/json" }),
      body: JSON.stringify(body)
    }).then(function(response) {
      return response.text().then(function() {
        if (!response.ok) {
          var error = new Error(
            "保存失败（HTTP " + response.status + "）"
          );
          error.status = response.status;
          throw error;
        }
        return {};
      });
    });
  }
  function safeReturnURL() {
    var path = String(meta.returnUrl || "").trim();
    if (!path || path.length > 512 || path[0] !== "/" || path.indexOf("//") !== -1 || /[\\\x00-\x1f\x7f]/.test(path))
      return "";
    var target = new URL(path, window.location.href);
    return target.origin === window.location.origin ? target.href : "";
  }
  function previewRequestURL(path, state) {
    return requestPreviewURL(path, state);
  }
  var host = {
    csrfHeaders,
    normalizeAssetURL: normalizeMedia,
    blocks: function() {
      return meta.blocks || [];
    },
    presets: function() {
      return meta.businessPresets || [];
    },
    openBusinessPreset: function(wb, preset) {
      return openBusinessPreset(wb, preset);
    },
    cloneBlock: function(block) {
      return request("/api/block/clone", {
        id: block.id
      }).then(function(data) {
        var doc = data?.document;
        return doc && typeof doc === "object" && "root" in doc && Array.isArray(doc.root) ? doc.root : [];
      });
    },
    structureSlots: function() {
      var struct = deps.currentDoc?.()?.settings.structure || {};
      var theme = meta.themeSettings;
      var themeStruct = theme && typeof theme === "object" ? theme : {};
      var slots = [
        { label: "页眉", key: "headerBlockId" },
        { label: "页脚", key: "footerBlockId" }
      ];
      var out = [];
      slots.forEach(function(s) {
        var id = struct[s.key] || themeStruct[s.key] || "";
        if (!id) return;
        var blk = (meta.blocks || []).find(function(b) {
          return b.id === id;
        });
        var shown = String(id);
        out.push({
          label: s.label,
          id: shown,
          name: blk ? blk.name : shown.slice(0, 8) + "…"
        });
      });
      return out;
    },
    openBlockEditor: function(id) {
      window.open("/workbench?block=" + encodeURIComponent(id), "_blank");
    },
    slotFacts: function(_wb, slot) {
      var labels = {
        header: "页眉",
        footer: "页脚",
        announcement: "公告条"
      };
      var label = labels[slot.slot] || slot.slot;
      var refName = "";
      (meta.blocks || []).forEach(function(b) {
        if (b.id === slot.ref) refName = b.name;
      });
      var isTemplate = slot.refKind === "template";
      var refID = isTemplate ? slot.ref.replace(/^__structure_template__/, "") : slot.ref;
      return {
        label,
        ref: slot.ref,
        refName,
        degradable: !!slot.degradable,
        editURL: (isTemplate ? "/workbench?template=" : "/workbench?block=") + encodeURIComponent(refID) + "&returnUrl=" + encodeURIComponent(location.pathname + location.search),
        editLabel: isTemplate ? "结构模板" : "全局块"
      };
    },
    fetchInspector: function(wb, node) {
      var body = new URLSearchParams();
      body.set("nodeId", node.id);
      body.set("document", JSON.stringify(wb.doc));
      body.set("tab", "");
      body.set("device", wb.device);
      if (meta.projectId) body.set("projectId", meta.projectId);
      return fetch("/workbench/inspector", {
        method: "POST",
        credentials: "same-origin",
        headers: csrfHeaders({
          "Content-Type": "application/x-www-form-urlencoded"
        }),
        body: body.toString()
      }).then(function(r) {
        if (!r.ok) throw new Error("面板请求失败");
        return r.text();
      });
    },
    fetchOutline: function(wb) {
      var body = new URLSearchParams();
      body.set("document", JSON.stringify(wb.doc));
      body.set("selectedId", wb.selectedId || "");
      body.set("filter", wb.filter || "");
      return fetch("/workbench/outline", {
        method: "POST",
        credentials: "same-origin",
        headers: csrfHeaders({
          "Content-Type": "application/x-www-form-urlencoded"
        }),
        body: body.toString()
      }).then(function(r) {
        if (!r.ok) throw new Error("outline");
        return r.text();
      });
    },
    createNavigation: function(_wb, item) {
      if (!meta.projectId)
        return Promise.reject(
          new Error("当前文档没有站点工程上下文，无法新建菜单项。")
        );
      var body = new URLSearchParams();
      body.set("projectId", meta.projectId);
      body.set("title", item.title);
      body.set("path", item.path);
      body.set("kind", item.kind);
      return fetch("/workbench/navigation/create", {
        method: "POST",
        credentials: "same-origin",
        headers: csrfHeaders({
          "Content-Type": "application/x-www-form-urlencoded"
        }),
        body: body.toString()
      }).then(function(r) {
        return r.json();
      }).then(function(j) {
        if (!j || j.code && j.code >= 400 || !j.data)
          throw new Error(j && j.message || "新建失败，请稍后重试。");
        return j.data;
      });
    },
    // 文章选择器：搜标题 / 按 id 回填标题。端点归应用，编辑器只认事实。
    searchArticles: function(query) {
      return fetch("/workbench/article-search", {
        method: "POST",
        credentials: "same-origin",
        headers: csrfHeaders({ "Content-Type": "application/json" }),
        body: JSON.stringify({
          q: query.q || "",
          limit: query.limit || 0,
          ids: query.ids || []
        })
      }).then(function(r) {
        return r.json();
      }).then(function(j) {
        if (!j || j.code && j.code >= 400)
          throw new Error(j && j.message || "文章搜索失败，请稍后重试。");
        return (j.data || []).map(function(item) {
          return {
            id: item.id,
            title: item.title,
            slug: item.slug,
            updatedAt: Number(item.updatedAt || 0)
          };
        });
      });
    },
    uploadURL: "/api/media/upload",
    collections: function() {
      return fetch("/api/content/collections", {
        credentials: "same-origin",
        headers: { Accept: "application/json" }
      }).then(function(r) {
        return r.json();
      }).then(function(j) {
        return j && j.data && j.data.collections || [];
      });
    },
    loadActionTargets: function(_wb, lang) {
      var query = new URLSearchParams({
        projectId: meta.projectId || "",
        lang,
        actionTargetsOnly: "true"
      });
      function read(path) {
        return fetch(path + "?" + query.toString(), {
          credentials: "same-origin",
          redirect: "error",
          headers: { Accept: "application/json" }
        }).then(function(response) {
          return response.json().then(function(body) {
            if (!response.ok || !body || body.code !== 0 && body.code !== 200)
              throw new Error(body && body.message || "目标读取失败，请重试");
            return body.data || [];
          });
        });
      }
      return Promise.allSettled([
        read("/api/page/list"),
        read("/api/presentation/list")
      ]).then(function(results) {
        var failures = results.filter(function(r) {
          return r.status === "rejected";
        });
        if (failures.length === results.length)
          throw failures[0].reason;
        var data = results.map(function(r) {
          return r.status === "fulfilled" ? r.value : [];
        });
        function published(rows, kind) {
          return (rows || []).flatMap(function(row) {
            if (!row || row.projectId !== meta.projectId) return [];
            var publication = (row.publications || []).find(function(pub) {
              return pub.lang === lang && pub.artifactId && pub.artifactHash && pub.activePath;
            });
            return publication ? [{ kind, id: row.id, label: publication.activePath }] : [];
          });
        }
        return {
          targets: published(data[0], "page").concat(
            published(data[1], "presentation")
          ),
          failures: failures.length
        };
      });
    },
    save: function(wb, savedDocument) {
      var target = meta.target;
      var url = target && target.save && target.save.path || "";
      if (!url) throw new Error("编辑器未提供保存端点");
      var body = saveBody(wb, savedDocument);
      if (target && target.type === "block") {
        return saveBlock(url, body);
      }
      return request(url, body).catch(function(error) {
        if (error.status === 409 && target && target.type === "instance" && window.confirm(
          error.message || "这次改动会让本商品转为独立文档，继续？"
        )) {
          body["confirmDetach"] = true;
          return request(url, body);
        }
        throw error;
      });
    },
    afterSave: function(wb, savedDocument) {
      if (!meta.target || meta.target.type !== "block" || savedDocument !== JSON.stringify(wb.doc))
        return;
      var href = safeReturnURL();
      if (href) window.location.assign(href);
    },
    onSaved: function(_wb, data) {
      if (data && data["renderMode"] && data["renderMode"] !== meta.renderMode) {
        meta.renderMode = String(data["renderMode"]);
        var badge = document.getElementById("wb-instance-mode");
        if (badge) badge.textContent = "独立文档（只影响这个商品）";
      }
    },
    publish: function(wb) {
      var savedDocument = JSON.stringify(wb.doc);
      wb.busy = true;
      wb.notice = "";
      wb.renderUI();
      return wb.persistDraft(savedDocument).then(function(data) {
        wb.afterSave(data, savedDocument);
        return request("/api/page/build", {
          id: meta.pageId,
          expectedVersion: wb.draftVersion
        });
      }).then(function() {
        return request("/api/page/publish", {
          id: meta.pageId
        });
      }).then(function() {
        wb.setNotice(
          wb.saveState === "dirty" ? "已发布保存时的版本；后续修改尚未保存。" : "页面已发布"
        );
        return true;
      }).catch(function(error) {
        wb.saveState = "error";
        wb.setNotice(error.message || "发布失败，请重试。");
        return false;
      }).finally(function() {
        wb.busy = false;
        wb.renderUI();
      });
    },
    confirmPublish: function(wb, run) {
      if (meta.saveBase === "block" || meta.saveBase === "template")
        return wb.saveDraft();
      window.WBUI.confirm("将保存当前草稿并构建发布，确认？", run, {
        title: "发布页面",
        ok: "保存并发布"
      });
    },
    submitPreview: function(wb, frame) {
      var form = document.getElementById(
        "wb-preview-form"
      );
      if (!form) {
        form = document.createElement("form");
        form.id = "wb-preview-form";
        form.method = "POST";
        form.target = frame.name || "wb-canvas";
        form.style.display = "none";
        [
          "id",
          "expectedVersion",
          "draftDocument",
          "csrf_token",
          "projectId",
          "instance",
          "entityType",
          "entityId"
        ].forEach(function(name) {
          var el = document.createElement("input");
          el.name = name;
          form.appendChild(el);
        });
        document.body.appendChild(form);
      }
      var f = form;
      var field = function(name) {
        return f.elements.namedItem(name);
      };
      if (meta.saveBase === "template" || meta.saveBase === "instance") {
        f.action = requestPreviewURL(
          "/workbench/template/preview",
          wb.previewState
        );
        field("id").value = meta.saveBase === "instance" ? "" : meta.pageId;
        field("instance").value = meta.saveBase === "instance" ? meta.pageId : "";
        field("entityType").value = meta.entityType || "";
        field("entityId").value = meta.entityId || "";
      } else {
        f.action = requestPreviewURL(
          meta.saveBase === "block" ? "/workbench/block/preview" : "/workbench/preview",
          wb.previewState
        );
        field("id").value = meta.pageId;
        field("expectedVersion").value = String(wb.draftVersion);
      }
      field("projectId").value = meta.projectId || "";
      field("draftDocument").value = JSON.stringify(wb.doc);
      field("csrf_token").value = deps.csrfToken ? deps.csrfToken() : "";
      f.submit();
    },
    fetchPreview: function(wb) {
      var body = new URLSearchParams();
      var url;
      if (meta.saveBase === "template" || meta.saveBase === "instance") {
        url = requestPreviewURL("/workbench/template/preview", wb.previewState);
        body.set("id", meta.saveBase === "instance" ? "" : meta.pageId);
        if (meta.saveBase === "instance") body.set("instance", meta.pageId);
        body.set("entityType", meta.entityType || "");
        body.set("entityId", meta.entityId || "");
        body.set("projectId", meta.projectId || "");
      } else {
        url = requestPreviewURL(
          meta.saveBase === "block" ? "/workbench/block/preview" : "/workbench/preview",
          wb.previewState
        );
        body.set("id", meta.pageId);
        body.set("expectedVersion", String(wb.draftVersion));
        body.set("projectId", meta.projectId || "");
      }
      var documentFingerprint = JSON.stringify(wb.doc);
      body.set("draftDocument", documentFingerprint);
      body.set("csrf_token", deps.csrfToken ? deps.csrfToken() : "");
      return fetch(url, {
        method: "POST",
        credentials: "same-origin",
        headers: csrfHeaders({
          "Content-Type": "application/x-www-form-urlencoded"
        }),
        body: body.toString()
      }).then(function(res) {
        if (!res.ok) {
          var error = new Error("preview " + res.status);
          error.status = res.status;
          error.documentFingerprint = documentFingerprint;
          throw error;
        }
        return res.text();
      });
    }
  };
  return host;
}
export {
  createEditorHost
};
