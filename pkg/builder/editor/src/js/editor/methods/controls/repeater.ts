import { inlinePanelControls, removeInlinePanel } from "./nav-panel.js";
import type { NavItem } from "../../nav-panels.ts";
import { commitGeometryEdit } from "../../geometry-inspector.js";
// editor/methods/controls/repeater.js — 各组件 repeater 手写面板（从 methods/inspector.js 提取）。

import { alignMutation, buildDefaultChild, clone } from "../../core.js";
import { alignedRepeatersOf } from "../../catalog.js";
import type { AlignAction, AlignMutation } from "../../catalog.ts";
import { commit, get, set, heading, showFieldError, clearFieldError } from "./base.js";
import type { ControlContext } from "./base.ts";
import { iconPopupPicker, richTextField } from "./text.js";
import { wbText, wbFormat } from "../../i18n.js";

/** list 组件的条目。 */
interface ListItem {
  icon?: string;
  text?: string;
  link?: string;
}

/** faq 组件的条目。 */
interface FaqItem {
  question?: string;
  answer?: string;
  open?: boolean;
}

/** social_buttons 组件的条目。 */
interface SocialItem {
  platform?: string;
  url?: string;
}

// 从最新节点复制后再修改，快照才能保留修改前的值，也不会覆盖富文本刚提交的答案。
function updateItems<T extends object>(
  ctx: ControlContext,
  change: (items: T[]) => void,
): void {
  var items = clone((get(ctx, "props.items") || []) as T[]);
  change(items);
  commit(ctx, "props.items", items);
}

// list 列表面板：样式 + 项 repeater。
export function listPanel(ctx: ControlContext): void {
  heading(ctx, wbText("wbWid051", "列表项"));
  // 列表样式（图标/序号/圆点）已由 schema 驱动（ct tag）渲染。
  var items = (get(ctx, "props.items") || []) as ListItem[];
  items.forEach(function (item, idx) {
    var row = document.createElement("div");
    row.className = "wb-repeater-row";
    var mid = document.createElement("div");
    mid.className = "wb-repeater-mid";
    if (get(ctx, "props.style") === "icon") {
      // 弹层图标选择：点击图标按钮弹出 SVG 网格，点选回填。
      var ipo = iconPopupPicker(
        ctx,
        wbText("wbWid052", "图标"),
        item.icon || "check",
        function (v) {
          updateItems<ListItem>(ctx, function (next) {
            next[idx].icon = v;
          });
          ipo.refresh(v);
        },
        { allowEmpty: true },
      );
      var ipoWrap = document.createElement("div");
      ipoWrap.className = "wb-icon-pop-wrap";
      ipoWrap.appendChild(ipo.btn);
      ipoWrap.appendChild(ipo.pop);
      mid.appendChild(ipoWrap);
    }
    var text = document.createElement("input");
    text.className = 'form-input form-input--sm';
    text.type = "text";
    text.placeholder = wbText("wbWid053", "列表项文本");
    text.value = item.text || "";
    text.addEventListener("change", function () {
      updateItems<ListItem>(ctx, function (next) {
        next[idx].text = text.value;
      });
    });
    mid.appendChild(text);
    var link = document.createElement("input");
    link.className = 'form-input form-input--sm';
    link.type = "text";
    link.placeholder = wbText("wbWid054", "链接（可选）");
    link.value = item.link || "";
    link.addEventListener("change", function () {
      updateItems<ListItem>(ctx, function (next) {
        next[idx].link = link.value;
      });
    });
    mid.appendChild(link);
    var del = document.createElement("button");
    del.type = "button";
    del.className = "wb-icon-btn";
    del.textContent = "✕";
    del.addEventListener("click", function () {
      updateItems<ListItem>(ctx, function (next) {
        next.splice(idx, 1);
      });
      ctx.self.syncInspector();
    });
    row.appendChild(mid);
    row.appendChild(del);
    ctx.panel.appendChild(row);
  });
  var add = document.createElement("button");
  add.type = "button";
  add.className = "wb-btn wb-btn-secondary wb-btn-sm wb-repeater-add";
  add.textContent = wbText("wbWid055", "+ 添加列表项");
  add.addEventListener("click", function () {
    updateItems<ListItem>(ctx, function (next) {
      next.push({ icon: "check", text: wbText("wbWid056", "新列表项"), link: "" });
    });
    ctx.self.syncInspector();
  });
  ctx.panel.appendChild(add);
}

// faq 常见问题面板：问题 / 答案（富文本）/ 默认展开。
// Items 为数组字段且无 ct tag（schema 反射不递归数组），故答案与展开态在此手写。
export function faqPanel(ctx: ControlContext): void {
  heading(ctx, wbText("wbWid057", "常见问题"));
  var items = (get(ctx, "props.items") || []) as FaqItem[];
  items.forEach(function (it, idx) {
    var row = document.createElement("div");
    row.className = "wb-repeater-row";
    var mid = document.createElement("div");
    mid.className = "wb-repeater-mid";
    var q = document.createElement("input");
    q.className = 'form-input form-input--sm';
    q.type = "text";
    q.placeholder = wbFormat(wbText("wbWid058", "问题{num}"), { num: idx + 1 });
    q.value = it.question || "";
    q.addEventListener("change", function () {
      updateItems<FaqItem>(ctx, function (next) {
        next[idx].question = q.value;
      });
    });
    mid.appendChild(q);
    var openLabel = document.createElement("label");
    openLabel.className = "wb-check-field";
    var openCk = document.createElement("input");
    openCk.type = "checkbox";
    openCk.checked = !!it.open;
    openCk.addEventListener("change", function () {
      updateItems<FaqItem>(ctx, function (next) {
        next[idx].open = openCk.checked;
      });
    });
    openLabel.appendChild(openCk);
    openLabel.appendChild(document.createTextNode(wbText("wbWid059", "默认展开")));
    mid.appendChild(openLabel);
    row.appendChild(mid);
    var del = document.createElement("button");
    del.type = "button";
    del.className = "wb-icon-btn";
    del.textContent = "✕";
    del.addEventListener("click", function () {
      updateItems<FaqItem>(ctx, function (next) {
        next.splice(idx, 1);
      });
      ctx.self.syncInspector();
    });
    row.appendChild(del);
    ctx.panel.appendChild(row);
    // 答案：富文本（Trix），另起一块（编辑器需要横向空间，不塞进 repeater 行）。
    var prev = ctx.panel;
    var ansBox = document.createElement("div");
    ansBox.className = "wb-faq-answer-field";
    ctx.panel.appendChild(ansBox);
    ctx.panel = ansBox;
    try {
      richTextField(ctx, wbFormat(wbText("wbWid060", "答案{num}"), { num: idx + 1 }), "props.items." + idx + ".answer");
    } finally {
      ctx.panel = prev;
    }
  });
  var add = document.createElement("button");
  add.type = "button";
  add.className = "wb-btn wb-btn-secondary wb-btn-sm wb-repeater-add";
  add.textContent = wbText("wbWid061", "+ 添加常见问题");
  add.addEventListener("click", function () {
    updateItems<FaqItem>(ctx, function (next) {
      next.push({ question: wbText("wbWid062", "新问题"), answer: wbText("wbWid063", "点击填写回答内容。"), open: false });
    });
    ctx.self.syncInspector();
  });
  ctx.panel.appendChild(add);
}

// social_buttons 面板：平台 repeater。
export function socialPanel(ctx: ControlContext): void {
  var items = (get(ctx, "props.items") || []) as SocialItem[];
  var platforms = [
    "facebook",
    "x",
    "instagram",
    "youtube",
    "tiktok",
    "linkedin",
    "github",
    "discord",
    "telegram",
    "whatsapp",
    "wechat",
    "weibo",
    "xiaohongshu",
    "email",
    "line",
    "pinterest",
    "dribbble",
    "behance",
    "reddit",
    "medium",
    "threads",
    "bluesky",
    "slack",
    "spotify",
    "twitch",
    "snapchat",
    "vimeo",
    "mastodon",
    "tumblr",
  ];
  var labels: Record<string, string> = {
    facebook: "Facebook",
    x: "X (Twitter)",
    instagram: "Instagram",
    youtube: "YouTube",
    tiktok: "TikTok",
    linkedin: "LinkedIn",
    github: "GitHub",
    discord: "Discord",
    telegram: "Telegram",
    whatsapp: "WhatsApp",
    wechat: wbText("wbWid064", "微信 (WeChat)"),
    weibo: wbText("wbWid065", "微博 (Weibo)"),
    xiaohongshu: wbText("wbWid066", "小红书"),
    email: wbText("wbWid067", "邮箱 (Email)"),
    line: "LINE",
    pinterest: "Pinterest",
    dribbble: "Dribbble",
    behance: "Behance",
    reddit: "Reddit",
    medium: "Medium",
    threads: "Threads",
    bluesky: "Bluesky",
    slack: "Slack",
    spotify: "Spotify",
    twitch: "Twitch",
    snapchat: "Snapchat",
    vimeo: "Vimeo",
    mastodon: "Mastodon",
    tumblr: "Tumblr",
  };
  items.forEach(function (item, idx) {
    var row = document.createElement("div");
    row.className = "wb-repeater-row";
    var mid = document.createElement("div");
    mid.className = "wb-repeater-mid";
    var platChoices = platforms.map(function (pl): [string, string] {
      return [pl, labels[pl]];
    });
    var sel = window.WBUI.select.create(
      platChoices,
      item.platform || "facebook",
      {
        key: "props.items." + idx + ".platform",
        label: wbText("wbWid068", "社交平台"),
        onChange: function (v) {
          updateItems<SocialItem>(ctx, function (next) {
            next[idx].platform = v;
          });
        },
      },
    ).root;
    var link = document.createElement("input");
    link.className = 'form-input form-input--sm';
    link.type = "text";
    link.placeholder = wbText("wbWid069", "链接地址");
    link.value = item.url || "";
    link.addEventListener("change", function () {
      updateItems<SocialItem>(ctx, function (next) {
        next[idx].url = link.value;
      });
    });
    mid.appendChild(sel);
    mid.appendChild(link);
    var del = document.createElement("button");
    del.type = "button";
    del.className = "wb-icon-btn";
    del.textContent = "✕";
    del.addEventListener("click", function () {
      updateItems<SocialItem>(ctx, function (next) {
        next.splice(idx, 1);
      });
      ctx.self.syncInspector();
    });
    row.appendChild(mid);
    row.appendChild(del);
    ctx.panel.appendChild(row);
  });
  var add = document.createElement("button");
  add.type = "button";
  add.className = "wb-btn wb-btn-secondary wb-btn-sm wb-repeater-add";
  add.textContent = wbText("wbWid070", "+ 添加平台");
  add.addEventListener("click", function () {
    updateItems<SocialItem>(ctx, function (next) {
      next.push({ platform: "facebook", url: "" });
    });
    ctx.self.syncInspector();
  });
  ctx.panel.appendChild(add);
}

// ---------------- tabs / accordion：标签数组 ↔ children 双向同步 ----------------
//
// 背景：tabs「标签数需与面板数一致」、accordion「标题数需与内容数一致」是 Go 侧硬校验
// （tabs.go:58 / accordion.go:60）。检查器过去只改 props 数组、不动 children，于是
// 「加一个标签」立刻把文档推入编译失败状态。此处把三种操作全部收敛到 palette.js 的
// alignMutation（无 DOM 纯函数，契约测试用 node 求值的是同一份实现）：
//   加标签    → 同步实例化一个默认面板（DEFAULT_CONTENT 模板，与组件库拖入同源）
//   删标签    → 同步删除同位置的面板
//   上移/下移 → 标签与面板一起换位（渲染顺序由 children 决定，必须同步）
//
// applyAligned 落地一次对齐结果。顺序关键：先 snapshot（记录改动前的整文档），
// 再同时写 props 与 children —— 一次撤销即可同时回退标签与面板，不会留下
// 「撤销后数量又不一致」的中间态。
export function applyAligned(
  ctx: ControlContext,
  next: AlignMutation | null | undefined,
): void {
  if (!next) return;
  void commitGeometryEdit(
    ctx.self,
    ctx.node,
    { ["props." + next.key]: next.list },
    function (node) {
      node.children = next.children;
    },
  );
}

// 服务端负责全部结构，客户端只绑定行为。预期骨架缺失或契约错位必须报错。
// morph 会保留根节点，使用覆盖式委托，重复增强不会累积旧闭包。
export function bindRepeaterPanel(ctx: ControlContext): boolean {
  var spec = alignedRepeatersOf()[ctx.node.type];
  if (!spec) return false;
  // 收窄后的值供下面的闭包共用（闭包会让可变量的收窄失效）。
  const repeatSpec = spec;
  var root = ctx.panel.querySelector<HTMLElement>("[data-wb-rep]");
  if (
    !root ||
    root.getAttribute("data-wb-rep") !== ctx.node.type ||
    root.getAttribute("data-wb-rep-field") !== repeatSpec.field
  ) {
    throw new Error("重复项面板契约不一致：" + ctx.node.type);
  }
  const panelRoot = root;
  var path = "props." + repeatSpec.alignKey;
  function entries(): Record<string, unknown>[] {
    var list = get(ctx, path);
    if (list == null) return [];
    if (!Array.isArray(list)) throw new Error("重复项属性必须是数组：" + path);
    return list as Record<string, unknown>[];
  }
  entries();
  function mutate(action: AlignAction) {
    var current = ctx.self.findNode(ctx.node.id);
    if (!current) return;
    var next = alignMutation(
      current.type,
      entries(),
      current.children || [],
      action,
      ctx.self.makeIdAllocator(),
    );
    if (!next) throw new Error("重复项操作无效：" + action.op);
    applyAligned(ctx, next);
  }
  // 批量导入：把粘贴的 JSON（对象数组 / 字符串数组 / 每行一个文本）归一成条目对象数组。
  // 结构化组件（tabs/accordion）的内容与 children 必须等长，按目标条数补齐/裁剪面板；
  // 原子组件只改 props 数组。全部走 applyAligned 的 commitGeometryEdit，保证一次撤销回退。
  function importEntries(): void {
    var current = ctx.self.findNode(ctx.node.id);
    if (!current) return;
    var box = panelRoot.querySelector<HTMLTextAreaElement>("[data-wb-rep-batch]");
    var raw = box ? box.value.trim() : "";
    var parsed: unknown;
    if (!raw) {
      throw new Error(wbText("wbWid071", "请先粘贴 JSON 数组或每行一个文本"));
    }
    if (raw[0] === "[" || raw[0] === "{") {
      parsed = JSON.parse(raw);
      if (parsed && !Array.isArray(parsed)) parsed = [parsed];
    } else {
      parsed = raw.split(/\r?\n/).map(function (s) { return s.trim(); }).filter(Boolean);
    }
    if (!Array.isArray(parsed)) throw new Error(wbText("wbWid072", "批量导入需要 JSON 数组"));
    var field = repeatSpec.field;
    var list = (parsed as unknown[]).map(function (value) {
      var entry: Record<string, unknown> = {};
      if (value && typeof value === "object" && !Array.isArray(value)) {
        Object.assign(entry, value as Record<string, unknown>);
        if (!(field in entry)) entry[field] = "";
      } else {
        entry[field] = String(value == null ? "" : value);
      }
      return entry;
    });
    var plain = !!repeatSpec.plain;
    var kids = (current.children || []).slice();
    if (!plain) {
      var allocId = ctx.self.makeIdAllocator();
      while (kids.length < list.length) {
        var child = buildDefaultChild(current.type, kids.length, allocId);
        if (!child) break;
        kids.push(child);
      }
      if (kids.length > list.length) kids.length = list.length;
    }
    applyAligned(ctx, { key: repeatSpec.alignKey, list: list, children: kids });
    ctx.self.syncInspector();
  }
  function clearEntries(): void {
    var current = ctx.self.findNode(ctx.node.id);
    if (!current) return;
    // 清空即空数组：结构化组件的 children 一并清空，原子组件只清 props。
    applyAligned(ctx, {
      key: repeatSpec.alignKey,
      list: [],
      children: repeatSpec.plain ? (current.children || []).slice() : [],
    });
    ctx.self.syncInspector();
  }
  // 行内下拉控制同行的条件字段显隐（如「点击行为=打开链接」才显示链接输入）。
  // 服务端首屏已按当前值写了 hidden；这里在值变更后与重新绑定时保持同步。
  function refreshRowConds(row: HTMLElement) {
    var vals: Record<string, string> = {};
    row.querySelectorAll<HTMLSelectElement>("select[data-wb-rep-extra]").forEach(function (s) {
      vals[s.getAttribute("data-wb-rep-extra") || ""] = s.value;
    });
    row.querySelectorAll<HTMLElement>("[data-wb-rep-cond]").forEach(function (el) {
      var cond = el.getAttribute("data-wb-rep-cond") || "";
      var at = cond.indexOf("=");
      if (at <= 0) return;
      var key = cond.slice(0, at);
      var allowed = cond.slice(at + 1).split("|");
      el.toggleAttribute("hidden", allowed.indexOf(vals[key] || "") < 0);
    });
  }
  panelRoot.querySelectorAll<HTMLElement>(".wb-repeater-row").forEach(refreshRowConds);
  function setExtra(idx: number, key: string, value: unknown) {
    var list = entries();
    if (!Number.isInteger(idx) || idx < 0 || idx >= list.length) {
      throw new Error("重复项序号越界：" + idx);
    }
    // 先复制再交给 commit；原数组不能提前改，否则 snapshot 无法记录编辑前的值。
    var next = list.slice();
    next[idx] = Object.assign({}, list[idx]);
    next[idx][key] = value;
    commit(ctx, path, next);
  }
  // 行内图标按钮：借图标库浮层选图，定位锚在按钮自身。
  function pickIcon(btn: HTMLElement) {
    var idx = Number(btn.getAttribute("data-wb-rep-icon"));
    var key = btn.getAttribute("data-wb-rep-extra-key") || "";
    var wrap = btn.parentElement;
    var input = wrap
      ? wrap.querySelector<HTMLInputElement>("input[data-wb-rep-extra]")
      : null;
    var host = document.createElement("div");
    host.style.position = "fixed";
    host.style.left = "0";
    host.style.top = "0";
    document.body.appendChild(host);
    var picker = iconPopupPicker(
      ctx,
      wbText("wbWid074", "选择图标"),
      input ? input.value : "",
      function (v) {
        setExtra(idx, key, v);
        if (input) input.value = v;
        host.remove();
      },
      { allowEmpty: true },
    );
    var r = btn.getBoundingClientRect();
    picker.btn.style.position = "fixed";
    picker.btn.style.left = r.left + "px";
    picker.btn.style.top = r.bottom + "px";
    picker.btn.style.width = "0";
    picker.btn.style.height = "0";
    picker.btn.style.opacity = "0";
    host.appendChild(picker.btn);
    host.appendChild(picker.pop);
    // 等当前点击事件走完再打开：图标浮层一开就会在 document 上挂「点外部关闭」，
    // 而此刻正在冒泡的原始点击（行内图标按钮）会被它当成外部点击，开了立刻关。
    window.setTimeout(function () { picker.btn.click(); }, 0);
  }
  // 行内媒体按钮：走全局媒体库（唯一上传入口），也允许手填外链。
  function pickMedia(btn: HTMLElement) {
    var idx = Number(btn.getAttribute("data-wb-rep-media"));
    var key = btn.getAttribute("data-wb-rep-extra-key") || "";
    var wrap = btn.parentElement;
    var input = wrap
      ? wrap.querySelector<HTMLInputElement>("input[data-wb-rep-extra]")
      : null;
    if (!ctx.self.openMediaPicker) {
      throw new Error("宿主未提供媒体选择器");
    }
    ctx.self.openMediaPicker(function (url: string) {
      setExtra(idx, key, url);
      if (input) input.value = url;
    });
  }
  panelRoot.onclick = function (e) {
    var target = e.target instanceof Element ? e.target : null;
    var iconBtn = target ? target.closest<HTMLElement>("[data-wb-rep-icon]") : null;
    if (iconBtn && panelRoot.contains(iconBtn)) {
      pickIcon(iconBtn);
      return;
    }
    var mediaBtn = target ? target.closest<HTMLElement>("[data-wb-rep-media]") : null;
    if (mediaBtn && panelRoot.contains(mediaBtn)) {
      pickMedia(mediaBtn);
      return;
    }
    var btn = target ? target.closest<HTMLElement>("[data-wb-rep-op]") : null;
    if (!btn || !panelRoot.contains(btn)) return;
    var op = btn.getAttribute("data-wb-rep-op");
    var idx = Number(btn.getAttribute("data-wb-rep-index"));
    if (op === "add") {
      mutate({ op: "add" });
      return;
    }
    if (op === "remove") {
      mutate({ op: "remove", index: idx });
      return;
    }
    if (op === "move") {
      mutate({
        op: "move",
        index: idx,
        to: idx + Number(btn.getAttribute("data-wb-rep-to")),
      });
      return;
    }
    if (op === "import") {
      clearFieldError(ctx, "props." + repeatSpec.alignKey);
      try {
        importEntries();
      } catch (error) {
        showFieldError(ctx, "props." + repeatSpec.alignKey, (error as Error).message || wbText("wbWid073", "批量导入失败，请检查 JSON 格式"));
      }
      return;
    }
    if (op === "clear") {
      clearEntries();
      return;
    }
    throw new Error("未知重复项操作：" + op);
  };
  panelRoot.onchange = function (e) {
    var target = e.target;
    if (!(target instanceof HTMLElement)) return;
    // 事件目标只按控件成员读取：文本取 value、勾选取 checked。
    var t = target as HTMLElement & { value?: string; checked?: boolean };
    var inputIndex = t.getAttribute("data-wb-rep-input");
    var extra = t.getAttribute("data-wb-rep-extra");
    if (inputIndex === null && !extra) return;
    var extraSpec = null;
    if (extra) {
      extraSpec = (repeatSpec.extra || []).find(function (field) {
        return field.key === extra;
      }) || null;
      if (!extraSpec) throw new Error("未知重复项字段：" + extra);
    }
    var idx = Number(
      inputIndex !== null ? inputIndex : t.getAttribute("data-wb-rep-index"),
    );
    var list = entries();
    if (!Number.isInteger(idx) || idx < 0 || idx >= list.length) {
      throw new Error("重复项序号越界：" + idx);
    }
    if (inputIndex !== null) {
      setExtra(idx, repeatSpec.field, t.value);
      return;
    }
    // 布尔附加字段读 checked；number 读数值；其余（文本/链接/图标/媒体/下拉/颜色/时间）读 value。
    var isBool = !extraSpec || !extraSpec.kind || extraSpec.kind === "bool";
    var nextValue: unknown = isBool ? t.checked : t.value;
    if (extraSpec && extraSpec.kind === "number") {
      var num = Number(t.value);
      nextValue = Number.isFinite(num) ? num : 0;
    }
    setExtra(idx, extra || "", nextValue);
    if (extraSpec && extraSpec.kind === "select") {
      var rowEl = t.closest<HTMLElement>(".wb-repeater-row");
      if (rowEl) refreshRowConds(rowEl);
    }
  };
  // 行内取色器：原生 color 输入变化时同步到真正的提交载体（旁边的文本框），
  // 再由已有的 onchange 委托把值写进 props；不另开一条提交路径。
  panelRoot.oninput = function (e) {
    var target = e.target;
    if (!(target instanceof HTMLInputElement)) return;
    if (target.type !== "color") return;
    var text = target.parentElement
      ? target.parentElement.querySelector<HTMLInputElement>("input[data-wb-rep-extra]")
      : null;
    if (!text) return;
    text.value = target.value;
    text.dispatchEvent(new Event("change", { bubbles: true }));
  };
  return true;
}

/** treemenu 组件的树状条目（三层：顶层 → 子项 → 孙项）。 */
interface TreeItem {
  label?: string;
  url?: string;
  children?: TreeItem[];
}

// treemenu 面板：嵌套数组 schema 不展开，这里按层级渲染名称/链接与增删。
export function treemenuPanel(ctx: ControlContext): void {
  heading(ctx, wbText("wbWid075", "菜单项"));
  var MAX_TOP = 10;
  var MAX_CHILDREN = 8;
  function items(): TreeItem[] {
    var v = get(ctx, "props.items");
    return Array.isArray(v) ? (v as TreeItem[]) : [];
  }
  // 按索引路径定位：每次编辑都从当前值重新取，闭包不持有会过期的引用。
  function locate(root: TreeItem[], path: number[]): { list: TreeItem[]; index: number } | null {
    var list = root;
    for (var i = 0; i < path.length - 1; i++) {
      var node = list[path[i]];
      var next = node && node.children;
      if (!Array.isArray(next)) return null;
      list = next;
    }
    var idx = path[path.length - 1];
    if (!Number.isInteger(idx) || idx < 0 || idx >= list.length) return null;
    return { list: list, index: idx };
  }
  function mutate(change: (root: TreeItem[]) => void) {
    var next = clone(items());
    change(next);
    commit(ctx, "props.items", next);
  }
  function itemRow(item: TreeItem, path: number[], depth: number): HTMLElement {
    var row = document.createElement("div");
    row.className = "wb-repeater-row wb-tree-row";
    row.style.marginLeft = depth > 0 ? depth * 16 + "px" : "";
    var mid = document.createElement("div");
    mid.className = "wb-repeater-mid";
    var label = document.createElement("input");
    label.className = 'form-input form-input--sm';
    label.type = "text";
    label.placeholder = depth > 0 ? wbText("wbWid076", "子项名称") : wbText("wbWid077", "菜单名称");
    label.value = item.label || "";
    label.addEventListener("change", function () {
      mutate(function (root) {
        var loc = locate(root, path);
        if (loc) loc.list[loc.index] = Object.assign({}, loc.list[loc.index], { label: label.value });
      });
    });
    var url = document.createElement("input");
    url.className = 'form-input form-input--sm';
    url.type = "text";
    url.placeholder = wbText("wbWid078", "链接，如 /products");
    url.value = item.url || "";
    url.addEventListener("change", function () {
      mutate(function (root) {
        var loc = locate(root, path);
        if (loc) loc.list[loc.index] = Object.assign({}, loc.list[loc.index], { url: url.value });
      });
    });
    mid.appendChild(label);
    mid.appendChild(url);
    row.appendChild(mid);
    var acts = document.createElement("div");
    acts.className = "wb-repeater-acts";
    // 组件校验允许三层：顶层 / 子项 / 孙项；孙项（本面板 depth=2）不能再挂子项，
    // 否则面板放行、编译期报「树层级最多 3 层」。
    if (depth < 2) {
      var addChild = document.createElement("button");
      addChild.type = "button";
      addChild.className = "wb-btn wb-btn-sm wb-btn-secondary";
      addChild.textContent = wbText("wbWid079", "＋子项");
      addChild.title = wbText("wbWid080", "在本项下添加子项（最多三层）");
      addChild.disabled = (item.children || []).length >= MAX_CHILDREN;
      addChild.addEventListener("click", function () {
        mutate(function (root) {
          var loc = locate(root, path);
          if (!loc) return;
          var cur = loc.list[loc.index];
          var children = Array.isArray(cur.children) ? cur.children.slice() : [];
          if (children.length >= MAX_CHILDREN) return;
          children.push({ label: wbText("wbWid081", "新子项"), url: "#" });
          loc.list[loc.index] = Object.assign({}, cur, { children: children });
        });
        ctx.self.syncInspector();
      });
      acts.appendChild(addChild);
    }
    var del = document.createElement("button");
    del.type = "button";
    del.className = "wb-btn wb-btn-sm wb-btn-ghost";
    del.textContent = "✕";
    del.title = wbText("wbWid082", "删除这一项");
    del.addEventListener("click", function () {
      mutate(function (root) {
        var loc = locate(root, path);
        if (loc) loc.list.splice(loc.index, 1);
      });
      ctx.self.syncInspector();
    });
    acts.appendChild(del);
    row.appendChild(acts);
    return row;
  }
  function renderList(list: TreeItem[], path: number[], depth: number, host: HTMLElement) {
    list.forEach(function (item, idx) {
      var here = path.concat([idx]);
      host.appendChild(itemRow(item, here, depth));
      if (Array.isArray(item.children) && item.children.length) {
        renderList(item.children, here, depth + 1, host);
      }
    });
  }
  var wrap = document.createElement("div");
  wrap.className = "wb-tree-panel";
  renderList(items(), [], 0, wrap);
  ctx.panel.appendChild(wrap);
  var add = document.createElement("button");
  add.type = "button";
  add.className = "wb-btn wb-btn-secondary wb-btn-sm wb-repeater-add";
  add.textContent = wbText("wbWid083", "+ 添加菜单项");
  add.disabled = items().length >= MAX_TOP;
  add.addEventListener("click", function () {
    mutate(function (root) {
      if (root.length >= MAX_TOP) return;
      root.push({ label: wbText("wbWid084", "新菜单项"), url: "#" });
    });
    ctx.self.syncInspector();
  });
  ctx.panel.appendChild(add);
}

// marquee 面板。
export function marqueePanel(ctx: ControlContext): void {
  // 速度/方向/间距/悬停暂停均已由 schema 驱动（ct tag）渲染。
  var tip = document.createElement("p");
  tip.className = "wb-empty";
  tip.textContent =
    wbText("wbWid085", "向跑马灯内部拖入任意组件（文本/Logo/卡片），内容将无缝滚动。");
  ctx.panel.appendChild(tip);
}
// counter 的起始/结束/小数位/前缀/后缀/时长已全部由 schema 驱动（ct tag）渲染。

// spacer 高度面板（Responsive 嵌套结构）。
// navPanel 导航菜单项编辑器（items 为嵌套数组，schema 不递归渲染）。
export function navPanel(ctx: ControlContext): void {
  heading(ctx, wbText("wbWid075", "菜单项"));
  if (!Array.isArray(get(ctx, "props.items"))) set(ctx, "props.items", []);
  // 在副本上编辑，提交时 before/next 才有差异（直接改原数组会被 difference 判为未变化）。
  var items = clone(get(ctx, "props.items")) as NavItem[];
  function save() {
    commit(ctx, "props.items", clone(items));
  }
  function itemRow(
    item: NavItem,
    list: NavItem[],
    idx: number,
    isChild: boolean,
  ): HTMLElement {
    var row = document.createElement("div");
    row.className = "wb-repeater-row";
    var mid = document.createElement("div");
    mid.className = "wb-repeater-mid";
    var lab = document.createElement("input");
    lab.className = 'form-input form-input--sm';
    lab.type = "text";
    lab.placeholder = wbText("wbWid086", "菜单文字");
    lab.value = item.label || "";
    lab.addEventListener("change", function () {
      item.label = lab.value;
      save();
    });
    var url = document.createElement("input");
    url.className = 'form-input form-input--sm';
    url.type = "text";
    url.placeholder = wbText("wbWid087", "链接，如 /shop");
    url.value = item.url || "";
    url.addEventListener("change", function () {
      item.url = url.value;
      save();
    });
    mid.appendChild(lab);
    mid.appendChild(url);
    row.appendChild(mid);
    var acts = document.createElement("div");
    acts.className = "wb-repeater-acts";
    var tgt = document.createElement("button");
    tgt.type = "button";
    tgt.className =
      "wb-btn wb-btn-sm" +
      (item.target === "blank" ? " wb-btn-primary" : " wb-btn-secondary");
    tgt.textContent = wbText("wbWid088", "新窗口");
    tgt.title = wbText("wbWid089", "切换打开方式");
    tgt.addEventListener("click", function () {
      item.target = item.target === "blank" ? "" : "blank";
      save();
      ctx.self.syncInspector();
    });
    acts.appendChild(tgt);
    if (!isChild && !item.panelKey && !item.panelBlockId) {
      var addSub = document.createElement("button");
      addSub.type = "button";
      addSub.className = "wb-btn wb-btn-sm wb-btn-secondary";
      addSub.textContent = wbText("wbWid090", "+ 子项");
      addSub.addEventListener("click", function () {
        if (!Array.isArray(item.children)) item.children = [];
        item.children.push({ label: wbText("wbWid091", "子菜单项"), url: "/" });
        save();
        ctx.self.syncInspector();
      });
      acts.appendChild(addSub);
    }
    var del = document.createElement("button");
    del.type = "button";
    del.className = "wb-btn wb-btn-sm wb-btn-ghost";
    del.textContent = "✕";
    del.addEventListener("click", function () {
      list.splice(idx, 1);
      if (item.panelKey) {
        removeInlinePanel(ctx, items, item);
        return;
      }
      save();
      ctx.self.syncInspector();
    });
    acts.appendChild(del);
    row.appendChild(acts);
    return row;
  }
  items.forEach(function (item, idx) {
    ctx.panel.appendChild(itemRow(item, items, idx, false));
    inlinePanelControls(ctx, items, item, save);
    if (Array.isArray(item.children) && item.children.length) {
      var subWrap = document.createElement("div");
      subWrap.className = "wb-nav-sub-items";
      item.children.forEach(function (child, ci) {
        subWrap.appendChild(
          itemRow(child, item.children as NavItem[], ci, true),
        );
      });
      ctx.panel.appendChild(subWrap);
    }
  });
  var add = document.createElement("button");
  add.type = "button";
  add.className = "wb-btn wb-btn-secondary wb-btn-sm wb-repeater-add";
  add.textContent = wbText("wbWid083", "+ 添加菜单项");
  add.addEventListener("click", function () {
    items.push({ label: wbText("wbWid084", "新菜单项"), url: "/" });
    save();
    ctx.self.syncInspector();
  });
  ctx.panel.appendChild(add);
}
