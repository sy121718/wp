// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
let contracts = { items: {}, alignedRepeaters: {} };
function deepClone(v) {
  return v === void 0 ? void 0 : JSON.parse(JSON.stringify(v));
}
const paletteGroupOrder = [
  { key: "basic", title: "基础组件" }
];
const paletteTypeOrder = [
  "core.container",
  "core.heading",
  "core.text",
  "core.button",
  "core.image",
  "core.gallery",
  "core.arcgallery",
  "core.compareimage",
  "core.divider",
  "core.shapedivider",
  "core.spacer",
  "core.slider",
  "core.list",
  "core.infobox",
  "core.social_buttons",
  "core.video",
  "core.nav",
  "core.languages",
  "core.tabs",
  "core.accordion",
  "core.marquee",
  "core.counter",
  "core.table",
  "core.card",
  "core.faq",
  "core.quote",
  "core.countdown",
  "core.icon",
  "core.badge",
  "core.breadcrumb",
  "core.progress",
  "core.loader",
  "core.rating",
  "core.stepper",
  "core.dockmenu",
  "core.toggleswitch",
  "core.segmented",
  "core.numberstepper",
  "core.filterchips",
  "core.rangeslider",
  "core.magneticoptions",
  "core.liquidslider",
  "core.dragsort",
  "core.flowmenu",
  "core.skeleton",
  "core.emptystate",
  "core.numbadge",
  "core.hamburger",
  "core.pager",
  "core.checktick",
  "core.floatlabel",
  "core.swipedelete",
  "core.taginput",
  "core.pricingtoggle",
  "core.sidebarcollapse",
  "core.treemenu",
  "core.avatarsel",
  "core.multicard",
  "core.pullrefresh",
  "core.errorfield",
  "core.waterdropradio",
  "core.aspectswitch",
  "core.currencyswap",
  "core.bottomsheet",
  "core.fabmenu",
  "core.form"
];
let paletteItems = [];
let paletteGroups = [];
function configureCatalog(next) {
  next = next || {};
  contracts = {
    items: next.items || {},
    alignedRepeaters: next.alignedRepeaters || {}
  };
  recompute();
}
function recompute() {
  var listed = paletteTypeOrder.filter(function(t) {
    return !!contracts.items[t];
  });
  var rest = Object.keys(contracts.items).filter(function(t) {
    return listed.indexOf(t) < 0;
  });
  rest.sort();
  paletteItems = listed.concat(rest).map(function(type) {
    var meta = contracts.items[type];
    return {
      type,
      label: meta.displayName,
      hint: meta.hint || "",
      requiredEntityTypes: (meta.requiredEntityTypes || []).slice(),
      props: deepClone(meta.defaultProps) || {}
    };
  });
  paletteGroups = paletteGroupOrder.map(function(group) {
    return {
      key: group.key,
      title: group.title,
      types: paletteItems.filter(function(item) {
        return contracts.items[item.type] && contracts.items[item.type].category === group.key;
      }).map(function(item) {
        return item.type;
      })
    };
  }).filter(function(group) {
    return group.types.length > 0;
  });
}
function paletteSpecItems() {
  return contracts.items;
}
function paletteTypes() {
  return paletteItems.map(function(item) {
    return item.type;
  });
}
function defaultPropsOf(type) {
  var meta = contracts.items[type];
  return meta && meta.defaultProps || {};
}
function paletteUnavailableReason(item, context) {
  var required = item && item.requiredEntityTypes || [];
  if (!required.length) return "";
  var ctx = context || {};
  var target = ctx.target && ctx.target.type || ctx.saveBase;
  if ((target === "template" || target === "instance") && !ctx.noEntity && ctx.entityId && required.every(function(type) {
    return type === ctx.entityType;
  })) return "";
  return "需要对应内容模板的实体上下文";
}
const DEFAULT_CONTENT = {
  "core.tabs": {
    children: [{
      type: "core.container",
      name: "页签面板",
      props: { tag: "div", layout: { engine: "flex", flex: { direction: { desktop: "column" }, gap: { desktop: "8px" } } }, box: { padding: { desktop: "12px" } } },
      children: [{ type: "core.text", name: "面板文本", props: { mode: "plaintext", plainTag: "p", text: "页签面板内容，点击编辑。" } }]
    }]
  },
  "core.accordion": {
    children: [{
      type: "core.container",
      name: "折叠项内容",
      props: { tag: "div", layout: { engine: "flex", flex: { direction: { desktop: "column" }, gap: { desktop: "8px" } } } },
      children: [{ type: "core.text", name: "折叠项文本", props: { mode: "plaintext", plainTag: "p", text: "折叠项内容，点击编辑。" } }]
    }]
  },
  "core.slider": {
    children: [{
      type: "core.container",
      name: "Slide",
      props: { tag: "div", layout: { engine: "flex", flex: { direction: { desktop: "column" }, gap: { desktop: "12px" } } }, box: { padding: { desktop: "24px" } } },
      children: [{ type: "core.text", name: "Slide 文本", props: { mode: "plaintext", plainTag: "p", text: "第一屏内容，点击编辑。" } }]
    }]
  },
  "core.marquee": {
    children: [{ type: "core.text", name: "跑马灯内容", props: { mode: "plaintext", plainTag: "span", text: "跑马灯内容，点击编辑。" } }]
  }
};
function extendDefaultContent(map) {
  Object.keys(map || {}).forEach(function(type) {
    if (!DEFAULT_CONTENT[type]) DEFAULT_CONTENT[type] = map[type];
  });
}
function isEmptyValue(v) {
  if (v === void 0 || v === null || v === "") return true;
  if (Array.isArray(v)) return v.length === 0;
  if (typeof v === "object") return Object.keys(v).length === 0;
  return false;
}
function mergeMissing(target, fallback) {
  var out = target && typeof target === "object" && !Array.isArray(target) ? target : {};
  var src = fallback && typeof fallback === "object" ? fallback : {};
  Object.keys(src).forEach(function(k) {
    if (isEmptyValue(out[k])) out[k] = deepClone(src[k]);
  });
  return out;
}
function instantiate(template, allocId) {
  var node = {
    id: allocId(String(template.type || "node").split(".").pop() || "node"),
    type: template.type,
    name: template.name || template.type,
    props: deepClone(template.props) || {},
    children: []
  };
  if (template.children && template.children.length) {
    node.children = template.children.map(function(child) {
      return instantiate(child, allocId);
    });
  }
  return node;
}
function buildInsertNode(item, allocId) {
  if (!item || !item.type || typeof allocId !== "function") return null;
  var def = DEFAULT_CONTENT[item.type] || { children: [] };
  var props = deepClone(item.props) || {};
  props = mergeMissing(props, defaultPropsOf(item.type));
  var alignKey = alignKeyOf(item.type);
  if (alignKey && def.children && def.children.length) {
    var current = props[alignKey];
    var list = Array.isArray(current) ? current.slice(0, def.children.length) : [];
    var fill = defaultPropsOf(item.type)[alignKey] || [];
    while (list.length < def.children.length) {
      list.push(deepClone(fill[list.length % Math.max(fill.length, 1)] || {}));
    }
    props[alignKey] = list;
  }
  var node = {
    id: allocId(String(item.type).split(".").pop() || "node"),
    type: item.type,
    name: item.label || item.type,
    props,
    children: []
  };
  if (def.children && def.children.length) {
    node.children = def.children.map(function(tpl) {
      return instantiate(tpl, allocId);
    });
  }
  return node;
}
function alignedRepeatersOf() {
  return contracts.alignedRepeaters;
}
function alignKeyOf(type) {
  var conf = contracts.alignedRepeaters[type];
  return conf ? conf.alignKey || "" : "";
}
function alignIsPlain(type) {
  var conf = contracts.alignedRepeaters[type];
  return !!(conf && conf.plain);
}
function buildDefaultChild(type, index, allocId) {
  var tpls = (DEFAULT_CONTENT[type] || { children: [] }).children || [];
  if (!tpls.length || typeof allocId !== "function") return null;
  var at = Math.abs(Number(index) || 0) % tpls.length;
  return instantiate(tpls[at], allocId);
}
function buildDefaultAlignEntry(type, index) {
  var key = alignKeyOf(type);
  if (!key) return null;
  var fill = defaultPropsOf(type)[key] || [];
  if (!fill.length) return null;
  var at = Math.abs(Number(index) || 0);
  var entry = deepClone(fill[at % fill.length]);
  if (!entry || typeof entry !== "object" || Array.isArray(entry)) return null;
  var conf = contracts.alignedRepeaters[type];
  if (conf && conf.field) entry[conf.field] = (conf.noun || "") + (at + 1);
  return entry;
}
function alignMutation(type, list, children, action, allocId) {
  var key = alignKeyOf(type);
  if (!key) return null;
  var nextList = Array.isArray(list) ? list.slice() : [];
  var nextKids = Array.isArray(children) ? children.slice() : [];
  var op = action && action.op || "";
  var idx = Number(action && action.index);
  if (!isFinite(idx)) idx = 0;
  var plain = alignIsPlain(type);
  if (op === "add") {
    var at = action && action.index === void 0 ? nextList.length : Math.min(Math.max(idx, 0), nextList.length);
    var entry = buildDefaultAlignEntry(type, at);
    if (!entry) return null;
    if (plain) {
      nextList.splice(at, 0, entry);
      return { key, list: nextList, children: nextKids };
    }
    var child = buildDefaultChild(type, at, allocId);
    if (!child) return null;
    nextList.splice(at, 0, entry);
    nextKids.splice(at, 0, child);
  } else if (op === "remove") {
    if (idx < 0 || idx >= nextList.length) return null;
    nextList.splice(idx, 1);
    if (!plain && idx < nextKids.length) nextKids.splice(idx, 1);
  } else if (op === "move") {
    var to = Number(action && action.to);
    if (!(idx >= 0 && idx < nextList.length) || !(to >= 0 && to < nextList.length) || idx === to) return null;
    var moved = nextList.splice(idx, 1)[0];
    nextList.splice(to, 0, moved);
    if (!plain && idx < nextKids.length) {
      var movedKid = nextKids.splice(idx, 1)[0];
      if (movedKid) nextKids.splice(Math.min(to, nextKids.length), 0, movedKid);
    }
  } else {
    return null;
  }
  return { key, list: nextList, children: nextKids };
}
function alignFromChildren(type, list, children, action) {
  var key = alignKeyOf(type);
  if (!key) return null;
  if (alignIsPlain(type)) return null;
  var cur = Array.isArray(list) ? list : [];
  var kids = Array.isArray(children) ? children : [];
  var op = action && action.op || "";
  var idx = Number(action && action.index);
  if (!isFinite(idx)) return null;
  if (op === "insert") {
    if (cur.length !== kids.length - 1) return null;
    if (idx < 0 || idx >= kids.length) return null;
    var at = idx;
    var entry = buildDefaultAlignEntry(type, at);
    if (!entry) return null;
    var added = cur.slice();
    added.splice(Math.min(at, added.length), 0, entry);
    return { key, list: added };
  }
  if (op === "remove") {
    if (cur.length !== kids.length + 1) return null;
    if (idx < 0 || idx >= cur.length) return null;
    var removed = cur.slice();
    removed.splice(idx, 1);
    return { key, list: removed };
  }
  if (op === "move") {
    if (cur.length !== kids.length) return null;
    var to = Number(action && action.to);
    if (!(idx >= 0 && idx < cur.length) || !(to >= 0 && to < cur.length) || idx === to) return null;
    var moved = cur.slice();
    var item = moved.splice(idx, 1)[0];
    moved.splice(to, 0, item);
    return { key, list: moved };
  }
  return null;
}
export {
  DEFAULT_CONTENT,
  alignFromChildren,
  alignIsPlain,
  alignKeyOf,
  alignMutation,
  alignedRepeatersOf,
  buildDefaultAlignEntry,
  buildDefaultChild,
  buildInsertNode,
  configureCatalog,
  defaultPropsOf,
  extendDefaultContent,
  paletteGroupOrder,
  paletteGroups,
  paletteItems,
  paletteSpecItems,
  paletteTypeOrder,
  paletteTypes,
  paletteUnavailableReason
};
