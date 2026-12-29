import { wbText, wbFormat } from '../editor/i18n.js';
import { confirmPagePublish } from './performance.js';
import type {
  BlockSummary,
  BusinessPreset,
  ComponentNode,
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
  BuildReq,
  PublishReq,
} from "../ui/application-json.generated.d.ts";
function isRecord(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === "object" && !Array.isArray(value);
}

async function readEnvelope(
  res: Response,
  fallbackMessage: string,
  parseErrorMessage = fallbackMessage,
) {
  const reader = window.WBUI.writeBase;
  if (!reader) throw new Error(fallbackMessage);
  const body = await reader.readJSON(res).catch(() => {
    throw new Error(parseErrorMessage);
  });
  if (!res.ok || body.code !== 200) throw new Error(body.message || fallbackMessage);
  return body;
}

function isStringRecord(value: unknown, keys: string[]): value is Record<string, unknown> {
  if (!isRecord(value)) return false;
  return keys.every(function (k) {
    return typeof value[k] === "string";
  });
}

/** 冲突重放用的文档基线：按节点保存浅属性与 children 顺序快照（深拷贝，不与后续编辑共享引用）。 */
type ConflictBaseCapture = Map<string, { shallow: Record<string, unknown>; children: string[] }>;

function cloneJSONValue<T>(value: T): T {
  if (value === null || typeof value !== "object") return value;
  if (Array.isArray(value)) return value.map((item) => cloneJSONValue(item)) as unknown as T;
  var out: Record<string, unknown> = {};
  Object.keys(value as Record<string, unknown>).forEach(function (key) {
    out[key] = cloneJSONValue((value as Record<string, unknown>)[key]);
  });
  return out as T;
}

function captureConflictBase(doc: EditorDocument): ConflictBaseCapture {
  var captured: ConflictBaseCapture = new Map();
  function walk(list: Array<Record<string, unknown>> | null | undefined): void {
    (list || []).forEach(function (node) {
      if (!node || typeof node !== "object" || typeof node["id"] !== "string") return;
      var shallow: Record<string, unknown> = {};
      Object.keys(node).forEach(function (key) {
        if (key !== "children") shallow[key] = cloneJSONValue(node[key]);
      });
      var children = Array.isArray(node["children"])
        ? (node["children"] as Array<Record<string, unknown>>).map((c) => String(c && c["id"] || "")).filter(Boolean)
        : [];
      captured.set(String(node["id"]), { shallow: shallow, children: children });
      walk(node["children"] as Array<Record<string, unknown>> | undefined);
    });
  }
  walk((doc as unknown as { root?: Array<Record<string, unknown>> }).root);
  return captured;
}

function shallowConflictNode(node: Record<string, unknown>): Record<string, unknown> {
  var out: Record<string, unknown> = {};
  Object.keys(node).forEach(function (key) {
    if (key !== "children") out[key] = cloneJSONValue(node[key]);
  });
  return out;
}

function sameJSON(a: unknown, b: unknown): boolean {
  return JSON.stringify(a) === JSON.stringify(b);
}

/** 把本地相对加载基线的节点浅属性/子节点顺序变更重放到最新服务器文档上（只覆盖本地真正改过的节点）。 */
function replayConflictChanges(
  latest: EditorDocument,
  local: EditorDocument,
  base: ConflictBaseCapture | null,
): EditorDocument {
  var next = cloneJSONValue(latest) as EditorDocument;
  if (!base) return next;
  function index(doc: EditorDocument): Map<string, Record<string, unknown>> {
    var map = new Map<string, Record<string, unknown>>();
    function walk(list: Array<Record<string, unknown>> | null | undefined): void {
      (list || []).forEach(function (node) {
        if (!node || typeof node !== "object" || typeof node["id"] !== "string") return;
        map.set(String(node["id"]), node);
        walk(node["children"] as Array<Record<string, unknown>> | undefined);
      });
    }
    walk((doc as unknown as { root?: Array<Record<string, unknown>> }).root);
    return map;
  }
  var localIndex = index(local);
  var latestIndex = index(next);
  localIndex.forEach(function (node, id) {
    var before = base.get(id);
    var shallow = shallowConflictNode(node);
    var children = Array.isArray(node["children"])
      ? (node["children"] as Array<Record<string, unknown>>).map((c) => String(c && c["id"] || "")).filter(Boolean)
      : [];
    var shallowChanged = !before || !sameJSON(before.shallow, shallow);
    var childrenChanged = !before || !sameJSON(before.children, children);
    if (!shallowChanged && !childrenChanged) return;
    var target = latestIndex.get(id);
    if (!target) return;
    var targetNode: Record<string, unknown> = target;
    if (shallowChanged) {
      Object.keys(targetNode).forEach(function (key) { if (key !== "children") delete targetNode[key]; });
      Object.keys(shallow).forEach(function (key) { targetNode[key] = cloneJSONValue(shallow[key]); });
    }
    if (childrenChanged && Array.isArray(node["children"])) {
      var childNodes = (node["children"] as Array<Record<string, unknown>>)
        .map((child) => {
          var cid = child && typeof child["id"] === "string" ? String(child["id"]) : "";
          var baseChild = base.get(cid);
          var cur = latestIndex.get(cid);
          if (!baseChild && cur) return cur;
          if (cur && baseChild && sameJSON(baseChild.shallow, shallowConflictNode(child)) && sameJSON(baseChild.children,
            Array.isArray(child["children"])
              ? (child["children"] as Array<Record<string, unknown>>).map((c) => String(c && c["id"] || "")).filter(Boolean)
              : [])) return cur;
          return cur || cloneJSONValue(child);
        })
        .filter(Boolean) as Array<Record<string, unknown>>;
      targetNode["children"] = childNodes;
    }
  });
  return next;
}

/** 冲突事实：对方（服务器）当前草稿版本与更新时间。 */
interface ConflictPeer {
  version: number;
  updatedAt: string;
  document: EditorDocument | null;
}

function formatConflictTime(raw: unknown): string {
  if (typeof raw === "number" && isFinite(raw) && raw > 0) {
    try { return new Date(raw).toLocaleString(); } catch (_e) { /* fall back */ }
  }
  if (typeof raw === "string" && raw.trim()) {
    var asNumber = Number(raw);
    if (isFinite(asNumber) && asNumber > 100000000000) {
      try { return new Date(asNumber).toLocaleString(); } catch (_e2) { /* fall through */ }
    }
    return raw;
  }
  return wbText('wbUnknown', '未知');
}

/** 冲突恢复对话框：显示对方版本号与修改时间，提供「重放我的修改」与「另存副本」。 */
function showConflictDialog(
  peer: ConflictPeer,
  onReplay: () => void,
  onSaveCopy: () => void,
  onCancel: () => void,
  onReload?: () => void,
): void {
  var dlg = document.createElement("dialog");
  dlg.className = "wb-conflict-dialog";
  dlg.setAttribute("aria-label", wbText('wbConflict', '版本冲突'));
  var title = document.createElement("h2");
  title.style.margin = "0 0 8px";
  title.textContent = wbText('wbDraftClash', '草稿版本冲突');
  var statusPara = document.createElement("p");
  statusPara.style.margin = "0 0 8px";
  statusPara.textContent = wbFormat(wbText('wbPeerVersion', '草稿已被其他编辑器更新：对方版本 v{version}，修改时间 {time}。'), { version: peer.version, time: formatConflictTime(peer.updatedAt) });
  var hintPara = document.createElement("p");
  hintPara.style.margin = "0 0 16px";
  hintPara.textContent = wbText('wbClashHint', '可以将当前修改重放到最新版本后保存，或把当前文档另存为本地副本（不覆盖服务器版本）。');
  dlg.appendChild(title);
  dlg.appendChild(statusPara);
  dlg.appendChild(hintPara);
  var actions = document.createElement("div");
  actions.style.cssText = "display:flex;flex-wrap:wrap;gap:8px;justify-content:flex-end";
  var cancelBtn = document.createElement("button");
  cancelBtn.type = "button"; cancelBtn.className = "wb-btn wb-btn-secondary"; cancelBtn.textContent = wbText('uiActCancel', '取消');
  var copyBtn = document.createElement("button");
  copyBtn.type = "button"; copyBtn.className = "wb-btn wb-btn-secondary"; copyBtn.textContent = wbText('wbSaveCopy', '另存副本');
  var replayBtn = document.createElement("button");
  replayBtn.type = "button"; replayBtn.textContent = wbText('wbReplayEdits', '基于最新版本重放我的修改');
  replayBtn.className = "wb-btn wb-btn-primary";
  actions.appendChild(cancelBtn);
  if (onReload) {
    var reloadBtn = document.createElement("button");
    reloadBtn.type = "button"; reloadBtn.className = "wb-btn wb-btn-secondary"; reloadBtn.textContent = wbText('wbLoadLatest', '加载服务器最新版本');
    reloadBtn.addEventListener("click", function () { finish(); onReload(); });
    actions.appendChild(reloadBtn);
  }
  actions.appendChild(copyBtn);
  actions.appendChild(replayBtn);
  dlg.appendChild(actions);
  document.body.appendChild(dlg);
  function finish(): void {
    if (dlg.open && typeof dlg.close === "function") dlg.close();
    if (dlg.parentNode) dlg.parentNode.removeChild(dlg);
  }
  function cancel(): void { finish(); onCancel(); }
  cancelBtn.addEventListener("click", cancel);
  copyBtn.addEventListener("click", function () { finish(); onSaveCopy(); });
  replayBtn.addEventListener("click", function () { finish(); onReplay(); });
  dlg.addEventListener("cancel", function (e) { e.preventDefault(); cancel(); });
  if (typeof dlg.showModal === "function") dlg.showModal(); else cancel();
}

function instanceConflictKey(data: unknown): unknown {
  if (!data || typeof data !== "object" || Array.isArray(data) ||
      !Object.prototype.hasOwnProperty.call(data, "errorKey")) return;
  return (data as Record<string, unknown>)["errorKey"];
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

// 节点片段端点仅提供集合，不包含站点语言、结算国家、当前实体或引用块。
// 这些子树由画布从完整预览提取局部补丁，避免先发必然失败的片段请求。
function needsPagePreview(node: ComponentNode): boolean {
  switch (node.type) {
    case "core.userForms":
    case "core.cartIcon":
    case "core.checkoutForm":
    case "core.languages":
    case "core.globalref":
    case "core.entityExtraSlot":
    case "core.addToCart":
    case "core.productSelector":
      return true;
    case "core.productGallery":
      if (node.props?.dataMode === "current") return true;
      break;
  }
  return !!node.children?.some(needsPagePreview);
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
  if (!hasSelector) missing.push(wbText('wbVariantPick', '规格选择器'));
  if (!hasAddToCart) missing.push(wbText('wbAddToCart', '加入购物车'));
  return missing;
}

// editor-app/host.js — 应用宿主适配器：端点、权限、业务面板与保存/发布宿主操作。
// 纯工厂，无模块副作用：应用在启动时把依赖显式传入，Node 测试可直接求值。
export function createEditorHost(deps: EditorHostDeps): EditorHost {
  var meta: EditorMeta = deps.meta || { pageId: "", version: 0 };
  var request = deps.request;
  var csrfHeaders = deps.csrfHeaders;

  // 属性接口返回全部页签。仅切换页签可复用最近一次成功片段，主动刷新总会重新取数。
  let inspector: {body: string; html: string} | undefined;
  const pendingPanels = new Map<string, { body: string; result: Promise<string> }>();
  function readPanel(path: string, fields: URLSearchParams, error: string, reason?: 'tab') {
    const body = fields.toString();
    const pending = pendingPanels.get(path);
    if (pending?.body === body) return pending.result;
    if (path === "/workbench/inspector") {
      if (reason === "tab" && inspector?.body === body) return Promise.resolve(inspector.html);
      inspector = undefined;
    }
    const result = fetch(path, {
      method: "POST", credentials: "same-origin", redirect: "error",
      headers: csrfHeaders({ "Content-Type": "application/x-www-form-urlencoded", Accept: "text/html" }),
      body,
    }).then(response => {
      if (!response.ok || response.headers.get("X-UI-Action") !== null || !/^text\/html(?:;|$)/i.test(response.headers.get("Content-Type") || "")) throw new Error(error);
      return response.text();
    }).then(html => {
      if (path === "/workbench/inspector" && pendingPanels.get(path)?.result === result) inspector = {body, html};
      return html;
    }).finally(() => {
      if (pendingPanels.get(path)?.result === result) pendingPanels.delete(path);
    });
    pendingPanels.set(path, { body, result });
    return result;
  }

  async function searchOptions(path: string, payload: object, error: string) {
    const response = await fetch(path, {
      method: "POST", credentials: "same-origin", redirect: "error",
      headers: csrfHeaders({ "Content-Type": "application/json", Accept: "application/json" }),
      body: JSON.stringify(payload),
    });
    return readEnvelope(response, error);
  }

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
          other.setNotice(wbText('wbOtherTab', '检测到另一个标签页正在编辑同一文档，请注意避免相互覆盖。'));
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

  // 读取对方最新草稿：页面与实例各有详情 JSON 端点，只用于冲突展示与重放基线。
  function fetchConflictPeer(): Promise<ConflictPeer> {
    var targetType = (meta.target && meta.target.type) || meta.saveBase || "page";
    var url: string;
    if (targetType === "instance") {
      const path = "/api/presentation/get";
      type Endpoint = WPBrowserEndpoints[`GET ${typeof path}`];
      var instQuery = new URLSearchParams({
        id: meta.pageId,
        projectId: meta.projectId || "",
      } satisfies Endpoint["input"]);
      url = path + "?" + instQuery.toString();
    } else {
      const path = "/api/page/detail";
      type Endpoint = WPBrowserEndpoints[`GET ${typeof path}`];
      var pageQuery = new URLSearchParams({
        id: meta.pageId,
        projectId: meta.projectId || "",
      } satisfies Endpoint["input"]);
      url = path + "?" + pageQuery.toString();
    }
    return fetch(url, { credentials: "same-origin", redirect: "error", headers: { Accept: "application/json" } })
      .then(function (res) {
        return readEnvelope(res, wbText('wbLoadFailed', '加载失败'), wbText('wbBadResp', '服务返回了无法识别的结果，请重试。'));
      })
      .then(function (envelope) {
        var data = isRecord(envelope.data) ? envelope.data : {};
        var rawDoc = targetType === "instance" ? data["document"] : data["draftDocument"];
        var doc = rawDoc && typeof rawDoc === "object" ? rawDoc as EditorDocument : null;
        var ver = data["draftVersion"];
        return {
          version: typeof ver === "number" && isFinite(ver) ? ver : 0,
          updatedAt: typeof data["updatedAt"] === "string" ? data["updatedAt"] : "",
          document: doc,
        };
      })
      .catch(function () { return { version: 0, updatedAt: "", document: null }; });
  }

  // 另存副本：把当前文档写入 localStorage 副本键并触发 JSON 文件下载，不触碰服务器版本。
  function saveLocalCopy(wb: EditorInstance): void {
    var raw = JSON.stringify(wb.doc, null, 2);
    try {
      localStorage.setItem(backupKey + ":copy:" + Date.now(), JSON.stringify({ doc: wb.doc, version: wb.draftVersion, savedAt: Date.now() }));
    } catch (_e) { /* 配额不足时仍继续下载 */ }
    backupDraft(raw);
    if (typeof URL !== "undefined" && typeof URL.createObjectURL === "function" && typeof document !== "undefined") {
      var blob = new Blob([raw], { type: "application/json" });
      var href = URL.createObjectURL(blob);
      var link = document.createElement("a");
      link.href = href;
      link.download = "draft-copy-" + (meta.pageId || "document") + "-v" + wb.draftVersion + ".json";
      document.body.appendChild(link);
      link.click();
      link.remove();
      setTimeout(function () { URL.revokeObjectURL(href); }, 1000);
    }
  }

  // 打开编辑器时的初始文档基线（冲突重放以它为本地改动起点）。
  var baseDoc = deps.currentDoc ? deps.currentDoc() : null;
  var baseCapture = baseDoc ? captureConflictBase(baseDoc) : null;

  // 最近一次保存返回的规范化文档摘要：构建/发布时随请求回传，校验发布的是刚保存的草稿。
  var savedDocumentDigest = "";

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
      redirect: "error",
      headers: csrfHeaders({ "Content-Type": "application/json" }),
      body: JSON.stringify(body),
    }).then(function (response) {
      return response.text().then(function () {
        if (!response.ok) {
          var error = new Error(
            wbFormat(wbText('wbSaveHTTP', '保存失败（HTTP {code}）'), { code: response.status }),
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
      const path = "/api/block/clone";
      type Clone = WPBrowserEndpoints[`POST ${typeof path}`];
      return request(path, {
        id: block.id,
      } satisfies Clone["input"]).then(function (data: Record<string, unknown>) {
        var doc: NonNullable<Clone["data"]>["document"] = data?.document;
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
          label: wbText('wbKindHeader', '页眉'),
          id:
            struct.headerTemplateId ||
            (typeof themeStruct.headerTemplateId === "string"
              ? themeStruct.headerTemplateId
              : ""),
        },
        {
          label: wbText('wbKindFooter', '页脚'),
          id:
            struct.footerTemplateId ||
            (typeof themeStruct.footerTemplateId === "string"
              ? themeStruct.footerTemplateId
              : ""),
        },
        {
          label: wbText('wbAnnouncement', '公告条'),
          id:
            (struct.slotTemplates && struct.slotTemplates.announcement) ||
            (typeof themeSlots.announcement === "string"
              ? themeSlots.announcement
              : ""),
        },
        {
          label: wbText('wbSitePopup', '全站弹窗'),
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
          name: wbFormat(wbText('wbTplName', '{slot}模板 {id}…'), { slot: s.label, id: shown.slice(0, 8) }),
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
        header: wbText('wbKindHeader', '页眉'),
        footer: wbText('wbKindFooter', '页脚'),
        announcement: wbText('wbAnnouncement', '公告条'),
        popup: wbText('wbSitePopup', '全站弹窗'),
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
        editLabel: isTemplate ? wbText('wbStructureTpl', '结构模板') : wbText('wbSys020', '全局块'),
      };
    },
    fetchInspector: function (wb: EditorInstance, node: { id: string }, reason?: 'tab') {
      var body = new URLSearchParams();
      body.set("nodeId", node.id);
      body.set("document", JSON.stringify(wb.doc));
      body.set("tab", "");
      body.set("device", wb.device);
      if (meta.projectId) body.set("projectId", meta.projectId);
      if (meta.lang) body.set("lang", meta.lang);
      if (meta.entityType) body.set("entityType", meta.entityType);
      if (meta.entityId) body.set("entityId", meta.entityId);
      return readPanel("/workbench/inspector", body, wbText('wbPanelFailed', '面板请求失败'), reason);
    },
    fetchOutline: function (wb: EditorInstance) {
      var body = new URLSearchParams();
      body.set("document", JSON.stringify(wb.doc));
      body.set("selectedId", wb.selectedId || "");
      body.set("filter", wb.filter || "");
      return readPanel("/workbench/outline", body, "outline");
    },
    createNavigation: function (
      _wb: EditorInstance,
      item: { title: string; path: string; kind: string },
    ) {
      if (!meta.projectId)
        return Promise.reject(
          new Error(wbText('wbSys194', '当前文档没有站点工程上下文，无法新建菜单项。')),
        );
      const path = "/workbench/navigation/create";
      type Endpoint = WPBrowserEndpoints[`POST ${typeof path}`];
      const body = new URLSearchParams({
        projectId: meta.projectId,
        title: item.title,
        path: item.path,
        kind: item.kind,
      } satisfies Endpoint["input"]);
      return fetch(path, {
        method: "POST",
        credentials: "same-origin",
        redirect: "error",
        headers: csrfHeaders({
          "Content-Type": "application/x-www-form-urlencoded",
        }),
        body: body.toString(),
      })
        .then(function (r: Response) {
          return readEnvelope(r, wbText('wbSys196', '新建失败，请稍后重试。'));
        })
        .then(function (j) {
          var d = j["data"];
          if (!isStringRecord(d, ["id", "title", "path", "kind", "label"]))
            throw new Error(wbText('wbSys196', '新建失败，请稍后重试。'));
          return {
            id: String(d["id"]),
            title: String(d["title"]),
            path: String(d["path"]),
            kind: String(d["kind"]),
            label: String(d["label"]),
          } satisfies Endpoint["data"];
        });
    },
    // 文章选择器：搜标题 / 按 id 回填标题。端点归应用，编辑器只认事实。
    searchArticles: function (
      query: ArticleSearchQuery,
    ): Promise<ArticleOption[]> {
      const path = "/workbench/article-search";
      type Endpoint = WPBrowserEndpoints[`POST ${typeof path}`];
      var payload = {
        projectId: meta.projectId || "",
        q: query.q || "",
        limit: query.limit || 0,
        ids: query.ids || [],
      } satisfies Endpoint["input"];
      return searchOptions(path, payload, wbText('wbArticleFind', '文章搜索失败，请稍后重试。'))
        .then(function (j) {
          type Item = NonNullable<Endpoint["data"]>[number];
          var raw = j["data"];
          if (raw === null) return [];
          if (!Array.isArray(raw))
            throw new Error(wbText('wbArticleData', '文章搜索返回格式异常，请稍后重试。'));
          var items: ArticleOption[] = [];
          for (var i = 0; i < raw.length; i++) {
            var row: unknown = raw[i];
            if (!isStringRecord(row, ["id", "title", "slug"]))
              throw new Error(wbText('wbArticleData', '文章搜索返回格式异常，请稍后重试。'));
            var ts = row["updatedAt"];
            if (ts !== null && typeof ts !== "number")
              throw new Error(wbText('wbArticleData', '文章搜索返回格式异常，请稍后重试。'));
            var typed: Item = {
              id: String(row["id"]),
              title: String(row["title"]),
              slug: String(row["slug"]),
              updatedAt: typeof ts === "number" ? ts : null,
            };
            items.push({
              id: typed.id,
              title: typed.title,
              slug: typed.slug,
              updatedAt: typed.updatedAt === null ? 0 : typed.updatedAt,
            });
          }
          return items;
        });
    },
    searchProducts: function (
      query: ProductSearchQuery,
    ): Promise<ProductOption[]> {
      const path = "/workbench/product-search";
      type Endpoint = WPBrowserEndpoints[`POST ${typeof path}`];
      var payload = {
        projectId: query.projectId || meta.projectId || "",
        q: query.q || "",
        limit: query.limit || 20,
        ids: query.ids || [],
      } satisfies Endpoint["input"];
      return searchOptions(path, payload, wbText('wbProductFind', '商品搜索失败，请稍后重试。'))
        .then(function (j) {
          type Item = NonNullable<Endpoint["data"]>[number];
          var raw = j["data"];
          if (raw === null) return [];
          if (!Array.isArray(raw))
            throw new Error(wbText('wbProductData', '商品搜索返回格式异常，请稍后重试。'));
          var items: ProductOption[] = [];
          for (var i = 0; i < raw.length; i++) {
            var row: unknown = raw[i];
            if (!isStringRecord(row, ["id", "name", "sku", "slug", "defaultImage"]))
              throw new Error(wbText('wbProductData', '商品搜索返回格式异常，请稍后重试。'));
            var typed: Item = {
              id: String(row["id"]),
              name: String(row["name"]),
              sku: String(row["sku"]),
              slug: String(row["slug"]),
              defaultImage: String(row["defaultImage"]),
            };
            items.push(typed);
          }
          return items;
        });
    },
    uploadURL: "/api/media/upload",
    collections: function (): Promise<unknown[]> {
      const path = "/api/content/collections";
      type Endpoint = WPBrowserEndpoints[`GET ${typeof path}`];
      return fetch(path, {
        credentials: "same-origin",
        redirect: "error",
        headers: { Accept: "application/json" },
      })
        .then(function (r: Response) {
          return readEnvelope(r, wbText('wbCollection', '内容集合读取失败，请稍后重试。'));
        })
        .then(function (j) {
          type Schema = NonNullable<Endpoint["data"]["collections"]>[number];
          type Choice = Pick<Schema, "Source" | "Label" | "Fields">;
          const data = j.data;
          const rows: unknown = isRecord(data) ? data.collections : undefined;
          if (rows === null) return [];
          function valid(row: unknown): row is Choice {
            return isRecord(row) && typeof row.Source === "string" && typeof row.Label === "string" &&
              (row.Fields === null || Array.isArray(row.Fields) && row.Fields.every(field => typeof field === "string"));
          }
          if (!Array.isArray(rows) || !rows.every(valid))
            throw new Error(wbText('wbCollection', '内容集合读取失败，请稍后重试。'));
          return rows;
        });
    },
    loadActionTargets: function (_wb: EditorInstance, lang: string) {
      const pagePath = "/api/page/list";
      const presentationPath = "/api/presentation/list";
      type Pages = WPBrowserEndpoints[`GET ${typeof pagePath}`];
      type Presentations = WPBrowserEndpoints[`GET ${typeof presentationPath}`];
      const query = new URLSearchParams({
        projectId: meta.projectId || "",
        lang,
        actionTargetsOnly: "true",
      } satisfies Pages["input"] & Presentations["input"]);
      type Row = NonNullable<NonNullable<Pages["data"] | Presentations["data"]>[number]>;
      type Publication = Pick<NonNullable<Row["publications"]>[number], "lang" | "activePath" | "artifactId" | "artifactHash">;
      type Target = Pick<Row, "id" | "projectId"> & { publications?: Publication[] };
      function validPublication(value: unknown): value is Publication {
        return isRecord(value) && typeof value.lang === "string" && typeof value.activePath === "string" &&
          (value.artifactId === undefined || typeof value.artifactId === "string") &&
          (value.artifactHash === undefined || typeof value.artifactHash === "string");
      }
      function validTarget(value: unknown): value is Target {
        return isRecord(value) && typeof value.id === "string" && typeof value.projectId === "string" &&
          (value.publications === undefined || Array.isArray(value.publications) && value.publications.every(validPublication));
      }
      function read(path: typeof pagePath | typeof presentationPath): Promise<Target[]> {
        return fetch(path + "?" + query.toString(), {
          credentials: "same-origin",
          redirect: "error",
          headers: { Accept: "application/json" },
        }).then(function (response: Response) {
          return readEnvelope(
            response,
            wbText('wbTargetsFailed', '目标读取失败，请重试'),
          ).then(function (body) {
            var rows = body["data"];
            if (rows === null) return [];
            if (!Array.isArray(rows) || !rows.every(validTarget))
              throw new Error(wbText('wbTargetsFailed', '目标读取失败，请重试'));
            return rows;
          });
        });
      }
      return Promise.allSettled([
        read(pagePath),
        read(presentationPath),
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
      if (!url) throw new Error(wbText('wbNoSaveURL', '编辑器未提供保存端点'));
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
        if (!error || error.status !== 409) throw error;
        if (target && target.type === "instance") {
          var key = instanceConflictKey(error.data);
          if (key === "ErrWbDetachOK") {
            return new Promise<void>(function (resolve, reject) {
              var message = error.message || wbText('wbDetachAsk', '这次改动会让本商品转为独立文档，继续？');
              window.WBUI.confirm(message, resolve, {
                title: wbText('wbDetachTitle', '转为独立文档'), ok: wbText('wbKeepSaving', '继续保存'), cancel: wbText('uiActCancel', '取消'),
                onCancel: function () { reject(error); },
              });
            }).then(function () {
              return request(url, { ...body, confirmDetach: true });
            }).then(function (data) {
              clearBackup();
              return data;
            });
          }
          if (key !== "ErrDraftClash") throw error;
        }
        return new Promise<Record<string, unknown>>(function (resolve, reject) {
          var finishConflict = function (peer: ConflictPeer): void {
            showConflictDialog(
              peer,
              function () {
                // 基于最新版本重放我的修改：把本地相对基线的节点变更合并到最新文档后重存。
                var replay = peer.document
                  ? Promise.resolve(peer)
                  : fetchConflictPeer();
                replay.then(function (latest) {
                  if (!latest.document) { reject(error); return; }
                  var merged = baseCapture
                    ? replayConflictChanges(latest.document, wb.doc, baseCapture)
                    : latest.document;
                  wb.doc = merged;
                  wb.draftVersion = latest.version || wb.draftVersion;
                  wb.saveState = "dirty";
                  wb.renderTree();
                  if (typeof wb.flushCanvas === "function") wb.flushCanvas();
                  if (typeof wb.syncInspector === "function") wb.syncInspector();
                  wb.renderUI();
                  var replayBody = saveBody(wb, JSON.stringify(wb.doc));
                  request(url, replayBody).then(function (data) {
                    clearBackup();
                    resolve(data);
                  }, reject);
                }, function () { reject(error); });
              },
              function () {
                saveLocalCopy(wb);
                const message = wbText('wbCopySaved', '已另存副本到本地，未覆盖服务器版本。');
                reject(Object.assign(new Error(message), { userMessage: message }));
              },
              function () { reject(error); },
              function () { window.location.reload(); },
            );
          };
          fetchConflictPeer().then(finishConflict, function () {
            finishConflict({ version: 0, updatedAt: "", document: null });
          });
        });
      });
    },
    afterSave: function (wb: EditorInstance, savedDocument: string) {
      if (
        wb._exitPending ||
        !meta.target ||
        meta.target.type !== "block" ||
        savedDocument !== JSON.stringify(wb.doc)
      )
        return;
      var href = safeReturnURL();
      if (href) window.location.assign(href);
    },
    onSaved: function (wb: EditorInstance, data: Record<string, unknown>) {
      if (data && typeof data["documentDigest"] === "string" && data["documentDigest"]) {
        savedDocumentDigest = String(data["documentDigest"]);
      }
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
              ? wbText('wbModeFollowTpl', '跟随模板中（模板更新会同步到这里）')
              : wbText('wbModeDocument', '独立文档（只影响这个商品）');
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
            wbFormat(wbText('wbMissingShop', '已保存，但当前商品独立文档缺少{items}，访客可能无法选规格或加入购物车。'), { items: missing.join(' / ') }),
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
              documentDigest: savedDocumentDigest,
            } satisfies Pick<BuildReq, "id"> &
              Partial<Pick<BuildReq, "expectedVersion" | "documentDigest">>)
              .then(function () {
                return request("/api/page/publish", {
                  id: meta.pageId,
                  documentDigest: savedDocumentDigest,
                } satisfies Pick<PublishReq, "id"> &
                  Partial<Pick<PublishReq, "documentDigest">>);
              })
              .then(function () {
                wb.feedback?.clear('publish');
                wb.setNotice(
                  wb.saveState === "dirty"
                    ? wbText('wbVersionLive', '已发布保存时的版本；后续修改尚未保存。')
                    : wbText('wbPublished', '页面已发布'),
                );
                return true;
              })
              .catch(function (error) {
                if (wb.saveState !== "dirty") wb.saveState = "error";
                wb.feedback?.fail('publish', wb.feedback.requestReason(error, wbText('wbPublishFail', '发布失败，请重试。')));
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
    confirmPublish: function (wb: EditorInstance, run: () => Promise<boolean>) {
      if (meta.saveBase === "block" || meta.saveBase === "template")
        return wb.saveDraft();
      void confirmPagePublish(wb, run).catch(function (error) {
        wb.feedback?.fail('publish', wb.feedback.requestReason(error, wbText('wbPublishFail', '发布失败，请重试。')));
      });
    },
    submitPreview: function (wb: EditorInstance, frame: HTMLIFrameElement | null) {
      var form = document.getElementById(
        "wb-preview-form",
      ) as HTMLFormElement | null;
      if (!form) {
        form = document.createElement("form");
        form.id = "wb-preview-form";
        form.method = "POST";
        form.style.display = "none";
        [
          "id",
          "expectedVersion",
          "editor",
          "draftDocument",
          "csrf_token",
          "projectId",
          "instance",
          "entityType",
          "entityId",
          "lang",
        ].forEach(function (name: string) {
          var el = document.createElement("input");
          el.type = "hidden";
          el.name = name;
          form!.appendChild(el);
        });
        document.body.appendChild(form);
      }
      var f = form as HTMLFormElement;
      // 同一表单用于画布和新标签。每次提交重设目标与桥接模式，防止下次画布刷新打开新标签。
      f.target = frame ? frame.name || "wb-canvas" : "_blank";
      f.rel = frame ? "" : "noopener";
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
        if (meta.saveBase === "block" && meta.entityType && meta.entityId) {
          field("entityType").value = meta.entityType;
          field("entityId").value = meta.entityId;
        }
      }
      field("editor").value = frame ? "1" : "0";
      field("projectId").value = meta.projectId || "";
      field("lang").value = meta.lang || "";
      field("draftDocument").value = JSON.stringify(wb.doc);
      field("csrf_token").value = deps.csrfToken ? deps.csrfToken() : "";
      f.submit();
    },
    fetchNodePreview: function (wb: EditorInstance, nodeId: string): Promise<{ html: string; css: string }> {
      var node = wb.findNode(nodeId);
      if (!node) return Promise.reject(new Error(wbText('wbNodeAbsent', '找不到待刷新节点')));
      if (needsPagePreview(node)) return Promise.resolve({ html: "", css: "" });
      const path = "/workbench/preview/node";
      type Endpoint = WPBrowserEndpoints[`POST ${typeof path}`];
      var payload = {
        node: node,
        projectId: meta.projectId || "",
        currentPath: meta.draftPath || "",
        lang: meta.lang || "",
      } satisfies Endpoint["input"];
      return fetch(path, {
        method: "POST",
        credentials: "same-origin",
        redirect: "error",
        headers: csrfHeaders({ "Content-Type": "application/json" }),
        body: JSON.stringify(payload),
      }).then(function (res) {
        return readEnvelope(
          res,
          wbText('wbNodeCompile', '节点片段编译失败'),
          wbText('wbNodeParse', '节点预览返回无法解析'),
        ).then(function (result) {
          var data = result["data"];
          if (!isStringRecord(data, ["html", "css"])) {
            throw new Error(wbText('wbNodeCompile', '节点片段编译失败'));
          }
          var typed: NonNullable<Endpoint["data"]> = {
            html: String(data["html"]),
            css: String(data["css"]),
          };
          return { html: typed.html, css: typed.css };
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
        if (meta.saveBase === "block" && meta.entityType && meta.entityId) {
          body.set("entityType", meta.entityType);
          body.set("entityId", meta.entityId);
        }
      }
      if (meta.lang) body.set("lang", meta.lang);
      body.set("editor", "1");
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
