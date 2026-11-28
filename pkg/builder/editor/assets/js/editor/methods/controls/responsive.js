// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import { effective, effectiveWithSource } from "../../geometry.js";
import { get, commit, segmentFriendly } from "./base.js";
import { normalizeAssetURL } from "../../core.js";
function currentDevice(ctx) {
  return ctx.self.device || "desktop";
}
function readResponsive(ctx, path, device) {
  var cur = get(ctx, path);
  if (typeof cur === "string") return device === "desktop" ? cur.trim() : "";
  if (cur && typeof cur === "object") {
    var v = cur[device];
    return v == null ? "" : String(v).trim();
  }
  return "";
}
function writeResponsive(ctx, path, device, value) {
  var cur = get(ctx, path);
  var obj = {};
  if (typeof cur === "string") {
    if (cur !== "") obj.desktop = cur;
  } else if (cur && typeof cur === "object") {
    ["desktop", "tablet", "mobile"].forEach(function(d) {
      var v = cur[d];
      if (v != null && v !== "") obj[d] = v;
    });
  }
  if (value === "") delete obj[device];
  else obj[device] = value;
  commit(ctx, path, obj);
}
function writeResponsiveNumber(ctx, path, device, value) {
  var cur = get(ctx, path);
  var obj = {};
  if (cur && typeof cur === "object") {
    ["desktop", "tablet", "mobile"].forEach(function(d) {
      var v = cur[d];
      if (v != null && v !== "") obj[d] = v;
    });
  }
  if (value == null) delete obj[device];
  else obj[device] = value;
  commit(ctx, path, obj);
}
var DEVICE_ICON = { desktop: "monitor", tablet: "tablet", mobile: "smartphone" };
var DEVICE_TEXT = { desktop: "桌", tablet: "平", mobile: "手" };
var DEVICE_LABEL = { desktop: "桌面", tablet: "平板", mobile: "手机" };
function deviceIcon(d) {
  var span = document.createElement("span");
  span.className = "wb-device-icon";
  if (window.WPIcons && typeof window.WPIcons.svg === "function") {
    try {
      span.innerHTML = window.WPIcons.svg(DEVICE_ICON[d]);
    } catch (e) {
    }
  }
  if (!span.firstChild) span.textContent = DEVICE_TEXT[d];
  return span;
}
function deviceSwitcher(ctx, opts) {
  var options = opts || {};
  var current = currentDevice(ctx);
  var box = document.createElement("div");
  box.className = "wb-device-switcher";
  ["desktop", "tablet", "mobile"].forEach(function(d) {
    var btn = document.createElement("button");
    btn.type = "button";
    btn.className = "wb-device-btn" + (d === current ? " is-active" : "");
    btn.dataset.device = d;
    btn.setAttribute("aria-label", DEVICE_LABEL[d]);
    btn.title = DEVICE_LABEL[d];
    btn.setAttribute("aria-pressed", d === current ? "true" : "false");
    if (options.hasValue && options.hasValue(d)) btn.classList.add("has-val");
    btn.appendChild(deviceIcon(d));
    btn.addEventListener("click", function() {
      ctx.self.setDevice(d);
    });
    box.appendChild(btn);
  });
  if (options.onReset && current !== "desktop" && options.hasValue && options.hasValue(current)) {
    var reset = document.createElement("button");
    reset.type = "button";
    reset.className = "wb-device-reset";
    reset.textContent = "继承";
    reset.setAttribute("aria-label", "恢复继承值");
    reset.addEventListener("click", function() {
      options.onReset();
    });
    box.appendChild(reset);
  }
  return box;
}
function fieldHead(ctx, label, switcher) {
  var head = document.createElement("div");
  head.className = "wb-field-head";
  var caption = document.createElement("label");
  caption.textContent = label;
  head.appendChild(caption);
  if (switcher) head.appendChild(switcher);
  return head;
}
function parseSize(raw) {
  var m = String(raw || "").trim().match(/^(-?[0-9.]+)\s*([a-z%]+)?$/i);
  if (!m) return { num: String(raw || "").trim(), unit: "", numeric: false };
  return { num: m[1], unit: (m[2] || "").toLowerCase(), numeric: true };
}
function unitChoices(currentUnit) {
  var list = ["px", "%", "em", "rem", "vw", "vh"];
  if (currentUnit && list.indexOf(currentUnit) < 0) list.push(currentUnit);
  return list;
}
function sizeRange(key, unit, ctl) {
  if (ctl.max && ctl.max > 0 && ctl.max > (ctl.min || 0)) {
    return { min: ctl.min || 0, max: ctl.max, step: ctl.step && ctl.step > 0 ? ctl.step : 1 };
  }
  var k = String(key || "").toLowerCase();
  if (k.indexOf("letterspacing") >= 0) return { min: -10, max: 50, step: 1 };
  if (k.indexOf("lineheight") >= 0) return { min: 0, max: 5, step: 0.1 };
  if (k.indexOf("fontsize") >= 0) return { min: 0, max: 120, step: 1 };
  if (k.indexOf("radius") >= 0) return { min: 0, max: 100, step: 1 };
  if (k.indexOf("shadow") >= 0 || /(^|\.)(top|right|bottom|left)$/.test(k)) return { min: -200, max: 200, step: 1 };
  if (unit === "%") return { min: 0, max: 100, step: 1 };
  if (unit === "em" || unit === "rem") return { min: 0, max: 50, step: 1 };
  if (unit === "vw" || unit === "vh") return { min: 0, max: 100, step: 1 };
  if (!unit) return { min: 0, max: 10, step: 0.1 };
  return { min: 0, max: 1200, step: 1 };
}
function buildSizeField(ctx, label, ctl, io, switcher) {
  var wrap = document.createElement("div");
  wrap.className = "wb-field";
  var own = io.read(io.device);
  var inf = ctl.key.startsWith("advanced.") ? effectiveWithSource(get(ctx, "props." + ctl.key), io.device) : { value: "", source: "" };
  var inherited = inf.value;
  var parsed = parseSize(own || inherited);
  if (!own && inherited) {
    wrap.dataset.inherited = "true";
    if (inf.source) wrap.dataset.inheritedFrom = inf.source;
    wrap.title = inf.source ? "继承自" + DEVICE_LABEL[inf.source] + "：" + inherited : "继承值：" + inherited;
  }
  var filled = parsed.num !== "";
  var emptyLabel = ctl.kind === "rsize" ? "自动" : "默认";
  var units = unitChoices(parsed.unit);
  if (parsed.numeric && parsed.num !== "" && parsed.unit === "") units.unshift("");
  var unitSel = document.createElement("select");
  unitSel.className = "wb-unit-select";
  unitSel.setAttribute("data-wb-native", "");
  unitSel.setAttribute("aria-label", "单位");
  units.forEach(function(u) {
    var o = document.createElement("option");
    o.value = u;
    o.textContent = u || "无单位";
    unitSel.appendChild(o);
  });
  unitSel.value = parsed.unit && units.indexOf(parsed.unit) >= 0 ? parsed.unit : parsed.numeric && parsed.num !== "" ? units[0] : "px";
  var head = fieldHead(ctx, label, switcher);
  head.appendChild(unitSel);
  if (!own && inherited && inf.source) {
    var note = document.createElement("span");
    note.className = "wb-inherit-note";
    note.textContent = "继承自" + DEVICE_LABEL[inf.source];
    note.title = wrap.title;
    head.appendChild(note);
  }
  wrap.appendChild(head);
  var range = sizeRange(ctl.key, unitSel.value, ctl);
  var slider = document.createElement("input");
  slider.type = "range";
  slider.className = "wb-range";
  slider.min = String(range.min);
  slider.max = String(range.max);
  slider.step = String(range.step);
  slider.setAttribute("aria-label", label);
  var input = document.createElement("input");
  input.type = "text";
  input.className = "wb-size-value";
  input.value = parsed.num;
  input.setAttribute("aria-label", label);
  input.title = "留空 = " + emptyLabel;
  slider.title = input.title;
  function clampSlider(n) {
    return Math.min(range.max, Math.max(range.min, n));
  }
  function safePos() {
    var raw = input.value.trim();
    var n = Number(raw);
    if (raw !== "" && isFinite(n)) return clampSlider(n);
    var mid = range.min < 0 ? 0 : range.min + (range.max - range.min) * 0.3;
    return clampSlider(Number((Math.round(mid / range.step) * range.step).toFixed(2)));
  }
  function setFilled(v) {
    filled = v;
    wrap.classList.toggle("is-auto", !v);
    input.placeholder = v ? "" : emptyLabel;
  }
  slider.value = String(safePos());
  setFilled(filled);
  function write(v) {
    io.write(io.device, v);
  }
  var timer = null;
  function commitDebounced(v) {
    if (timer) {
      clearTimeout(timer);
      timer = null;
    }
    timer = setTimeout(function() {
      timer = null;
      write(v);
    }, 120);
  }
  slider.addEventListener("input", function() {
    input.value = slider.value;
    setFilled(true);
    commitDebounced(slider.value + unitSel.value);
  });
  slider.addEventListener("change", function() {
    if (timer) {
      clearTimeout(timer);
      timer = null;
    }
    input.value = slider.value;
    setFilled(true);
    write(slider.value + unitSel.value);
  });
  input.addEventListener("change", function() {
    var v = input.value.trim();
    if (v === "") {
      write("");
      setFilled(false);
      slider.value = String(safePos());
      return;
    }
    var typed = v.match(/^(-?[0-9.]+)\s*([a-z%]+)$/i);
    if (typed) {
      var unit = typed[2].toLowerCase();
      if (units.indexOf(unit) >= 0) unitSel.value = unit;
      v = typed[1];
      input.value = v;
    }
    if (/^-?[0-9.]+$/.test(v)) {
      write(v + unitSel.value);
      slider.value = String(safePos());
      setFilled(true);
      return;
    }
    write(v);
    setFilled(true);
  });
  unitSel.addEventListener("change", function() {
    var v = input.value.trim();
    if (v !== "" && /^-?[0-9.]+$/.test(v)) {
      write(v + unitSel.value);
      setFilled(true);
    }
  });
  var row = document.createElement("div");
  row.className = "wb-size-row";
  row.appendChild(slider);
  row.appendChild(input);
  wrap.appendChild(row);
  ctx.panel.appendChild(wrap);
}
function responsiveSizeControl(ctx, label, path, ctl, beforeWrite) {
  var device = currentDevice(ctx);
  var hasValue = function(d) {
    return readResponsive(ctx, path, d) !== "";
  };
  var switcher = deviceSwitcher(ctx, {
    hasValue,
    onReset: function() {
      writeResponsive(ctx, path, device, "");
      if (ctx.self.syncInspector) ctx.self.syncInspector();
    }
  });
  buildSizeField(ctx, label, ctl, {
    device,
    read: function(d) {
      return readResponsive(ctx, path, d);
    },
    write: function(d, value) {
      if (beforeWrite) beforeWrite(d, value);
      writeResponsive(ctx, path, d, value);
    }
  }, switcher);
}
function responsiveNumberField(ctx, label, path, opts) {
  var min = opts.min == null ? 1 : opts.min;
  var max = opts.max == null ? 12 : opts.max;
  var step = opts.step == null ? 1 : opts.step;
  var device = currentDevice(ctx);
  var raw = readResponsive(ctx, path, device);
  var cur = raw === "" ? "" : Number(raw);
  var wrap = document.createElement("div");
  wrap.className = "wb-field";
  wrap.appendChild(fieldHead(ctx, label, deviceSwitcher(ctx, {
    hasValue: function(d) {
      return readResponsive(ctx, path, d) !== "";
    },
    // 整数三端不能写空串：清除即删掉该端键。
    onReset: function() {
      writeResponsiveNumber(ctx, path, device, null);
      if (ctx.self.syncInspector) ctx.self.syncInspector();
    }
  })));
  var slider = document.createElement("input");
  slider.type = "range";
  slider.className = "wb-range";
  slider.min = String(min);
  slider.max = String(max);
  slider.step = String(step);
  slider.setAttribute("aria-label", label);
  slider.value = String(cur === "" || !isFinite(cur) ? min : Math.min(max, Math.max(min, cur)));
  var input = document.createElement("input");
  input.type = "number";
  input.className = "wb-size-value";
  input.min = String(min);
  input.max = String(max);
  input.step = String(step);
  input.value = cur === "" || !isFinite(cur) ? "" : String(cur);
  input.setAttribute("aria-label", label);
  var timer = null;
  function write(v) {
    writeResponsiveNumber(ctx, path, device, v);
  }
  function flush(v, delay) {
    if (timer) {
      clearTimeout(timer);
      timer = null;
    }
    timer = setTimeout(function() {
      timer = null;
      write(v);
    }, delay);
  }
  slider.addEventListener("input", function() {
    var n = Number(slider.value);
    input.value = slider.value;
    flush(n, 120);
  });
  slider.addEventListener("change", function() {
    if (timer) {
      clearTimeout(timer);
      timer = null;
    }
    write(Number(slider.value));
  });
  input.addEventListener("change", function() {
    if (input.value === "") {
      writeResponsiveNumber(ctx, path, device, null);
      return;
    }
    var n = Number(input.value);
    if (!isFinite(n)) return;
    var clamped = Math.min(max, Math.max(min, n));
    slider.value = String(clamped);
    write(clamped);
  });
  var row = document.createElement("div");
  row.className = "wb-size-row";
  row.appendChild(slider);
  row.appendChild(input);
  wrap.appendChild(row);
  ctx.panel.appendChild(wrap);
}
function responsiveSegmentField(ctx, label, path, choices, after) {
  var device = currentDevice(ctx);
  var list = choices.slice();
  var inherit = device !== "desktop" && !list.some(function(c) {
    return c[0] === "";
  });
  if (inherit) list.unshift(["", "继承"]);
  if (!segmentFriendly(list)) {
    responsiveSelectField(ctx, label, path, list);
    return;
  }
  var wrap = document.createElement("div");
  wrap.className = "wb-field wb-field-seg";
  wrap.appendChild(fieldHead(ctx, label, deviceSwitcher(ctx, {
    hasValue: function(d) {
      return readResponsive(ctx, path, d) !== "";
    },
    onReset: function() {
      writeResponsive(ctx, path, device, "");
      if (ctx.self.syncInspector) ctx.self.syncInspector();
    }
  })));
  var seg = document.createElement("div");
  seg.className = "wb-seg";
  var current = readResponsive(ctx, path, device);
  var buttons = [];
  list.forEach(function(ch) {
    var b = document.createElement("button");
    b.type = "button";
    b.className = "wb-seg-btn";
    b.textContent = ch[1];
    b.title = ch[0];
    if (ch[0] === current) b.classList.add("is-active");
    b.addEventListener("click", function() {
      writeResponsive(ctx, path, device, ch[0]);
      buttons.forEach(function(x) {
        x.classList.toggle("is-active", x === b);
      });
      if (after) after();
    });
    buttons.push(b);
    seg.appendChild(b);
  });
  wrap.appendChild(seg);
  ctx.panel.appendChild(wrap);
}
function responsiveSelectField(ctx, label, path, options) {
  var device = currentDevice(ctx);
  var wrap = document.createElement("div");
  wrap.className = "wb-field";
  wrap.appendChild(fieldHead(ctx, label, deviceSwitcher(ctx, {
    hasValue: function(d) {
      return readResponsive(ctx, path, d) !== "";
    },
    onReset: function() {
      writeResponsive(ctx, path, device, "");
      if (ctx.self.syncInspector) ctx.self.syncInspector();
    }
  })));
  wrap.appendChild(window.WBUI.select.create(options, path.startsWith("props.advanced.") ? effective(get(ctx, path), device) : readResponsive(ctx, path, device), {
    key: path,
    label,
    onChange: function(v) {
      writeResponsive(ctx, path, device, v);
    }
  }).root);
  ctx.panel.appendChild(wrap);
}
function responsiveMediaField(ctx, label, path) {
  var device = currentDevice(ctx);
  var wrap = document.createElement("div");
  wrap.className = "wb-field wb-field-media";
  wrap.appendChild(fieldHead(ctx, label, deviceSwitcher(ctx, {
    hasValue: function(d) {
      return readResponsive(ctx, path, d) !== "";
    },
    onReset: function() {
      writeResponsive(ctx, path, device, "");
      if (ctx.self.syncInspector) ctx.self.syncInspector();
    }
  })));
  var current = readResponsive(ctx, path, device);
  var header = document.createElement("div");
  header.className = "wb-media-header";
  var box = document.createElement("button");
  box.type = "button";
  box.className = "wb-media-field";
  box.setAttribute("aria-label", "从媒体库选择：" + label);
  var img = document.createElement("img");
  img.alt = "";
  box.appendChild(img);
  var info = document.createElement("div");
  info.className = "wb-media-info";
  var name = document.createElement("span");
  name.className = "wb-media-name";
  var row = document.createElement("div");
  row.className = "wb-media-row";
  var pick = document.createElement("button");
  pick.type = "button";
  pick.className = "wb-btn wb-btn-secondary wb-btn-sm";
  pick.textContent = "媒体库";
  var clear = document.createElement("button");
  clear.type = "button";
  clear.className = "wb-btn wb-btn-ghost wb-btn-sm";
  clear.textContent = "清除";
  row.appendChild(pick);
  row.appendChild(clear);
  info.appendChild(name);
  info.appendChild(row);
  header.appendChild(box);
  header.appendChild(info);
  wrap.appendChild(header);
  var ext = document.createElement("input");
  ext.type = "url";
  ext.placeholder = "完整媒体地址（https://…）";
  ext.setAttribute("aria-label", label + "完整地址");
  ext.value = current;
  wrap.appendChild(ext);
  function preview(url) {
    var src = normalizeAssetURL(url) || url;
    if (src) {
      img.src = src;
      img.classList.remove("is-empty");
      box.classList.add("has-image");
    } else {
      img.removeAttribute("src");
      img.classList.add("is-empty");
      box.classList.remove("has-image");
    }
    var filename = "";
    try {
      filename = decodeURIComponent(new URL(url).pathname.split("/").pop() || "");
    } catch (e) {
    }
    name.textContent = filename || "尚未选择媒体";
    name.title = url || "";
    clear.disabled = !url;
  }
  function apply(url) {
    writeResponsive(ctx, path, device, url);
    ext.value = url;
    preview(url);
  }
  function choose() {
    ctx.self.openMediaPicker(function(url) {
      apply(url);
    });
  }
  box.addEventListener("click", choose);
  pick.addEventListener("click", choose);
  clear.addEventListener("click", function() {
    apply("");
  });
  ext.addEventListener("change", function() {
    apply(ext.value.trim());
  });
  preview(current);
  ctx.panel.appendChild(wrap);
}
function readResponsiveList(ctx, path, device) {
  var cur = get(ctx, path);
  if (Array.isArray(cur)) return device === "desktop" ? cur : [];
  if (cur && typeof cur === "object") {
    var v = cur[device];
    return Array.isArray(v) ? v : [];
  }
  return [];
}
function writeResponsiveList(ctx, path, device, list) {
  var cur = get(ctx, path);
  var obj = {};
  if (Array.isArray(cur)) {
    if (cur.length) obj.desktop = cur;
  } else if (cur && typeof cur === "object") {
    ["desktop", "tablet", "mobile"].forEach(function(d) {
      var v = cur[d];
      if (Array.isArray(v) && v.length) obj[d] = v;
    });
  }
  if (list.length) obj[device] = list;
  else delete obj[device];
  commit(ctx, path, obj);
}
function responsiveMediaListField(ctx, label, path) {
  var device = currentDevice(ctx);
  var wrap = document.createElement("div");
  wrap.className = "wb-field";
  wrap.appendChild(fieldHead(ctx, label, deviceSwitcher(ctx, {
    hasValue: function(d) {
      return readResponsiveList(ctx, path, d).length > 0;
    },
    onReset: function() {
      writeResponsiveList(ctx, path, device, []);
      if (ctx.self.syncInspector) ctx.self.syncInspector();
    }
  })));
  var list = readResponsiveList(ctx, path, device);
  var box = document.createElement("div");
  box.className = "wb-medialist";
  list.forEach(function(url, idx) {
    var row = document.createElement("div");
    row.className = "wb-medialist-row";
    var thumb = document.createElement("img");
    thumb.className = "wb-medialist-thumb";
    thumb.alt = "";
    thumb.src = normalizeAssetURL(url) || url;
    var del = document.createElement("button");
    del.type = "button";
    del.className = "wb-btn wb-btn-ghost wb-btn-sm";
    del.textContent = "移除";
    del.addEventListener("click", function() {
      var next = readResponsiveList(ctx, path, device).slice();
      next.splice(idx, 1);
      writeResponsiveList(ctx, path, device, next);
      if (ctx.self.syncInspector) ctx.self.syncInspector();
    });
    row.appendChild(thumb);
    row.appendChild(del);
    box.appendChild(row);
  });
  var add = document.createElement("button");
  add.type = "button";
  add.className = "wb-btn wb-btn-secondary wb-btn-sm";
  add.textContent = "+ 添加图片";
  add.addEventListener("click", function() {
    ctx.self.openMediaPicker(function(url) {
      var next = readResponsiveList(ctx, path, device).slice();
      next.push(url);
      writeResponsiveList(ctx, path, device, next);
      if (ctx.self.syncInspector) ctx.self.syncInspector();
    });
  });
  box.appendChild(add);
  wrap.appendChild(box);
  ctx.panel.appendChild(wrap);
}
export {
  buildSizeField,
  currentDevice,
  deviceSwitcher,
  fieldHead,
  parseSize,
  readResponsive,
  readResponsiveList,
  responsiveMediaField,
  responsiveMediaListField,
  responsiveNumberField,
  responsiveSegmentField,
  responsiveSelectField,
  responsiveSizeControl,
  sizeRange,
  unitChoices,
  writeResponsive,
  writeResponsiveList,
  writeResponsiveNumber
};
