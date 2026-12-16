import type {
  BlockSummary,
  BusinessPreset,
  EditorDocument,
  EditorMeta,
} from "../../../../../pkg/builder/editor/src/js/editor/contracts.ts";
import type { TargetSaveBody } from "../../../../../pkg/builder/editor/src/js/editor/contracts.generated.d.ts";
import type { EditorInstance } from "../../../../../pkg/builder/editor/src/js/editor/instance.ts";
import type {
  ArticleOption,
  ArticleSearchQuery,
  EditorHost,
  ProductOption,
  ProductSearchQuery,
} from "../../../../../pkg/builder/editor/src/js/editor/core.ts";
import type {
  CloneReq,
  BuildReq,
  PublishReq,
} from "../ui/application-json.generated.d.ts";
import type {
  ArticleSearchItem,
  CloneResp,
  CollectionSchemasResp,
  InstanceResp,
  NavigationCreateResp,
  PageResp,
} from "../ui/browser-contracts.generated.d.ts";

/** 冲突恢复对话框：重新加载服务器版本，或本地备份后强制覆盖。 */
function showConflictDialog(onReload: () => void, onOverwrite: () => void): void {
  var dlg = document.createElement("dialog");
  dlg.className = "wb-conflict-dialog";
  dlg.setAttribute("aria-label", "版本冲突");
  dlg.innerHTML = '<h2 style="margin:0 0 8px">草稿版本冲突</h2>' +
    '<p style="margin:0 0 16px">草稿已被其他编辑器更新。可重新加载最新服务器版本，或先另存本地备份再覆盖服务器版本。</p>';
  var actions = document.createElement("div");
  actions.style.cssText = "display:flex;gap:8px;justify-content:flex-end";
  var reloadBtn = document.createElement("button");
  reloadBtn.type = "button"; reloadBtn.textContent = "重新加载最新服务器版本";
  var overwriteBtn = document.createElement("button");
  overwriteBtn.type = "button"; overwriteBtn.textContent = "另存本地备份后覆盖";
  overwriteBtn.className = "btn-danger";
  var cancelBtn = document.createElement("button");
  cancelBtn.type = "button"; cancelBtn.textContent = "取消";
  actions.appendChild(cancelBtn); actions.appendChild(reloadBtn); actions.appendChild(overwriteBtn);
  dlg.appendChild(actions);
  document.body.appendChild(dlg);
  function finish(fn?: () => void): void {
    dlg.close();
    if (dlg.parentNode) dlg.parentNode.removeChild(dlg);
    if (fn) fn();
  }
  cancelBtn.addEventListener("click", function () { finish(); });
  reloadBtn.addEventListener("click", function () { finish(onReload); });
  overwriteBtn.addEventListener("click", function () { finish(onOverwrite); });
  dlg.addEventListener("cancel", function (e) { e.preventDefault(); finish(); });
  if (typeof dlg.showModal === "function") dlg.showModal(); else finish(onReload);
}

function isConflictError(error: { status?: number; message?: string } | null | undefined): boolean {
  return !!error && error.status === 409;
}

/** 宿主依赖：应用在启动时显式传入，工具不猜。 */
export interface EditorHostDeps {
  meta?: EditorMeta;
  request: (url: string, body: unknown) => Promise<Record<string, unknown>>;
  csrfHeaders: (extra?: Record<string, string>) => Record<string, string>;
  normalizeMedia?: (value: unknown) => string;
  openBusinessPreset: (wb: EditorInstance, preset: BusinessPreset) => void;
  csrfToken?: () => string;
  currentDoc?: () => EditorDocument | null;
}

/** 保存请求体的键值对：键名由后端的 saveBody 描述决定，值是任意 JSON。 */
type SaveBody = Record<string, unknown>;

interface TreeNodeLike {
  type?: string;
  children?: Array<TreeNodeLike | null> | null;
  slots?: Record<string, TreeNodeLike | null> | null;
}

function missingProductCommerceWidgets(doc: EditorDocument): string[] {
  var hasAddToCart = false;
  var hasSelector = false;
  function walk(node: TreeNodeLike | null | undefined): void {
    if (!node || typeof node !== "object") return;
    if (node.type === "core.addToCart") hasAddToCart = true;
    if (node.type === "core.productSelector") hasSelector = true;
    if (Array.isArray(node.children)) {
      for (var i = 0; i < node.children.length; i++) walk(node.children[i]);
    }
    if (node.slots && typeof node.slots === "object") {
      Object.keys(node.slots).forEach(function (k) {
        walk(node.slots![k]);
      });
    }
  }
  var root = (doc as unknown as { root?: Array<TreeNodeLike | null> | null })
    .root;
  if (Array.isArray(root)) {
    for (var i = 0; i < root.length; i++) walk(root[i]);
  }
  var missing: string[] = [];
  if (!hasSelector) missing.push("规格选择器");
  if (!hasAddToCart) missing.push("加入购物车");
  return missing;
}

// editor-app/host.js — 应用宿主适配器：端点、权限、业务面板与保存/发布宿主操作。
// 纯工厂，无模块副作用：应用在启动时把依赖显式传入，Node 测试可直接求值。
export function createEditorHost(deps: EditorHostDeps): EditorHost {
  var meta: EditorMeta = deps.meta || { pageId: "", version: 0 };
  var request = deps.request;
  var csrfHeaders = deps.csrfHeaders;
  var normalizeMedia =
    deps.normalizeMedia ||
    function (v: unknown) {
      return String(v == null ? "" : v);
    };
  var openBusinessPreset = deps.openBusinessPreset;

  // 保存/发布串行队列：同一编辑页的 publish 不与进行中的保存并发写。
  var publishQueue: Promise<unknown> = Promise.resolve();

  // 同页多标签提醒：localStorage 备份键按 targetType:entityId:lang 隔离。
  var backupKey = [
    "wb:draft",
    (meta.target && meta.target.type) || meta.saveBase || "page",
    meta.entityId || meta.pageId || "new",
    meta.lang || "default",
  ].join(":");
  var tabChannel: BroadcastChannel | null = null;
  try {
    if (typeof BroadcastChannel !== "undefined") {
      tabChannel = new BroadcastChannel("wb-editor:" + backupKey);
      tabChannel.onmessage = function (event: MessageEvent) {
        if (event.data !== "open" || !tabChannel) return;
        var other = (window as unknown as { __wb?: { setNotice?: (text: string) => void } }).__wb;
        if (other && typeof other.setNotice === "function") {
          other.setNotice("检测到另一个标签页正在编辑同一文档，请注意避免相互覆盖。");
        }
      };
      tabChannel.postMessage("open");
      var unrefable = tabChannel as unknown as { unref?: () => void };
      if (typeof unrefable.unref === "function") unrefable.unref();
    }
  } catch (_e) {
    tabChannel = null;
  }

  function backupDraft(savedDocument: string): void {
    try { localStorage.setItem(backupKey, savedDocument); } catch (_e) { /* 配额不足时忽略 */ }
  }
  function clearBackup(): void {
    try { localStorage.removeItem(backupKey); } catch (_e) { /* ignore */ }
  }

  function requestPreviewURL(
    path: string,
    state: string | null | undefined,
  ): string {
    var url = new URL(path, window.location.href);
    if (state && state !== "default")
      url.searchParams.set("previewState", state);
    else url.searchParams.delete("previewState");
    return url.pathname + url.search;
  }

  // saveBody 按后端声明的字段映射组装请求体。
  //
  // 键名**只**来自 meta.target.saveBody（真源是 Go 的 TargetSaveBody），
  // 这里不猜任何字段：改映射就改那一份，两侧同步由契约类型约束。
  function saveBody(wb: EditorInstance, savedDocument: string): SaveBody {
    var spec: Partial<TargetSaveBody> = meta.target?.saveBody || {};
    var body: SaveBody = {};
    body[spec.idKey || "id"] = meta.pageId;
    body[spec.documentKey || "draftDocument"] = JSON.parse(savedDocument);
    if (spec.versionKey || !meta.target)
      body[spec.versionKey || "expectedVersion"] = wb.draftVersion;
    if (spec.pathKey && meta.draftPath !== undefined)
      body[spec.pathKey] = meta.draftPath;
    if (!meta.target) body.draftPath = meta.draftPath;
    var fields: Record<string, unknown> = meta;
    Object.entries(spec.extras || {}).forEach(function ([key, from]) {
      var value = fields[from];
      if (value !== undefined) body[key] = value;
    });
    return body;
  }

  // saveBlock 区块保存：该端点按**页面协议**返回 HTML 保存回执（不是 JSON），
  // 用同一个 CSRF 头与 JSON 请求体发起，按状态码判定成功。JSON 版本号只存在于
  // 页面 / 内容模板 / 实例三种宿主；区块没有可回填的版本，保存后由 afterSave 跳回列表。
  function saveBlock(
    url: string,
    body: SaveBody,
  ): Promise<Record<string, unknown>> {
    return fetch(url, {
      method: "POST",
      credentials: "same-origin",
      headers: csrfHeaders({ "Content-Type": "application/json" }),
      body: JSON.stringify(body),
    }).then(function (response) {
      return response.text().then(function () {
        if (!response.ok) {
          var error = new Error(
            "保存失败（HTTP " + response.status + "）",
          ) as Error & { status?: number };
          error.status = response.status;
          throw error;
        }
        return {};
      });
    });
  }

  function safeReturnURL(): string {
    var path = String(meta.returnUrl || "").trim();
    if (
      !path ||
      path.length > 512 ||
      path[0] !== "/" ||
      path.indexOf("//") !== -1 ||
      /[\\\x00-\x1f\x7f]/.test(path)
    )
      return "";
    var target = new URL(path, window.location.href);
    return target.origin === window.location.origin ? target.href : "";
  }

  function previewRequestURL(
    path: string,
    state: string | null | undefined,
  ): string {
    return requestPreviewURL(path, state);
  }

  var host = {
    csrfHeaders: csrfHeaders,
    normalizeAssetURL: normalizeMedia,
    blocks: function () {
      return meta.blocks || [];
    },
    presets: function () {
      return meta.businessPresets || [];
    },
    openBusinessPreset: function (wb: EditorInstance, preset: BusinessPreset) {
      return openBusinessPreset(wb, preset);
    },
    cloneBlock: function (block: BlockSummary) {
      return request("/api/block/clone", {
        id: block.id,
      } satisfies CloneReq).then(function (data: Record<string, unknown>) {
        var doc: CloneResp["document"] = data?.document;
        return doc &&
          typeof doc === "object" &&
          "root" in doc &&
          Array.isArray(doc.root)
          ? doc.root
          : [];
      });
    },
    structureSlots: function (): Array<{
      label: string;
      id: string;
      name: string;
    }> {
      var struct = deps.currentDoc?.()?.settings.structure || {};
      var theme = meta.themeSettings;
      var themeStruct =
        theme && typeof theme === "object"
          ? (theme as Record<string, unknown>)
          : {};
      var themeSlots =
        themeStruct.slotTemplates &&
        typeof themeStruct.slotTemplates === "object"
          ? (themeStruct.slotTemplates as Record<string, unknown>)
          : {};
      var slots = [
        {
          label: "页眉",
          id:
            struct.headerTemplateId ||
            (typeof themeStruct.headerTemplateId === "string"
              ? themeStruct.headerTemplateId
              : ""),
        },
        {
          label: "页脚",
          id:
            struct.footerTemplateId ||
            (typeof themeStruct.footerTemplateId === "string"
              ? themeStruct.footerTemplateId
              : ""),
        },
        {
          label: "公告条",
          id:
            (struct.slotTemplates && struct.slotTemplates.announcement) ||
            (typeof themeSlots.announcement === "string"
              ? themeSlots.announcement
              : ""),
        },
        {
          label: "全站弹窗",
          id:
            (struct.slotTemplates && struct.slotTemplates.popup) ||
            (typeof themeSlots.popup === "string" ? themeSlots.popup : ""),
        },
      ];
      var out: Array<{ label: string; id: string; name: string }> = [];
      slots.forEach(function (s) {
        if (!s.id) return;
        var shown = String(s.id);
        out.push({
          label: s.label,
          id: shown,
          name: s.label + "模板 " + shown.slice(0, 8) + "…",
        });
      });
      return out;
    },
    openBlockEditor: function (id: string) {
      var qs = "template=" + encodeURIComponent(id);
      if (meta.projectId) {
        qs += "&projectId=" + encodeURIComponent(meta.projectId);
      }
      window.open("/workbench?" + qs, "_blank");
    },
    slotFacts: function (
      _wb: EditorInstance,
      slot: {
        slot: string;
        ref: string;
        refKind?: string;
        degradable?: boolean;
      },
    ) {
      var labels: Record<string, string> = {
        header: "页眉",
        footer: "页脚",
        announcement: "公告条",
        popup: "全站弹窗",
      };
      var label = labels[slot.slot] || slot.slot;
      var refName = "";
      (meta.blocks || []).forEach(function (b: BlockSummary) {
        if (b.id === slot.ref) refName = b.name;
      });
      var isTemplate = slot.refKind === "template";
      var refID = isTemplate
        ? slot.ref.replace(/^__structure_template__/, "")
        : slot.ref;
      return {
        label: label,
        ref: slot.ref,
        refName: refName,
        degradable: !!slot.degradable,
        editURL:
          (isTemplate ? "/workbench?template=" : "/workbench?block=") +
          encodeURIComponent(refID) +
          "&returnUrl=" +
          encodeURIComponent(location.pathname + location.search),
        editLabel: isTemplate ? "结构模板" : "全局块",
      };
    },
    fetchInspector: function (wb: EditorInstance, node: { id: string }) {
      var body = new URLSearchParams();
      body.set("nodeId", node.id);
      body.set("document", JSON.stringify(wb.doc));
      body.set("tab", "");
      body.set("device", wb.device);
      if (meta.projectId) body.set("projectId", meta.projectId);
      if (meta.lang) body.set("lang", meta.lang);
      if (meta.entityType) body.set("entityType", meta.entityType);
      if (meta.entityId) body.set("entityId", meta.entityId);
      return fetch("/workbench/inspector", {
        method: "POST",
        credentials: "same-origin",
        headers: csrfHeaders({
          "Content-Type": "application/x-www-form-urlencoded",
        }),
        body: body.toString(),
      }).then(function (r: Response) {
        if (!r.ok) throw new Error("面板请求失败");
        return r.text();
      });
    },
    fetchOutline: function (wb: EditorInstance) {
      var body = new URLSearchParams();
      body.set("document", JSON.stringify(wb.doc));
      body.set("selectedId", wb.selectedId || "");
      body.set("filter", wb.filter || "");
      return fetch("/workbench/outline", {
        method: "POST",
        credentials: "same-origin",
        headers: csrfHeaders({
          "Content-Type": "application/x-www-form-urlencoded",
        }),
        body: body.toString(),
      }).then(function (r: Response) {
        if (!r.ok) throw new Error("outline");
        return r.text();
      });
    },
    createNavigation: function (
      _wb: EditorInstance,
      item: { title: string; path: string; kind: string },
    ) {
      if (!meta.projectId)
        return Promise.reject(
          new Error("当前文档没有站点工程上下文，无法新建菜单项。"),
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
          "Content-Type": "application/x-www-form-urlencoded",
        }),
        body: body.toString(),
      })
        .then(function (r: Response) {
          return r.json();
        })
        .then(function (j: WPHTTP<NavigationCreateResp> | null) {
          if (!j || (j.code && j.code >= 400) || !j.data)
            throw new Error((j && j.message) || "新建失败，请稍后重试。");
          return j.data;
        });
    },
    // 文章选择器：搜标题 / 按 id 回填标题。端点归应用，编辑器只认事实。
    searchArticles: function (
      query: ArticleSearchQuery,
    ): Promise<ArticleOption[]> {
      return fetch("/workbench/article-search", {
        method: "POST",
        credentials: "same-origin",
        headers: csrfHeaders({ "Content-Type": "application/json" }),
        body: JSON.stringify({
          q: query.q || "",
          limit: query.limit || 0,
          ids: query.ids || [],
        }),
      })
        .then(function (r: Response) {
          return r.json();
        })
        .then(function (j: WPHTTP<ArticleSearchItem[]> | null) {
          if (!j || (j.code && j.code >= 400))
            throw new Error((j && j.message) || "文章搜索失败，请稍后重试。");
          return (j.data || []).map(function (
            item: ArticleSearchItem,
          ): ArticleOption {
            return {
              id: item.id,
              title: item.title,
              slug: item.slug,
              updatedAt: Number(item.updatedAt || 0),
            };
          });
        });
    },
    searchProducts: function (
      query: ProductSearchQuery,
    ): Promise<ProductOption[]> {
      return fetch("/workbench/product-search", {
        method: "POST",
        credentials: "same-origin",
        headers: csrfHeaders({ "Content-Type": "application/json" }),
        body: JSON.stringify({
          projectId: query.projectId || meta.projectId || "",
          q: query.q || "",
          limit: query.limit || 20,
          ids: query.ids || [],
        }),
      })
        .then(function (r: Response) {
          return r.json();
        })
        .then(function (j: WPHTTP<ProductOption[]> | null) {
          if (!j || (j.code && j.code >= 400))
            throw new Error((j && j.message) || "商品搜索失败，请稍后重试。");
          return (j.data || []).map(function (item: ProductOption): ProductOption {
            return {
              id: item.id,
              name: item.name,
              slug: item.slug,
              defaultImage: item.defaultImage || "",
            };
          });
        });
    },
    uploadURL: "/api/media/upload",
    collections: function (): Promise<unknown[]> {
      return fetch("/api/content/collections", {
        credentials: "same-origin",
        headers: { Accept: "application/json" },
      })
        .then(function (r: Response) {
          return r.json();
        })
        .then(function (j: WPHTTP<CollectionSchemasResp> | null) {
          return (j && j.data && j.data.collections) || [];
        });
    },
    loadActionTargets: function (_wb: EditorInstance, lang: string) {
      var query = new URLSearchParams({
        projectId: meta.projectId || "",
        lang: lang,
        actionTargetsOnly: "true",
      });
      type Target = PageResp | InstanceResp;
      function read(path: string): Promise<Target[]> {
        return fetch(path + "?" + query.toString(), {
          credentials: "same-origin",
          redirect: "error",
          headers: { Accept: "application/json" },
        }).then(function (response: Response) {
          return response.json().then(function (body: WPHTTP<Target[]> | null) {
            if (!response.ok || !body || (body.code !== 0 && body.code !== 200))
              throw new Error((body && body.message) || "目标读取失败，请重试");
            return body.data || [];
          });
        });
      }
      return Promise.allSettled([
        read("/api/page/list"),
        read("/api/presentation/list"),
      ]).then(function (results) {
        var failures = results.filter(function (r) {
          return r.status === "rejected";
        });
        if (failures.length === results.length)
          throw (failures[0] as PromiseRejectedResult).reason;
        var data = results.map(function (r) {
          return r.status === "fulfilled" ? r.value : [];
        });
        function published(rows: Target[], kind: string) {
          return (rows || []).flatMap(function (row) {
            if (!row || row.projectId !== meta.projectId) return [];
            var publication = (row.publications || []).find(function (pub) {
              return (
                pub.lang === lang &&
                pub.artifactId &&
                pub.artifactHash &&
                pub.activePath
              );
            });
            return publication
              ? [{ kind: kind, id: row.id, label: publication.activePath }]
              : [];
          });
        }
        return {
          targets: published(data[0], "page").concat(
            published(data[1], "presentation"),
          ),
          failures: failures.length,
        };
      });
    },
    save: function (wb: EditorInstance, savedDocument: string) {
      var target = meta.target;
      var url: string = (target && target.save && target.save.path) || "";
      if (!url) throw new Error("编辑器未提供保存端点");
      var body = saveBody(wb, savedDocument);
      if (target && target.type === "block") {
        return saveBlock(url, body);
      }
      backupDraft(savedDocument);
      return request(url, body).then(function (data) {
        clearBackup();
        return data;
      }).catch(function (error: {
        status?: number;
        message?: string;
        data?: unknown;
      }): Promise<Record<string, unknown>> {
        if (
          isConflictError(error) &&
          target &&
          target.type === "instance" &&
          !String(error.message || "").includes("版本") &&
          !String(JSON.stringify(error.data || "")).includes("ErrDraftClash")
        ) {
          return new Promise<Record<string, unknown>>(function (resolve, reject) {
            var message = error.message || "这次改动会让本商品转为独立文档，继续？";
            var accept = function () {
              body["confirmDetach"] = true;
              request(url, body).then(function (data) { clearBackup(); resolve(data); }, reject);
            };
            var ui = (window as unknown as { WBUI?: { confirm?: (msg: string, ok: () => void, opts?: Record<string, string>) => void } }).WBUI;
            if (ui && typeof ui.confirm === "function") {
              ui.confirm(message, accept, { title: "转为独立文档", ok: "继续保存", cancel: "取消" });
              return;
            }
            if (typeof window.confirm === "function" && window.confirm(message)) accept();
            else reject(error);
          });
        }
        if (!isConflictError(error)) throw error;
        return new Promise<Record<string, unknown>>(function (resolve, reject) {
          showConflictDialog(
            function () { window.location.reload(); },
            function () {
              backupDraft(savedDocument);
              var overwriteBody: SaveBody = Object.assign({}, body);
              delete overwriteBody["expectedVersion"];
              overwriteBody["expectedVersion"] = 0;
              request(url, overwriteBody).then(function (data) {
                clearBackup();
                resolve(data);
              }, reject);
            },
          );
        });
      });
    },
    afterSave: function (wb: EditorInstance, savedDocument: string) {
      if (
        !meta.target ||
        meta.target.type !== "block" ||
        savedDocument !== JSON.stringify(wb.doc)
      )
        return;
      var href = safeReturnURL();
      if (href) window.location.assign(href);
    },
    onSaved: function (wb: EditorInstance, data: Record<string, unknown>) {
      if (
        data &&
        data["renderMode"] &&
        data["renderMode"] !== meta.renderMode
      ) {
        meta.renderMode = String(data["renderMode"]);
        var badge = document.getElementById("wb-instance-mode");
        if (badge) {
          badge.textContent =
            meta.renderMode === "template"
              ? "跟随模板中（模板更新会同步到这里）"
              : "独立文档（只影响这个商品）";
        }
      }
      if (
        meta.target &&
        meta.target.type === "instance" &&
        meta.entityType === "product" &&
        wb &&
        wb.doc &&
        typeof wb.setNotice === "function"
      ) {
        var missing = missingProductCommerceWidgets(wb.doc);
        if (missing.length > 0) {
          wb.setNotice(
            "已保存，但当前商品独立文档缺少" +
              missing.join("、") +
              "，访客可能无法选规格或加入购物车。",
          );
        }
      }
    },
    publish: function (wb: EditorInstance): Promise<boolean> {
      var run = function (): Promise<boolean> {
        var savedDocument = JSON.stringify(wb.doc);
        wb.busy = true;
        wb.notice = "";
        wb.renderUI();
        var savePromise: Promise<boolean>;
        if (typeof (wb as unknown as { saveDraft?: () => Promise<boolean> }).saveDraft === "function") {
          savePromise = wb.saveDraft();
        } else {
          savePromise = wb.persistDraft(savedDocument).then(function (data) {
            wb.afterSave(data, savedDocument);
            return true;
          });
        }
        return savePromise
          .then(function (saved) {
            if (!saved) return false;
            return request("/api/page/build", {
              id: meta.pageId,
              expectedVersion: wb.draftVersion,
            } satisfies Pick<BuildReq, "id"> &
              Partial<Pick<BuildReq, "expectedVersion">>)
              .then(function () {
                return request("/api/page/publish", {
                  id: meta.pageId,
                } satisfies Pick<PublishReq, "id">);
              })
              .then(function () {
                wb.setNotice(
                  wb.saveState === "dirty"
                    ? "已发布保存时的版本；后续修改尚未保存。"
                    : "页面已发布",
                );
                return true;
              })
              .catch(function (error) {
                wb.saveState = "error";
                wb.setNotice(error.message || "发布失败，请重试。");
                return false;
              })
              .finally(function () {
                wb.busy = false;
                wb.renderUI();
              });
          });
      };
      var next = publishQueue.then(run, run);
      publishQueue = next.catch(function () {});
      return next;
    },
    confirmPublish: function (wb: EditorInstance, run: () => void) {
      if (meta.saveBase === "block" || meta.saveBase === "template")
        return wb.saveDraft();
      window.WBUI.confirm("将保存当前草稿并构建发布，确认？", run, {
        title: "发布页面",
        ok: "保存并发布",
      });
    },
    submitPreview: function (wb: EditorInstance, frame: HTMLIFrameElement) {
      var form = document.getElementById(
        "wb-preview-form",
      ) as HTMLFormElement | null;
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
          "entityId",
          "lang",
        ].forEach(function (name: string) {
          var el = document.createElement("input");
          el.name = name;
          form!.appendChild(el);
        });
        document.body.appendChild(form);
      }
      var f = form as HTMLFormElement;
      var field = function (name: string): HTMLInputElement {
        return f.elements.namedItem(name) as HTMLInputElement;
      };
      if (meta.saveBase === "template" || meta.saveBase === "instance") {
        f.action = requestPreviewURL(
          "/workbench/template/preview",
          wb.previewState,
        );
        field("id").value = meta.saveBase === "instance" ? "" : meta.pageId;
        field("instance").value =
          meta.saveBase === "instance" ? meta.pageId : "";
        field("entityType").value = meta.entityType || "";
        field("entityId").value = meta.entityId || "";
      } else {
        f.action = requestPreviewURL(
          meta.saveBase === "block"
            ? "/workbench/block/preview"
            : "/workbench/preview",
          wb.previewState,
        );
        field("id").value = meta.pageId;
        field("expectedVersion").value = String(wb.draftVersion);
      }
      field("projectId").value = meta.projectId || "";
      field("lang").value = meta.lang || "";
      field("draftDocument").value = JSON.stringify(wb.doc);
      field("csrf_token").value = deps.csrfToken ? deps.csrfToken() : "";
      f.submit();
    },
    fetchNodePreview: function (wb: EditorInstance, nodeId: string): Promise<{ html: string; css: string }> {
      var node = wb.findNode(nodeId);
      if (!node) return Promise.reject(new Error("找不到待刷新节点"));
      return fetch("/workbench/preview/node", {
        method: "POST",
        credentials: "same-origin",
        headers: csrfHeaders({ "Content-Type": "application/json" }),
        body: JSON.stringify({
          node: node,
          projectId: meta.projectId || "",
          currentPath: meta.draftPath || "",
          lang: meta.lang || "",
        }),
      }).then(function (res) {
        return res.json().catch(function (): never { throw new Error("节点预览返回无法解析"); }).then(function (result: { code?: number; message?: string; data?: { html?: string; css?: string } } | null) {
          if (!res.ok || !result || (result.code ?? 0) >= 400 || !result.data) {
            throw new Error((result && result.message) || "节点片段编译失败");
          }
          return { html: String(result.data.html || ""), css: String(result.data.css || "") };
        });
      });
    },
    fetchPreview: function (wb: EditorInstance) {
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
          meta.saveBase === "block"
            ? "/workbench/block/preview"
            : "/workbench/preview",
          wb.previewState,
        );
        body.set("id", meta.pageId);
        body.set("expectedVersion", String(wb.draftVersion));
        body.set("projectId", meta.projectId || "");
      }
      if (meta.lang) body.set("lang", meta.lang);
      var documentFingerprint = JSON.stringify(wb.doc);
      body.set("draftDocument", documentFingerprint);
      body.set("csrf_token", deps.csrfToken ? deps.csrfToken() : "");
      return fetch(url, {
        method: "POST",
        credentials: "same-origin",
        headers: csrfHeaders({
          "Content-Type": "application/x-www-form-urlencoded",
        }),
        body: body.toString(),
      }).then(function (res) {
        if (!res.ok) {
          var error = new Error("preview " + res.status) as Error & {
            status: number;
            documentFingerprint: string;
          };
          error.status = res.status;
          error.documentFingerprint = documentFingerprint;
          throw error;
        }
        return res.text();
      });
    },
  };
  return host;
}
