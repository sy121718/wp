// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import { componentSchemas, controlLabel, optionLabel, getHost, getHostExtras } from "../../core.js";
import { get, set, commit, heading, field, checkbox, segmentedField } from "./base.js";
import { colorControl } from "./color.js";
import { cornersControl } from "./corners.js";
import { responsiveGradientField } from "./gradient.js";
import { unitInput, dimensionControl, marginControl, spacingControl, boxSpacingControl, rtextControl, ralignControl } from "./spacing.js";
import {
  responsiveSizeControl,
  responsiveNumberField,
  responsiveSegmentField,
  responsiveSelectField,
  responsiveMediaField,
  responsiveMediaListField,
  readResponsive,
  readResponsiveList,
  writeResponsive,
  currentDevice
} from "./responsive.js";
import { DEFAULT_GRADIENT } from "./gradient.js";
import { mediaControl, mediaListControl, galleryItemsPanel, carouselFirstEagerControl } from "./media.js";
import { richTextField, typographyPanel, classesControl } from "./text.js";
import { listPanel, infoboxPanel, socialPanel, bindRepeaterPanel, marqueePanel, navPanel, faqPanel } from "./repeater.js";
import { tablePanel, formPanel } from "./structured.js";
function schemaField(ctx, ctl) {
  if (ctl.hidden) return;
  if (ctl.key === "advanced.widthValue" && (get(ctx, "props.advanced.widthMode") || "auto") !== "fixed") return;
  if (ctl.key === "visual.bgPositionXY" && get(ctx, "props.visual.bgPosition") !== "custom") return;
  if (ctl.key === "visual.bgSizeValue" && get(ctx, "props.visual.bgSize") !== "custom") return;
  var posType = get(ctx, "props.position.type") || "static";
  if (/^position\.(top|right|bottom|left)$/.test(ctl.key) && posType === "static") return;
  if (/^position\.(drawerSide|drawerOverlay|drawerTriggerId)$/.test(ctl.key) && posType !== "drawer") return;
  if (/(^|\.)radiusTL$/.test(ctl.key)) {
    cornersControl(
      ctx,
      ctl.label || "圆角",
      ctl,
      "props." + ctl.key.replace(/TL$/, ""),
      [["TL", "左上"], ["TR", "右上"], ["BR", "右下"], ["BL", "左下"]]
    );
    return;
  }
  if (/(^|\.)radius\.topLeft$/.test(ctl.key)) {
    cornersControl(
      ctx,
      ctl.label || "圆角",
      ctl,
      "props." + ctl.key.replace(/topLeft$/, ""),
      [["topLeft", "左上"], ["topRight", "右上"], ["bottomRight", "右下"], ["bottomLeft", "左下"]]
    );
    return;
  }
  if (/(^|\.)radius(TR|BR|BL)$/.test(ctl.key) || /(^|\.)radius\.(topRight|bottomRight|bottomLeft)$/.test(ctl.key)) return;
  if ((ctl.key === "styleEx.shapeDividerPosition" || ctl.key === "styleEx.shapeColor") && !get(ctx, "props.styleEx.shapeDivider")) return;
  if ((ctx.node.type === "core.button" || ctx.node.type === "core.container") && /^advanced\.(border\.|radius\.|shadow$)/.test(ctl.key)) return;
  var label = ctl.label || controlLabel(ctl.key);
  var path = "props." + ctl.key;
  if (ctl.kind === "richtext") {
    if (isPlainTextMode(ctx)) {
      field(ctx, label, path, "textarea");
      return;
    }
    richTextField(ctx, label, path);
    return;
  }
  if (ctl.kind === "media") {
    mediaControl(ctx, label, path, ctl);
    return;
  }
  if (ctl.kind === "color") {
    colorControl(ctx, label, path, ctl);
    return;
  }
  if (ctl.kind === "dimension") {
    dimensionControl(ctx, label, path, ctl);
    return;
  }
  if (ctl.kind === "margin") {
    marginControl(ctx, label, path, ctl);
    return;
  }
  if (ctl.kind === "spacing") {
    spacingControl(ctx, label, path, ctl);
    return;
  }
  if (ctl.kind === "boxspacing") {
    boxSpacingControl(ctx, label, path, ctl);
    return;
  }
  if (ctl.kind === "classes") {
    classesControl(ctx, label, path, ctl);
    return;
  }
  if (ctl.kind === "rtext") {
    rtextControl(ctx, label, path, ctl);
    return;
  }
  if (ctl.kind === "ralign") {
    ralignControl(ctx, label, path);
    return;
  }
  if (ctl.kind === "rsize") {
    responsiveSizeControl(ctx, label, path, ctl);
    return;
  }
  if (ctl.kind === "mediaList") {
    mediaListControl(ctx, label, path, ctl);
    return;
  }
  if (ctl.kind === "collectionfield") {
    collectionFieldControl(ctx, label, path);
    return;
  }
  if (ctl.kind === "bindingfield") {
    bindingFieldControl(ctx, label, path);
    return;
  }
  if (ctl.kind === "select") {
    var opts = (ctl.options || []).map(function(o) {
      var value = o && typeof o === "object" ? o.value : o;
      var text = o && typeof o === "object" && o.label ? o.label : optionLabel(value);
      return [value, text || (value === "" ? "（无）" : value)];
    });
    if (opts.length <= 6) {
      segmentedField(ctx, label, path, ctl, ctx.node.type === "core.text" && ctl.key === "mode" ? modeAfter : null);
      return;
    }
    var choices = opts;
    if (ctl.default) choices.unshift(["", "（默认）"]);
    var afterSel = null;
    if (ctx.node.type === "core.text" && ctl.key === "mode") afterSel = modeAfter;
    if (ctl.key === "collectionSource") afterSel = function(c) {
      if (c.self.syncInspector) c.self.syncInspector();
    };
    field(ctx, label, path, "select", choices, afterSel);
  } else if (ctl.kind === "cssdecls") {
    var cw = document.createElement("div");
    cw.className = "wb-field";
    var cl = document.createElement("label");
    cl.textContent = label;
    cw.appendChild(cl);
    var ta = document.createElement("textarea");
    ta.rows = 3;
    ta.placeholder = "只写样式/布局/动画属性，分号分隔，如 font-size:16px; padding:12px 16px; display:none";
    ta.value = get(ctx, path) == null ? "" : String(get(ctx, path));
    ta.addEventListener("change", function() {
      commit(ctx, path, ta.value.trim());
    });
    cw.appendChild(ta);
    var quick = document.createElement("div");
    quick.className = "wb-inline-btns";
    [["字号", "font-size:16px"], ["内距", "padding:12px 16px"], ["宽度", "width:100%"], ["隐藏", "display:none"]].forEach(function(pair) {
      var qb = document.createElement("button");
      qb.type = "button";
      qb.className = "wb-btn wb-btn-sm wb-btn-secondary";
      qb.textContent = pair[0];
      qb.title = "插入 " + pair[1];
      qb.addEventListener("click", function() {
        var sep = ta.value.trim() === "" || /;\s*$/.test(ta.value) ? "" : "; ";
        ta.value = ta.value.trim() + sep + pair[1];
        ta.dispatchEvent(new Event("change", { bubbles: true }));
      });
      quick.appendChild(qb);
    });
    cw.appendChild(quick);
    ctx.panel.appendChild(cw);
    return;
  } else if (ctl.kind === "text") {
    field(ctx, label, path, "textarea");
  } else if (ctl.kind === "int" || ctl.kind === "slider") {
    field(ctx, label, path, "number", null, null, {
      min: ctl.min,
      max: ctl.max,
      step: ctl.step || 1,
      range: ctl.kind === "slider"
    });
  } else if (ctl.kind === "number") {
    field(ctx, label, path, "number", null, null, { min: ctl.min, max: ctl.max, step: ctl.step || 0.1 });
  } else if (ctl.kind === "bool") {
    checkbox(ctx, label, path);
  } else {
    field(ctx, label, path, "input");
  }
}
var collectionSchemas = null;
function loadCollections(cb) {
  if (collectionSchemas) {
    cb(collectionSchemas);
    return;
  }
  var done = function(list) {
    collectionSchemas = list || null;
    cb(list || []);
  };
  try {
    var host = getHost();
    Promise.resolve(host.collections ? host.collections() : []).then(function(list) {
      done(list);
    }).catch(function() {
      done([]);
    });
  } catch (e) {
    done([]);
  }
}
function collectionFieldControl(ctx, label, path) {
  var wrap = document.createElement("div");
  wrap.className = "wb-field";
  var cap = document.createElement("label");
  cap.textContent = label;
  wrap.appendChild(cap);
  ctx.panel.appendChild(wrap);
  var source = get(ctx, "props.collectionSource") || "";
  if (!source) {
    var hint = document.createElement("div");
    hint.className = "wb-hint";
    hint.textContent = "先选「内容集合」，再挑字段";
    wrap.appendChild(hint);
    return;
  }
  var holder = document.createElement("div");
  holder.className = "wb-hint";
  holder.textContent = "字段载入中…";
  wrap.appendChild(holder);
  loadCollections(function(list) {
    var schema = null;
    list.forEach(function(c) {
      if (c.Source === source) schema = c;
    });
    var options = [["", "（不显示）"], ["slug", "slug（链接用）"]];
    var matched = schema;
    if (matched) {
      (matched.Fields || []).forEach(function(f) {
        options.push([f, f]);
      });
    }
    holder.textContent = "";
    holder.className = "";
    holder.appendChild(window.WBUI.select.create(options, String(get(ctx, path) || ""), {
      key: path,
      label,
      onChange: function(v) {
        commit(ctx, path, v);
      }
    }).root);
  });
}
function bindingFieldControl(ctx, label, path) {
  var wrap = document.createElement("div");
  wrap.className = "wb-field";
  var cap = document.createElement("label");
  cap.textContent = label;
  wrap.appendChild(cap);
  ctx.panel.appendChild(wrap);
  var holder = document.createElement("div");
  holder.className = "wb-hint";
  holder.textContent = "字段载入中…";
  wrap.appendChild(holder);
  loadCollections(function(list) {
    var options = [["", "（不使用）"]];
    (list || []).forEach(function(c) {
      var type = String(c.Source || "").replace("content:", "");
      var fields = (c.Fields || []).slice();
      if (fields.indexOf("slug") < 0) fields.push("slug");
      fields.forEach(function(f) {
        options.push(["item." + f, "当前卡片项 · " + f]);
      });
      fields.forEach(function(f) {
        options.push([type + "." + f, (c.Label || type) + " · " + f]);
      });
    });
    holder.textContent = "";
    holder.className = "";
    holder.appendChild(window.WBUI.select.create(options, String(get(ctx, path) || ""), {
      key: path,
      label,
      onChange: function(v) {
        commit(ctx, path, v);
      }
    }).root);
    var manual = document.createElement("input");
    manual.type = "text";
    manual.className = "wb-input";
    manual.placeholder = "或手动输入字段路径";
    manual.value = String(get(ctx, path) || "");
    manual.addEventListener("change", function() {
      commit(ctx, path, manual.value.trim());
    });
    wrap.appendChild(manual);
  });
}
function isPlainTextMode(ctx) {
  return ctx.node.type === "core.text" && (get(ctx, "props.mode") || "richtext") === "plaintext";
}
function modeAfter(ctx) {
  ctx.self.syncInspector();
}
function ensureLayoutDefaults(ctx, engine) {
  if (engine === "grid") {
    var grid = get(ctx, "props.layout.grid");
    if (!grid || typeof grid !== "object") {
      grid = {};
      set(ctx, "props.layout.grid", grid);
    }
    var cols = grid.columns;
    if (!cols || !cols.desktop) set(ctx, "props.layout.grid.columns", { desktop: 2 });
    if (!grid.columnGap) set(ctx, "props.layout.grid.columnGap", { desktop: "20px" });
    if (!grid.rowGap) set(ctx, "props.layout.grid.rowGap", { desktop: "20px" });
    return;
  }
  var flex = get(ctx, "props.layout.flex");
  if (!flex || typeof flex !== "object") {
    flex = {};
    set(ctx, "props.layout.flex", flex);
  }
  if (!flex.direction) set(ctx, "props.layout.flex.direction", { desktop: "column" });
  if (!flex.gap) set(ctx, "props.layout.flex.gap", { desktop: "16px" });
}
var PATTERN_CHOICES = [
  ["", "无"],
  ["dots", "点阵"],
  ["grid", "网格"],
  ["overlay", "细网格"],
  ["diagonal-stripes", "斜纹"],
  ["diagonal-lines", "细斜线"],
  ["vertical-stripes", "竖纹"],
  ["horizontal-stripes", "横纹"],
  ["zigzag", "锯齿"],
  ["checkerboard", "棋盘"],
  ["triangles", "三角"],
  ["diamond", "菱形"],
  ["crosses", "十字"],
  ["plus", "加号"],
  ["squares", "方块"],
  ["circles", "大圆点"],
  ["polka", "交错波点"],
  ["ripple", "同心波纹"],
  ["bricks", "砖块"],
  ["rain", "雨丝"],
  ["honeycomb", "蜂窝"]
];
function bgTypeRaw(ctx, device) {
  return readResponsive(ctx, "props.visual.bgType", device);
}
function effectiveBgType(ctx, device) {
  var own = bgTypeRaw(ctx, device);
  if (own !== "") return own;
  var desktop = bgTypeRaw(ctx, "desktop");
  if (device !== "desktop" && desktop !== "") return desktop;
  var nonEmpty = ["desktop", "tablet", "mobile"].map(function(d) {
    return bgTypeRaw(ctx, d);
  }).filter(function(v) {
    return v !== "";
  });
  if (nonEmpty.length === 1) return nonEmpty[0];
  if (readResponsiveList(ctx, "props.visual.bgSlides", device).length) return "slides";
  if (readResponsive(ctx, "props.visual.bgGradient", device)) return "gradient";
  if (readResponsive(ctx, "props.visual.bgImage", device)) return "image";
  if (readResponsive(ctx, "props.visual.pattern", device)) return "pattern";
  if (readResponsive(ctx, "props.visual.bgVideo", device)) return "video";
  return "";
}
var BG_SCHEMA_FIELDS = {
  gradient: ["visual.bgGradientAnimated"],
  pattern: ["visual.patternColor"],
  image: ["visual.bgPosition", "visual.bgPositionXY", "visual.bgAttachment", "visual.bgRepeat", "visual.bgSize", "visual.bgSizeValue"],
  slides: ["visual.bgSlideInterval"],
  video: [],
  none: []
};
var ALL_BG_SCHEMA_FIELDS = Object.keys(BG_SCHEMA_FIELDS).reduce(function(out, key) {
  return out.concat(BG_SCHEMA_FIELDS[key]);
}, []);
function schemaFieldEl(panel, key) {
  var slot = panel.querySelector('[data-wb-slot="' + key + '"]');
  if (slot) return slot;
  var input = panel.querySelector('[data-wb-path="' + key + '"]');
  return input ? input.closest(".wb-field") : null;
}
function filterBackgroundSchemaFields(panel, type) {
  var show = {};
  (BG_SCHEMA_FIELDS[type] || []).forEach(function(key) {
    show[key] = true;
  });
  ALL_BG_SCHEMA_FIELDS.forEach(function(key) {
    var el = schemaFieldEl(panel, key);
    if (el) el.hidden = !show[key];
  });
}
function containerBackgroundPanel(ctx) {
  var group = sectionFor(ctx, "background", "背景");
  var panel = ctx.panel;
  var device = currentDevice(ctx);
  var type = effectiveBgType(ctx, device);
  var holder = document.createElement("div");
  into(ctx, holder, function() {
    var choices = device === "desktop" ? [["", "无"], ["gradient", "渐变"], ["pattern", "图案"], ["image", "图片"], ["slides", "轮播"], ["video", "视频"]] : [["", "继承"], ["none", "无"], ["gradient", "渐变"], ["pattern", "图案"], ["image", "图片"], ["slides", "轮播"], ["video", "视频"]];
    responsiveSegmentField(ctx, "背景类型", "props.visual.bgType", choices, function() {
      if (device === "desktop" && effectiveBgType(ctx, device) === "gradient" && readResponsive(ctx, "props.visual.bgGradient", "desktop") === "") {
        writeResponsive(ctx, "props.visual.bgGradient", "desktop", DEFAULT_GRADIENT);
      }
      if (ctx.self.syncInspector) ctx.self.syncInspector();
    });
    if (type === "gradient") {
      responsiveGradientField(ctx, "背景渐变", "props.visual.bgGradient");
    } else if (type === "pattern") {
      responsiveSelectField(ctx, "图案背景", "props.visual.pattern", PATTERN_CHOICES);
    } else if (type === "image") {
      responsiveMediaField(ctx, "背景图片", "props.visual.bgImage");
    } else if (type === "slides") {
      responsiveMediaListField(ctx, "背景轮播图", "props.visual.bgSlides");
    } else if (type === "video") {
      rtextControl(ctx, "视频地址", "props.visual.bgVideo", { key: "bgVideo", kind: "rtext" }, "mp4/webm 直链");
      responsiveMediaField(ctx, "视频封面", "props.visual.bgVideoPoster");
    }
  });
  var summary = group.querySelector(":scope > summary");
  var anchor = summary ? summary.nextSibling : group.firstChild;
  while (holder.firstChild) group.insertBefore(holder.firstChild, anchor);
  filterBackgroundSchemaFields(panel, type);
}
function containerLayout(ctx) {
  field(ctx, "排版方式", "props.layout.engine", "segment", [["flex", "Flex"], ["grid", "Grid"]], function(c, value) {
    ensureLayoutDefaults(c, String(value || ""));
    c.self.syncInspector();
  });
  if (get(ctx, "props.layout.engine") === "grid") {
    heading(ctx, "网格布局");
    responsiveNumberField(ctx, "列数", "props.layout.grid.columns", { min: 1, max: 12, step: 1 });
    responsiveSizeControl(ctx, "列间距", "props.layout.grid.columnGap", { key: "columnGap", kind: "rsize" });
    responsiveSizeControl(ctx, "行间距", "props.layout.grid.rowGap", { key: "rowGap", kind: "rsize" });
  } else {
    heading(ctx, "Flex 布局");
    responsiveSegmentField(ctx, "排列方向", "props.layout.flex.direction", [["column", "纵向"], ["row", "横向"]]);
    responsiveSegmentField(ctx, "主轴分布", "props.layout.flex.justify", [["flex-start", "起始"], ["center", "居中"], ["flex-end", "末端"], ["space-between", "两端"], ["space-around", "环绕"], ["space-evenly", "均分"]]);
    responsiveSegmentField(ctx, "交叉对齐", "props.layout.flex.align", [["stretch", "拉伸"], ["center", "居中"], ["flex-start", "起始"], ["flex-end", "末端"]]);
    responsiveSegmentField(ctx, "换行", "props.layout.flex.wrap", [["wrap", "换行"], ["nowrap", "不换行"]]);
    responsiveSizeControl(ctx, "组件间距", "props.layout.flex.gap", { key: "gap", kind: "rsize" });
  }
}
function dividerInset(ctx) {
  heading(ctx, "嵌入元素");
  field(ctx, "嵌入类型", "props.inset.kind", "select", [["none", "无"], ["text", "文本"], ["icon", "图标"]]);
  field(ctx, "嵌入文本", "props.inset.text", "input");
  field(ctx, "图标样式", "props.inset.iconName", "select", [["star", "星形"], ["diamond", "菱形"], ["dot", "圆点"]]);
  field(ctx, "嵌入位置", "props.inset.position", "segment", [["center", "居中"], ["left", "靠左"], ["right", "靠右"]]);
  unitInput(ctx, "两侧留白", "props.inset.spacing", void 0);
}
function dividerInsetStyle(ctx) {
  heading(ctx, "嵌入文本样式");
  field(ctx, "字号", "props.inset.fontSize", "input");
  field(ctx, "字重", "props.inset.fontWeight", "select", [["", "（默认）"], ["400", "常规"], ["500", "中等"], ["600", "半粗"], ["700", "粗体"]]);
  field(ctx, "颜色", "props.inset.color", "input");
}
function sliderPanel(ctx) {
  heading(ctx, "每屏显示数");
  [["desktop", "桌面"], ["tablet", "平板"], ["mobile", "手机"]].forEach(function(d) {
    var seg = document.createElement("div");
    seg.className = "wb-field wb-field-seg";
    var cap = document.createElement("label");
    cap.textContent = d[1];
    seg.appendChild(cap);
    var inner = document.createElement("div");
    inner.className = "wb-seg";
    var cur = get(ctx, "props.perView." + d[0]) || 1;
    [1, 2, 3, 4].forEach(function(n) {
      var b = document.createElement("button");
      b.type = "button";
      b.className = "wb-seg-btn";
      b.textContent = String(n);
      if (cur === n) b.classList.add("is-active");
      b.addEventListener("click", function() {
        commit(ctx, "props.perView." + d[0], n);
        inner.querySelectorAll(".wb-seg-btn").forEach(function(x) {
          x.classList.toggle("is-active", x === b);
        });
      });
      inner.appendChild(b);
    });
    seg.appendChild(inner);
    ctx.panel.appendChild(seg);
  });
}
function interactionPanel(ctx) {
  var IA = ctx.node.type === "core.container" ? "props.interaction" : "props.advanced.interaction";
  field(ctx, "入场动画", IA + ".entrance", "select", [
    ["", "无"],
    ["fade-in", "淡入"],
    ["fade-in-up", "淡入·上"],
    ["fade-in-down", "淡入·下"],
    ["fade-in-left", "淡入·右移"],
    ["fade-in-right", "淡入·左移"],
    ["zoom-in", "缩放进入"],
    ["zoom-in-out", "缩放退出"],
    ["slide-in-up", "上滑"],
    ["slide-in-down", "下滑"],
    ["slide-in-left", "右滑"],
    ["slide-in-right", "左滑"],
    ["flip-in-x", "翻转 X"],
    ["flip-in-y", "翻转 Y"],
    ["blur-in", "模糊入场"],
    ["bounce-in", "弹跳入场"],
    ["rotate-in", "旋转入场"]
  ]);
  field(ctx, "时长", IA + ".entranceDuration", "select", [
    ["", "标准 0.6s"],
    ["fast", "快 0.3s"],
    ["slow", "慢 1s"]
  ]);
  field(ctx, "延迟(s)", IA + ".entranceDelay", "number");
  field(ctx, "滚动触发", IA + ".scrollReveal", "select", [
    ["", "加载即播"],
    ["reveal", "滚动到视口时"]
  ]);
  field(ctx, "悬浮效果", IA + ".hoverEffect", "select", [
    ["", "无"],
    ["lift", "上浮"],
    ["scale", "放大"],
    ["glow", "发光"],
    ["shadow", "阴影加深"],
    ["underline", "下划线生长"]
  ]);
  field(ctx, "循环动画", IA + ".loopEffect", "select", [
    ["", "无"],
    ["pulse", "脉冲"],
    ["float", "漂浮"],
    ["glow", "呼吸发光"],
    ["spin", "旋转"]
  ]);
}
function fillInspectorSlots(ctx) {
  var slots = ctx.panel.querySelectorAll("[data-wb-slot]");
  if (!slots.length) return;
  var list = componentSchemas[ctx.node.type] || [];
  var byKey = {};
  list.forEach(function(c) {
    byKey[c.key] = c;
  });
  Array.prototype.forEach.call(slots, function(slot) {
    var key = String(slot.getAttribute("data-wb-slot"));
    var ctl = byKey[key];
    if (!ctl) return;
    var label = ctl.label || controlLabel(key);
    var path = "props." + key;
    var prev = ctx.panel;
    ctx.panel = slot;
    try {
      if (/(^|\.)radiusTL$/.test(key)) {
        cornersControl(
          ctx,
          label,
          ctl,
          "props." + key.replace(/TL$/, ""),
          [["TL", "左上"], ["TR", "右上"], ["BR", "右下"], ["BL", "左下"]]
        );
      } else if (/(^|\.)radius\.topLeft$/.test(key)) {
        cornersControl(
          ctx,
          label,
          ctl,
          "props." + key.replace(/topLeft$/, ""),
          [["topLeft", "左上"], ["topRight", "右上"], ["bottomRight", "右下"], ["bottomLeft", "左下"]]
        );
      } else if (ctl.kind === "color") {
        colorControl(ctx, label, path, ctl);
      } else if (ctl.kind === "spacing" || ctl.kind === "margin") {
        spacingControl(ctx, label, path, ctl);
      } else if (ctl.kind === "boxspacing") {
        boxSpacingControl(ctx, label, path, ctl);
      } else if (ctl.kind === "rtext") {
        rtextControl(ctx, label, path, ctl);
      } else if (ctl.kind === "ralign") {
        ralignControl(ctx, label, path);
      } else if (ctl.kind === "rsize") {
        responsiveSizeControl(ctx, label, path, ctl, function(d, value) {
          if (path === "props.box.maxWidth" && value !== "" && !get(ctx, "props.box.center")) {
            set(ctx, "props.box.center", true);
          }
        });
      } else if (ctl.kind === "richtext") {
        if (isPlainTextMode(ctx)) {
          field(ctx, label, path, "textarea");
        } else {
          richTextField(ctx, label, path);
        }
      } else if (ctl.kind === "classes") {
        classesControl(ctx, label, path, ctl);
      } else if (ctl.kind === "media") {
        mediaControl(ctx, label, path, ctl);
      } else if (ctl.kind === "mediaList") {
        mediaListControl(ctx, label, path, ctl);
      } else if (ctl.kind === "dimension") {
        dimensionControl(ctx, label, path, ctl);
      } else if (ctl.kind === "collectionfield") {
        collectionFieldControl(ctx, label, path);
      } else if (ctl.kind === "bindingfield") {
        bindingFieldControl(ctx, label, path);
      } else {
        field(ctx, label, path, "input");
      }
    } finally {
      ctx.panel = prev;
    }
  });
}
function sectionFor(ctx, key, title) {
  var el = ctx.panel.querySelector('[data-wb-section="' + key + '"]');
  if (el) return el;
  var d = document.createElement("details");
  d.className = "wb-inspector-group";
  d.dataset.wbSection = key;
  var s = document.createElement("summary");
  s.className = "wb-inspector-section";
  s.textContent = title;
  d.appendChild(s);
  ctx.panel.appendChild(d);
  return d;
}
function into(ctx, target, fn) {
  var prev = ctx.panel;
  ctx.panel = target;
  try {
    fn(ctx);
  } finally {
    ctx.panel = prev;
  }
}
function pruneInspectorSections(panel) {
  panel.querySelectorAll("[data-wb-section]").forEach(function(section) {
    var hasContent = false;
    Array.prototype.forEach.call(section.children, function(child) {
      if (child.tagName !== "SUMMARY") hasContent = true;
    });
    if (!hasContent) section.remove();
  });
}
function flattenSoleSection(panel) {
  var sections = panel.querySelectorAll("[data-wb-section]");
  sections.forEach(function(section) {
    section.classList.remove("is-static");
    var head = section.querySelector("summary");
    if (head) head.removeAttribute("tabindex");
  });
  if (sections.length !== 1) return;
  var sole = sections[0];
  sole.classList.add("is-static");
  sole.open = true;
  var summary = sole.querySelector("summary");
  if (summary) summary.tabIndex = -1;
}
function containerSizeFields(ctx, serverFields) {
  var group = sectionFor(ctx, "layout", "布局");
  var oldCap = group.querySelector("[data-wb-size-caption]");
  if (oldCap) oldCap.remove();
  var width = group.querySelector('[data-wb-slot="box.maxWidth"]');
  var minH = group.querySelector('[data-wb-slot="box.minHeight"]');
  if (!width && !minH) return;
  var cap = document.createElement("div");
  cap.className = "wb-inspector-caption";
  cap.dataset.wbSizeCaption = "";
  cap.textContent = "尺寸";
  var anchor = null;
  serverFields.forEach(function(field2) {
    if (!anchor && group.contains(field2) && field2 !== width && field2 !== minH) anchor = field2;
  });
  group.insertBefore(cap, anchor);
  if (width) group.insertBefore(width, anchor);
  if (minH) group.insertBefore(minH, anchor);
}
function renderInspectorExtras(ctx) {
  if (ctx.self.tab === "style") {
    if (ctx.node.type === "core.container") containerBackgroundPanel(ctx);
    if (ctx.node.type === "core.divider") into(ctx, sectionFor(ctx, "style", "基础"), dividerInsetStyle);
    if (ctx.node.type === "core.heading" || ctx.node.type === "core.text") {
      into(ctx, sectionFor(ctx, "style", "基础"), function() {
        typographyPanel(ctx, "props.typography");
      });
    }
  } else if (ctx.self.tab === "motion") {
    into(ctx, sectionFor(ctx, "motion", "动效与交互"), interactionPanel);
  } else if (ctx.self.tab === "layout") {
    if (ctx.node.type === "core.container") {
      var group = sectionFor(ctx, "layout", "布局");
      var fields = Array.from(group.children).filter(function(child) {
        return child.tagName !== "SUMMARY";
      });
      into(ctx, group, containerLayout);
      fields.forEach(function(child) {
        group.appendChild(child);
      });
      containerSizeFields(ctx, fields);
    }
  } else if (ctx.self.tab === "content") {
    into(ctx, sectionFor(ctx, "content", "内容"), function() {
      if (ctx.node.type === "core.divider") dividerInset(ctx);
      if (ctx.node.type === "core.slider") sliderPanel(ctx);
      if (ctx.node.type === "core.list") listPanel(ctx);
      if (ctx.node.type === "core.infobox") infoboxPanel(ctx);
      if (ctx.node.type === "core.faq") faqPanel(ctx);
      if (ctx.node.type === "core.table") tablePanel(ctx);
      if (ctx.node.type === "core.form") formPanel(ctx);
      if (ctx.node.type === "core.social_buttons") socialPanel(ctx);
      if (ctx.node.type === "core.nav") navPanel(ctx);
      bindRepeaterPanel(ctx);
      if (ctx.node.type === "core.marquee") marqueePanel(ctx);
      var extras = getHostExtras();
      if (extras.inspectorExtras) extras.inspectorExtras(ctx);
      if (ctx.node.type === "core.gallery") {
        heading(ctx, "图片列表");
        galleryItemsPanel(ctx, "props.items");
        if (get(ctx, "props.mode") === "carousel") carouselFirstEagerControl(ctx);
      }
    });
  }
  ctx.panel.querySelectorAll("[data-wb-section]").forEach(function(section, index) {
    if (index === 0 || ctx.self.tab === "motion") section.open = true;
  });
  if (ctx.self.tab !== "content") return;
  var nameWrap = document.createElement("div");
  nameWrap.className = "wb-field";
  var nameLabel = document.createElement("label");
  nameLabel.textContent = "元素名称";
  var nameInput = document.createElement("input");
  nameInput.value = ctx.node.name || "";
  nameInput.setAttribute("aria-label", "元素名称");
  nameInput.addEventListener("change", function() {
    commit(ctx, "name", nameInput.value);
    ctx.self.showEditPanel();
  });
  nameWrap.append(nameLabel, nameInput);
  ctx.panel.prepend(nameWrap);
  var actions = document.createElement("div");
  actions.className = "wb-inspector-actions";
  var locked = !!ctx.node.locked;
  var actionPairs = [
    ["创建副本", ctx.self.duplicate.bind(ctx.self)],
    ["复制样式", ctx.self.copyStyle.bind(ctx.self)],
    ["粘贴样式", ctx.self.pasteStyle.bind(ctx.self)],
    // 隐藏也在编辑期生效，锁定后允许切换（与解锁同属「标记」而非「内容」）。
    [ctx.node.hidden ? "显示元素" : "隐藏元素", function() {
      ctx.self.toggleHidden(ctx.node.id);
      ctx.self.syncInspector();
    }],
    [locked ? "解锁元素" : "锁定元素", function() {
      ctx.self.toggleLocked(ctx.node.id);
      ctx.self.syncInspector();
    }],
    ["删除元素", ctx.self.deleteSelected.bind(ctx.self), locked]
  ];
  actionPairs.forEach(function(pair) {
    var button = document.createElement("button");
    button.type = "button";
    button.className = "wb-btn wb-btn-secondary wb-btn-sm";
    button.textContent = pair[0];
    button.disabled = !!pair[2];
    if (pair[2]) button.title = "先解锁元素";
    button.addEventListener("click", pair[1]);
    actions.appendChild(button);
  });
  ctx.panel.appendChild(actions);
}
export {
  containerBackgroundPanel,
  containerLayout,
  dividerInset,
  dividerInsetStyle,
  fillInspectorSlots,
  flattenSoleSection,
  interactionPanel,
  into,
  isPlainTextMode,
  modeAfter,
  pruneInspectorSections,
  renderInspectorExtras,
  schemaField,
  sectionFor,
  sliderPanel
};
