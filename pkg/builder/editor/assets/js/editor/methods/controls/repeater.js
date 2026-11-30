// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import { commitGeometryEdit } from "../../geometry-inspector.js";
import { alignMutation, buildDefaultChild, clone } from "../../core.js";
import { alignedRepeatersOf } from "../../catalog.js";
import { commit, get, set, heading } from "./base.js";
import { iconPopupPicker, richTextField } from "./text.js";
function updateItems(ctx, change) {
  var items = clone(get(ctx, "props.items") || []);
  change(items);
  commit(ctx, "props.items", items);
}
function listPanel(ctx) {
  heading(ctx, "列表项");
  var items = get(ctx, "props.items") || [];
  items.forEach(function(item, idx) {
    var row = document.createElement("div");
    row.className = "wb-repeater-row";
    var mid = document.createElement("div");
    mid.className = "wb-repeater-mid";
    if (get(ctx, "props.style") === "icon") {
      var ipo = iconPopupPicker(
        ctx,
        "图标",
        item.icon || "check",
        function(v) {
          updateItems(ctx, function(next) {
            next[idx].icon = v;
          });
          ipo.refresh(v);
        },
        { allowEmpty: true }
      );
      var ipoWrap = document.createElement("div");
      ipoWrap.className = "wb-icon-pop-wrap";
      ipoWrap.appendChild(ipo.btn);
      ipoWrap.appendChild(ipo.pop);
      mid.appendChild(ipoWrap);
    }
    var text = document.createElement("input");
    text.type = "text";
    text.placeholder = "列表项文本";
    text.value = item.text || "";
    text.addEventListener("change", function() {
      updateItems(ctx, function(next) {
        next[idx].text = text.value;
      });
    });
    mid.appendChild(text);
    var link = document.createElement("input");
    link.type = "text";
    link.placeholder = "链接（可选）";
    link.value = item.link || "";
    link.addEventListener("change", function() {
      updateItems(ctx, function(next) {
        next[idx].link = link.value;
      });
    });
    mid.appendChild(link);
    var del = document.createElement("button");
    del.type = "button";
    del.className = "wb-icon-btn";
    del.textContent = "✕";
    del.addEventListener("click", function() {
      updateItems(ctx, function(next) {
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
  add.textContent = "+ 添加列表项";
  add.addEventListener("click", function() {
    updateItems(ctx, function(next) {
      next.push({ icon: "check", text: "新列表项", link: "" });
    });
    ctx.self.syncInspector();
  });
  ctx.panel.appendChild(add);
}
function infoboxPanel(ctx) {
  heading(ctx, "图标 / 图片");
  var cur = get(ctx, "props.icon") == null ? "" : String(get(ctx, "props.icon"));
  var ipo = iconPopupPicker(
    ctx,
    "图标",
    cur,
    function(v) {
      commit(ctx, "props.icon", v);
      ipo.refresh(v);
    },
    { allowEmpty: true }
  );
  var wrap = document.createElement("div");
  wrap.className = "wb-field";
  var cap = document.createElement("label");
  cap.textContent = "图标";
  wrap.appendChild(cap);
  var box = document.createElement("div");
  box.className = "wb-icon-pop-wrap";
  box.appendChild(ipo.btn);
  box.appendChild(ipo.pop);
  wrap.appendChild(box);
  ctx.panel.appendChild(wrap);
}
function faqPanel(ctx) {
  heading(ctx, "常见问题");
  var items = get(ctx, "props.items") || [];
  items.forEach(function(it, idx) {
    var row = document.createElement("div");
    row.className = "wb-repeater-row";
    var mid = document.createElement("div");
    mid.className = "wb-repeater-mid";
    var q = document.createElement("input");
    q.type = "text";
    q.placeholder = "问题" + (idx + 1);
    q.value = it.question || "";
    q.addEventListener("change", function() {
      updateItems(ctx, function(next) {
        next[idx].question = q.value;
      });
    });
    mid.appendChild(q);
    var openLabel = document.createElement("label");
    openLabel.className = "wb-check-field";
    var openCk = document.createElement("input");
    openCk.type = "checkbox";
    openCk.checked = !!it.open;
    openCk.addEventListener("change", function() {
      updateItems(ctx, function(next) {
        next[idx].open = openCk.checked;
      });
    });
    openLabel.appendChild(openCk);
    openLabel.appendChild(document.createTextNode("默认展开"));
    mid.appendChild(openLabel);
    row.appendChild(mid);
    var del = document.createElement("button");
    del.type = "button";
    del.className = "wb-icon-btn";
    del.textContent = "✕";
    del.addEventListener("click", function() {
      updateItems(ctx, function(next) {
        next.splice(idx, 1);
      });
      ctx.self.syncInspector();
    });
    row.appendChild(del);
    ctx.panel.appendChild(row);
    var prev = ctx.panel;
    var ansBox = document.createElement("div");
    ansBox.className = "wb-faq-answer-field";
    ctx.panel.appendChild(ansBox);
    ctx.panel = ansBox;
    try {
      richTextField(ctx, "答案" + (idx + 1), "props.items." + idx + ".answer");
    } finally {
      ctx.panel = prev;
    }
  });
  var add = document.createElement("button");
  add.type = "button";
  add.className = "wb-btn wb-btn-secondary wb-btn-sm wb-repeater-add";
  add.textContent = "+ 添加常见问题";
  add.addEventListener("click", function() {
    updateItems(ctx, function(next) {
      next.push({ question: "新问题", answer: "", open: false });
    });
    ctx.self.syncInspector();
  });
  ctx.panel.appendChild(add);
}
function socialPanel(ctx) {
  var items = get(ctx, "props.items") || [];
  var platforms = [
    "facebook",
    "x",
    "instagram",
    "youtube",
    "tiktok",
    "telegram",
    "whatsapp",
    "pinterest",
    "linkedin"
  ];
  var labels = {
    facebook: "Facebook",
    x: "X",
    instagram: "Instagram",
    youtube: "YouTube",
    tiktok: "TikTok",
    telegram: "Telegram",
    whatsapp: "WhatsApp",
    pinterest: "Pinterest",
    linkedin: "LinkedIn"
  };
  items.forEach(function(item, idx) {
    var row = document.createElement("div");
    row.className = "wb-repeater-row";
    var mid = document.createElement("div");
    mid.className = "wb-repeater-mid";
    var platChoices = platforms.map(function(pl) {
      return [pl, labels[pl]];
    });
    var sel = window.WBUI.select.create(
      platChoices,
      item.platform || "facebook",
      {
        key: "props.items." + idx + ".platform",
        label: "社交平台",
        onChange: function(v) {
          updateItems(ctx, function(next) {
            next[idx].platform = v;
          });
        }
      }
    ).root;
    var link = document.createElement("input");
    link.type = "text";
    link.placeholder = "链接地址";
    link.value = item.url || "";
    link.addEventListener("change", function() {
      updateItems(ctx, function(next) {
        next[idx].url = link.value;
      });
    });
    mid.appendChild(sel);
    mid.appendChild(link);
    var del = document.createElement("button");
    del.type = "button";
    del.className = "wb-icon-btn";
    del.textContent = "✕";
    del.addEventListener("click", function() {
      updateItems(ctx, function(next) {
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
  add.textContent = "+ 添加平台";
  add.addEventListener("click", function() {
    updateItems(ctx, function(next) {
      next.push({ platform: "facebook", url: "" });
    });
    ctx.self.syncInspector();
  });
  ctx.panel.appendChild(add);
}
function applyAligned(ctx, next) {
  if (!next) return;
  void commitGeometryEdit(
    ctx.self,
    ctx.node,
    { ["props." + next.key]: next.list },
    function(node) {
      node.children = next.children;
    }
  );
}
function bindRepeaterPanel(ctx) {
  var spec = alignedRepeatersOf()[ctx.node.type];
  if (!spec) return false;
  const repeatSpec = spec;
  var root = ctx.panel.querySelector("[data-wb-rep]");
  if (!root || root.getAttribute("data-wb-rep") !== ctx.node.type || root.getAttribute("data-wb-rep-field") !== repeatSpec.field) {
    throw new Error("重复项面板契约不一致：" + ctx.node.type);
  }
  const panelRoot = root;
  var path = "props." + repeatSpec.alignKey;
  function entries() {
    var list = get(ctx, path);
    if (list == null) return [];
    if (!Array.isArray(list)) throw new Error("重复项属性必须是数组：" + path);
    return list;
  }
  entries();
  function mutate(action) {
    var current = ctx.self.findNode(ctx.node.id);
    if (!current) return;
    var next = alignMutation(
      current.type,
      entries(),
      current.children || [],
      action,
      ctx.self.makeIdAllocator()
    );
    if (!next) throw new Error("重复项操作无效：" + action.op);
    applyAligned(ctx, next);
  }
  function importEntries() {
    var current = ctx.self.findNode(ctx.node.id);
    if (!current) return;
    var box = panelRoot.querySelector("[data-wb-rep-batch]");
    var raw = box ? box.value.trim() : "";
    var parsed;
    if (!raw) {
      throw new Error("请先粘贴 JSON 数组或每行一个文本");
    }
    if (raw[0] === "[" || raw[0] === "{") {
      parsed = JSON.parse(raw);
      if (parsed && !Array.isArray(parsed)) parsed = [parsed];
    } else {
      parsed = raw.split(/\r?\n/).map(function(s) {
        return s.trim();
      }).filter(Boolean);
    }
    if (!Array.isArray(parsed)) throw new Error("批量导入需要 JSON 数组");
    var field = repeatSpec.field;
    var list = parsed.map(function(value) {
      var entry = {};
      if (value && typeof value === "object" && !Array.isArray(value)) {
        Object.assign(entry, value);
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
    applyAligned(ctx, { key: repeatSpec.alignKey, list, children: plain ? [] : kids });
    ctx.self.syncInspector();
  }
  function clearEntries() {
    var current = ctx.self.findNode(ctx.node.id);
    if (!current) return;
    applyAligned(ctx, {
      key: repeatSpec.alignKey,
      list: [],
      children: repeatSpec.plain ? (current.children || []).slice() : []
    });
    ctx.self.syncInspector();
  }
  function refreshRowConds(row) {
    var vals = {};
    row.querySelectorAll("select[data-wb-rep-extra]").forEach(function(s) {
      vals[s.getAttribute("data-wb-rep-extra") || ""] = s.value;
    });
    row.querySelectorAll("[data-wb-rep-cond]").forEach(function(el) {
      var cond = el.getAttribute("data-wb-rep-cond") || "";
      var at = cond.indexOf("=");
      if (at <= 0) return;
      var key = cond.slice(0, at);
      var allowed = cond.slice(at + 1).split("|");
      el.toggleAttribute("hidden", allowed.indexOf(vals[key] || "") < 0);
    });
  }
  panelRoot.querySelectorAll(".wb-repeater-row").forEach(refreshRowConds);
  function setExtra(idx, key, value) {
    var list = entries();
    if (!Number.isInteger(idx) || idx < 0 || idx >= list.length) {
      throw new Error("重复项序号越界：" + idx);
    }
    var next = list.slice();
    next[idx] = Object.assign({}, list[idx]);
    next[idx][key] = value;
    commit(ctx, path, next);
  }
  function pickIcon(btn) {
    var idx = Number(btn.getAttribute("data-wb-rep-icon"));
    var key = btn.getAttribute("data-wb-rep-extra-key") || "";
    var wrap = btn.parentElement;
    var input = wrap ? wrap.querySelector("input[data-wb-rep-extra]") : null;
    var host = document.createElement("div");
    host.style.position = "fixed";
    host.style.left = "0";
    host.style.top = "0";
    document.body.appendChild(host);
    var picker = iconPopupPicker(
      ctx,
      "选择图标",
      input ? input.value : "",
      function(v) {
        setExtra(idx, key, v);
        if (input) input.value = v;
        host.remove();
      },
      { allowEmpty: true }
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
    window.setTimeout(function() {
      picker.btn.click();
    }, 0);
  }
  function pickMedia(btn) {
    var idx = Number(btn.getAttribute("data-wb-rep-media"));
    var key = btn.getAttribute("data-wb-rep-extra-key") || "";
    var wrap = btn.parentElement;
    var input = wrap ? wrap.querySelector("input[data-wb-rep-extra]") : null;
    if (!ctx.self.openMediaPicker) {
      throw new Error("宿主未提供媒体选择器");
    }
    ctx.self.openMediaPicker(function(url) {
      setExtra(idx, key, url);
      if (input) input.value = url;
    });
  }
  panelRoot.onclick = function(e) {
    var target = e.target instanceof Element ? e.target : null;
    var iconBtn = target ? target.closest("[data-wb-rep-icon]") : null;
    if (iconBtn && panelRoot.contains(iconBtn)) {
      pickIcon(iconBtn);
      return;
    }
    var mediaBtn = target ? target.closest("[data-wb-rep-media]") : null;
    if (mediaBtn && panelRoot.contains(mediaBtn)) {
      pickMedia(mediaBtn);
      return;
    }
    var btn = target ? target.closest("[data-wb-rep-op]") : null;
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
        to: idx + Number(btn.getAttribute("data-wb-rep-to"))
      });
      return;
    }
    if (op === "import") {
      importEntries();
      return;
    }
    if (op === "clear") {
      clearEntries();
      return;
    }
    throw new Error("未知重复项操作：" + op);
  };
  panelRoot.onchange = function(e) {
    var target = e.target;
    if (!(target instanceof HTMLElement)) return;
    var t = target;
    var inputIndex = t.getAttribute("data-wb-rep-input");
    var extra = t.getAttribute("data-wb-rep-extra");
    if (inputIndex === null && !extra) return;
    var extraSpec = null;
    if (extra) {
      extraSpec = (repeatSpec.extra || []).find(function(field) {
        return field.key === extra;
      }) || null;
      if (!extraSpec) throw new Error("未知重复项字段：" + extra);
    }
    var idx = Number(
      inputIndex !== null ? inputIndex : t.getAttribute("data-wb-rep-index")
    );
    var list = entries();
    if (!Number.isInteger(idx) || idx < 0 || idx >= list.length) {
      throw new Error("重复项序号越界：" + idx);
    }
    if (inputIndex !== null) {
      setExtra(idx, repeatSpec.field, t.value);
      return;
    }
    var isBool = !extraSpec || !extraSpec.kind || extraSpec.kind === "bool";
    var nextValue = isBool ? t.checked : t.value;
    if (extraSpec && extraSpec.kind === "number") {
      var num = Number(t.value);
      nextValue = Number.isFinite(num) ? num : 0;
    }
    setExtra(idx, extra || "", nextValue);
    if (extraSpec && extraSpec.kind === "select") {
      var rowEl = t.closest(".wb-repeater-row");
      if (rowEl) refreshRowConds(rowEl);
    }
  };
  panelRoot.oninput = function(e) {
    var target = e.target;
    if (!(target instanceof HTMLInputElement)) return;
    if (target.type !== "color") return;
    var text = target.parentElement ? target.parentElement.querySelector("input[data-wb-rep-extra]") : null;
    if (!text) return;
    text.value = target.value;
    text.dispatchEvent(new Event("change", { bubbles: true }));
  };
  return true;
}
function treemenuPanel(ctx) {
  heading(ctx, "菜单项");
  var MAX_TOP = 10;
  var MAX_CHILDREN = 8;
  function items() {
    var v = get(ctx, "props.items");
    return Array.isArray(v) ? v : [];
  }
  function locate(root, path) {
    var list = root;
    for (var i = 0; i < path.length - 1; i++) {
      var node = list[path[i]];
      var next = node && node.children;
      if (!Array.isArray(next)) return null;
      list = next;
    }
    var idx = path[path.length - 1];
    if (!Number.isInteger(idx) || idx < 0 || idx >= list.length) return null;
    return { list, index: idx };
  }
  function mutate(change) {
    var next = clone(items());
    change(next);
    commit(ctx, "props.items", next);
  }
  function itemRow(item, path, depth) {
    var row = document.createElement("div");
    row.className = "wb-repeater-row wb-tree-row";
    row.style.marginLeft = depth > 0 ? depth * 16 + "px" : "";
    var mid = document.createElement("div");
    mid.className = "wb-repeater-mid";
    var label = document.createElement("input");
    label.type = "text";
    label.placeholder = depth > 0 ? "子项名称" : "菜单名称";
    label.value = item.label || "";
    label.addEventListener("change", function() {
      mutate(function(root) {
        var loc = locate(root, path);
        if (loc) loc.list[loc.index] = Object.assign({}, loc.list[loc.index], { label: label.value });
      });
    });
    var url = document.createElement("input");
    url.type = "text";
    url.placeholder = "链接，如 /products";
    url.value = item.url || "";
    url.addEventListener("change", function() {
      mutate(function(root) {
        var loc = locate(root, path);
        if (loc) loc.list[loc.index] = Object.assign({}, loc.list[loc.index], { url: url.value });
      });
    });
    mid.appendChild(label);
    mid.appendChild(url);
    row.appendChild(mid);
    var acts = document.createElement("div");
    acts.className = "wb-repeater-acts";
    if (depth < 2) {
      var addChild = document.createElement("button");
      addChild.type = "button";
      addChild.className = "wb-btn wb-btn-sm wb-btn-secondary";
      addChild.textContent = "＋子项";
      addChild.title = "在本项下添加子项（最多三层）";
      addChild.disabled = (item.children || []).length >= MAX_CHILDREN;
      addChild.addEventListener("click", function() {
        mutate(function(root) {
          var loc = locate(root, path);
          if (!loc) return;
          var cur = loc.list[loc.index];
          var children = Array.isArray(cur.children) ? cur.children.slice() : [];
          if (children.length >= MAX_CHILDREN) return;
          children.push({ label: "新子项", url: "#" });
          loc.list[loc.index] = Object.assign({}, cur, { children });
        });
        ctx.self.syncInspector();
      });
      acts.appendChild(addChild);
    }
    var del = document.createElement("button");
    del.type = "button";
    del.className = "wb-btn wb-btn-sm wb-btn-ghost";
    del.textContent = "✕";
    del.title = "删除这一项";
    del.addEventListener("click", function() {
      mutate(function(root) {
        var loc = locate(root, path);
        if (loc) loc.list.splice(loc.index, 1);
      });
      ctx.self.syncInspector();
    });
    acts.appendChild(del);
    row.appendChild(acts);
    return row;
  }
  function renderList(list, path, depth, host) {
    list.forEach(function(item, idx) {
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
  add.textContent = "+ 添加菜单项";
  add.disabled = items().length >= MAX_TOP;
  add.addEventListener("click", function() {
    mutate(function(root) {
      if (root.length >= MAX_TOP) return;
      root.push({ label: "新菜单项", url: "#" });
    });
    ctx.self.syncInspector();
  });
  ctx.panel.appendChild(add);
}
function marqueePanel(ctx) {
  var tip = document.createElement("p");
  tip.className = "wb-empty";
  tip.textContent = "向跑马灯内部拖入任意组件（文本/Logo/卡片），内容将无缝滚动。";
  ctx.panel.appendChild(tip);
}
function navPanel(ctx) {
  heading(ctx, "菜单项");
  if (!Array.isArray(get(ctx, "props.items"))) set(ctx, "props.items", []);
  var items = get(ctx, "props.items");
  function save() {
    commit(ctx, "props.items", items);
  }
  function itemRow(item, list, idx, isChild) {
    var row = document.createElement("div");
    row.className = "wb-repeater-row";
    var mid = document.createElement("div");
    mid.className = "wb-repeater-mid";
    var lab = document.createElement("input");
    lab.type = "text";
    lab.placeholder = "菜单文字";
    lab.value = item.label || "";
    lab.addEventListener("change", function() {
      item.label = lab.value;
      save();
    });
    var url = document.createElement("input");
    url.type = "text";
    url.placeholder = "链接，如 /shop";
    url.value = item.url || "";
    url.addEventListener("change", function() {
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
    tgt.className = "wb-btn wb-btn-sm" + (item.target === "blank" ? " wb-btn-primary" : " wb-btn-secondary");
    tgt.textContent = "新窗口";
    tgt.title = "切换打开方式";
    tgt.addEventListener("click", function() {
      item.target = item.target === "blank" ? "" : "blank";
      save();
      ctx.self.syncInspector();
    });
    acts.appendChild(tgt);
    if (!isChild) {
      var addSub = document.createElement("button");
      addSub.type = "button";
      addSub.className = "wb-btn wb-btn-sm wb-btn-secondary";
      addSub.textContent = "+ 子项";
      addSub.addEventListener("click", function() {
        if (!Array.isArray(item.children)) item.children = [];
        item.children.push({ label: "子菜单项", url: "/" });
        save();
        ctx.self.syncInspector();
      });
      acts.appendChild(addSub);
    }
    var del = document.createElement("button");
    del.type = "button";
    del.className = "wb-btn wb-btn-sm wb-btn-ghost";
    del.textContent = "✕";
    del.addEventListener("click", function() {
      list.splice(idx, 1);
      save();
      ctx.self.syncInspector();
    });
    acts.appendChild(del);
    row.appendChild(acts);
    return row;
  }
  items.forEach(function(item, idx) {
    ctx.panel.appendChild(itemRow(item, items, idx, false));
    if (Array.isArray(item.children) && item.children.length) {
      var subWrap = document.createElement("div");
      subWrap.className = "wb-nav-sub-items";
      item.children.forEach(function(child, ci) {
        subWrap.appendChild(
          itemRow(child, item.children, ci, true)
        );
      });
      ctx.panel.appendChild(subWrap);
    }
  });
  var add = document.createElement("button");
  add.type = "button";
  add.className = "wb-btn wb-btn-secondary wb-btn-sm wb-repeater-add";
  add.textContent = "+ 添加菜单项";
  add.addEventListener("click", function() {
    items.push({ label: "新菜单项", url: "/" });
    save();
    ctx.self.syncInspector();
  });
  ctx.panel.appendChild(add);
}
export {
  applyAligned,
  bindRepeaterPanel,
  faqPanel,
  infoboxPanel,
  listPanel,
  marqueePanel,
  navPanel,
  socialPanel,
  treemenuPanel
};
