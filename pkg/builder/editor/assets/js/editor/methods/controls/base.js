// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import { geometryField, commitGeometryEdit } from "../../geometry-inspector.js";
import { wbColorPicker, optionLabel } from "../../core.js";
import { createMediaField } from "./media-field.js";
function get(ctx, path) {
  return path.split(".").reduce(function(value, key) {
    if (value == null) {
      return void 0;
    }
    return value[key];
  }, ctx.self?.findNode?.(ctx.node.id) || ctx.node);
}
function set(ctx, path, value) {
  var parts = path.split(".");
  var target = ctx.node;
  for (var i = 0; i < parts.length - 1; i++) {
    if (!target[parts[i]]) {
      target[parts[i]] = {};
    }
    target = target[parts[i]];
  }
  target[parts[parts.length - 1]] = value;
}
function fieldContract(node, path, value) {
  var raw = value == null ? "" : String(value).trim();
  if (!raw) return { error: "" };
  var field2 = path.replace(/^props\./, "");
  if (/(^|\.)(src|bgImage|bgVideoPoster|url|link)(\.|$)/.test(field2)) {
    if (/[\s"'<>`;]/.test(raw)) return { error: "地址不能含空格或引号，请检查粘贴内容" };
    if (/^(javascript|data|vbscript):/i.test(raw)) return { error: "不支持该协议，请使用 http(s) 地址或站内路径" };
  }
  if (node.type === "core.button" && field2 === "value") {
    var action = String((node.props || {})["action"] || "");
    if (action === "internal" && /^https?:\/\//i.test(raw)) {
      return { error: "站内链接需以 / 开头；外链请先把「点击动作」切成「外链」" };
    }
    if ((action === "anchor" || action === "modal") && raw.charAt(0) === "#") {
      var id = raw.replace(/^#+/, "");
      if (/^[A-Za-z][A-Za-z0-9_-]{0,63}$/.test(id)) return { error: "", normalized: id };
      return { error: "锚点/弹窗只填元素 ID（字母开头，不含 #）" };
    }
  }
  return { error: "" };
}
function fieldContractError(node, path, value) {
  return fieldContract(node, path, value).error;
}
function fieldElement(ctx, path) {
  var key = path.replace(/"/g, "").replace(/^props\./, "");
  return ctx.panel.querySelector('[data-wb-path="' + key + '"]');
}
function showFieldError(ctx, path, text) {
  var key = path.replace(/"/g, "");
  var el = fieldElement(ctx, path);
  var wrap = el && el.closest ? el.closest(".wb-field") : null;
  if (!wrap) {
    wrap = ctx.panel.querySelector('[data-wb-field-error="' + key + '"]');
  }
  if (!wrap) {
    wrap = ctx.panel;
  }
  var old = wrap.querySelector('.wb-field-error[data-wb-field-error="' + key + '"]');
  if (!old) {
    old = document.createElement("p");
    old.className = "wb-field-error";
    old.setAttribute("role", "alert");
    old.setAttribute("data-wb-field-error", key);
    old.style.cssText = "margin:6px 0 0;font-size:12px;line-height:1.5;color:var(--sky-c-danger,#c0392b)";
    wrap.appendChild(old);
  }
  old.textContent = text;
}
function clearFieldError(ctx, path) {
  var key = path.replace(/"/g, "");
  var found = ctx.panel.querySelectorAll?.('.wb-field-error[data-wb-field-error="' + key + '"]');
  found?.forEach(function(el) {
    el.remove();
  });
}
function commit(ctx, path, value, after) {
  if (ctx.self.findNode && !ctx.self.findNode(ctx.node.id)) {
    return;
  }
  if (ctx.node.locked && path !== "name" && path !== "locked" && path !== "hidden") {
    return;
  }
  var contract = fieldContract(ctx.node, path, value);
  if (contract.error) {
    showFieldError(ctx, path, contract.error);
    return;
  }
  clearFieldError(ctx, path);
  if (contract.normalized !== void 0) value = contract.normalized;
  if (geometryField(path)) {
    void commitGeometryEdit(ctx.self, ctx.node, { [path]: value }, (node, proxy) => {
      if (after) after({ ...ctx, node, self: proxy }, value);
      proxy.applyLinkedFields?.(path);
    });
    return;
  }
  var prev = get(ctx, path);
  if (JSON.stringify(prev) === JSON.stringify(value)) {
    return;
  }
  ctx.self.snapshot();
  set(ctx, path, value);
  if (after) {
    after(ctx, value);
  }
  var linked = ctx.self.applyLinkedFields ? ctx.self.applyLinkedFields(path) : false;
  ctx.self.renderTree();
  ctx.self.renderUI();
  var nid = ctx.node && ctx.node.id ? ctx.node.id : "";
  if (nid) {
    ctx.self.patchCanvas(nid);
  } else {
    ctx.self.refreshCanvas();
  }
  if (linked && ctx.self.syncInspector) {
    ctx.self.syncInspector();
  } else if (ctx.self.refreshFieldHints) {
    ctx.self.refreshFieldHints();
  }
}
function iconInto(el, name, fallback) {
  function draw() {
    if (window.WPIcons && window.WPIcons.names.indexOf(name) >= 0) {
      el.innerHTML = window.WPIcons.svg(name);
      return;
    }
    el.textContent = fallback;
  }
  if (window.WPIcons) {
    draw();
    return;
  }
  var ensure = window.WBUI && window.WBUI.ensureIcons;
  if (ensure) {
    ensure().then(draw, draw);
    return;
  }
  draw();
}
function heading(ctx, text) {
  var h = document.createElement("h3");
  h.className = "wb-inspector-section";
  h.textContent = text;
  ctx.panel.appendChild(h);
}
var SEGMENT_CHIPS_MAX = 5;
var SEGMENT_WIDTH_MAX = 40;
function segmentChipWidth(text) {
  var width = 3;
  Array.from(text).forEach(function(ch) {
    width += ch.charCodeAt(0) > 127 ? 2 : 1;
  });
  return width;
}
function segmentFriendly(choices) {
  if (choices.length < 2) return false;
  var hasEmpty = choices.some(function(ch) {
    return ch[0] === "";
  });
  if (choices.length + (hasEmpty ? 0 : 1) > SEGMENT_CHIPS_MAX) return false;
  var seen = {};
  var width = hasEmpty ? 0 : segmentChipWidth("（默认）");
  for (var i = 0; i < choices.length; i++) {
    var text = String(choices[i][1] || "").trim();
    if (!text || seen[text]) return false;
    seen[text] = true;
    width += segmentChipWidth(text);
  }
  return width <= SEGMENT_WIDTH_MAX;
}
function field(ctx, label, path, kind, choices, after, extra) {
  if (kind === "input" && /\.(src|bgImage)$/.test(path)) {
    createMediaField(ctx, label, path, get(ctx, path), function(url) {
      commit(ctx, path, url, after);
    });
    return;
  }
  var segAuto = false;
  if (kind === "select" && choices && segmentFriendly(choices)) {
    kind = "segment";
    segAuto = true;
  }
  var wrap = document.createElement("div");
  wrap.className = "wb-field";
  if (kind === "segment") {
    var seg = document.createElement("div");
    seg.className = "wb-seg";
    var current = get(ctx, path) == null ? "" : String(get(ctx, path));
    var segBtns = [];
    var chips = (choices || []).slice();
    if (segAuto && !chips.some(function(ch) {
      return ch[0] === "";
    })) chips.unshift(["", "（默认）"]);
    chips.forEach(function(ch) {
      var b = document.createElement("button");
      b.type = "button";
      b.className = "wb-seg-btn";
      b.textContent = ch[1];
      b.title = String(ch[0]);
      if (ch[0] === current || !current && ch[2]) b.classList.add("is-active");
      b.addEventListener("click", function() {
        commit(ctx, path, ch[0], after);
        segBtns.forEach(function(x) {
          x.classList.toggle("is-active", x === b);
        });
      });
      segBtns.push(b);
      seg.appendChild(b);
    });
    var cap = document.createElement("label");
    cap.textContent = label;
    wrap.appendChild(cap);
    wrap.appendChild(seg);
    ctx.panel.appendChild(wrap);
    return;
  }
  var caption = document.createElement("label");
  caption.textContent = label;
  wrap.appendChild(caption);
  if (kind === "select") {
    var pairs = (choices || []).map(function(ch) {
      return [ch[0], ch[1]];
    });
    wrap.appendChild(window.WBUI.select.create(pairs, get(ctx, path) == null ? "" : String(get(ctx, path)), {
      key: path,
      label,
      onChange: function(v) {
        commit(ctx, path, extra && extra.number ? Number(v) : v, after);
      }
    }).root);
    ctx.panel.appendChild(wrap);
    return;
  }
  var colorKeyMatch = path.match(/\.(color|bgColor|borderColor|titleColor|border|bg|fill)$/i) || /^props\.(color|bgColor|background|bg|border|fill)$/.test(path);
  if (kind === "input" && colorKeyMatch) {
    var cpTimer2 = null;
    wrap.appendChild(wbColorPicker({
      value: get(ctx, path) == null ? "" : String(get(ctx, path)),
      onInput: function(v, final) {
        if (cpTimer2) {
          clearTimeout(cpTimer2);
          cpTimer2 = null;
        }
        if (final) {
          commit(ctx, path, v, after);
          return;
        }
        cpTimer2 = setTimeout(function() {
          cpTimer2 = null;
          commit(ctx, path, v, after);
        }, 150);
      }
    }));
    ctx.panel.appendChild(wrap);
    return;
  }
  var input = document.createElement(kind === "textarea" ? "textarea" : "input");
  if (kind === "textarea") {
    input.rows = 4;
  }
  var numeric = input;
  if (kind === "number") {
    numeric.type = "number";
  }
  if (extra) {
    if (extra.min !== void 0) numeric.min = String(extra.min);
    if (extra.max !== void 0) numeric.max = String(extra.max);
    if (extra.step !== void 0) numeric.step = String(extra.step);
  }
  if (extra && extra.placeholder) input.placeholder = extra.placeholder;
  input.value = get(ctx, path) == null ? "" : String(get(ctx, path));
  var clampValue = function() {
    var raw = input.value;
    if (kind !== "number") {
      return raw;
    }
    if (raw === "") {
      return "";
    }
    var n = Number(raw);
    if (!isFinite(n)) {
      return "";
    }
    if (extra) {
      if (extra.min !== void 0 && n < extra.min) {
        n = extra.min;
      }
      if (extra.max !== void 0 && n > extra.max) {
        n = extra.max;
      }
    }
    return n;
  };
  var commitNumber = function(value) {
    var before = get(ctx, path);
    var same = value === "" ? before == null || before === "" : Number(before) === Number(value);
    if (kind === "number" && value !== "") {
      input.value = String(value);
    }
    if (same) {
      return;
    }
    commit(ctx, path, value, after);
  };
  input.addEventListener("change", function() {
    commitNumber(clampValue());
  });
  if (kind === "number" && extra && extra.range && extra.min !== void 0 && extra.max !== void 0) {
    var slider = document.createElement("input");
    slider.type = "range";
    slider.className = "wb-range";
    slider.min = String(extra.min);
    slider.max = String(extra.max);
    slider.step = extra.step !== void 0 ? String(extra.step) : "1";
    slider.value = input.value === "" ? String(extra.min) : String(Number(input.value));
    slider.addEventListener("input", function() {
      input.value = slider.value;
    });
    slider.addEventListener("change", function() {
      input.value = slider.value;
      commitNumber(Number(slider.value));
    });
    input.addEventListener("input", function() {
      if (input.value !== "" && Number(input.value) >= Number(slider.min) && Number(input.value) <= Number(slider.max)) {
        slider.value = input.value;
      }
    });
    var rangeRow = document.createElement("div");
    rangeRow.className = "wb-range-row";
    rangeRow.appendChild(slider);
    rangeRow.appendChild(input);
    wrap.appendChild(rangeRow);
  } else {
    wrap.appendChild(input);
  }
  if (extra && extra.hint) {
    var hint = document.createElement("div");
    hint.className = "wb-field-hint is-help";
    hint.textContent = extra.hint;
    wrap.appendChild(hint);
  }
  ctx.panel.appendChild(wrap);
}
function checkbox(ctx, label, path) {
  var wrap = document.createElement("label");
  wrap.className = "wb-check-field";
  var input = document.createElement("input");
  input.type = "checkbox";
  input.checked = !!get(ctx, path);
  input.addEventListener("change", function() {
    commit(ctx, path, input.checked);
  });
  wrap.appendChild(input);
  wrap.appendChild(document.createTextNode(label));
  ctx.panel.appendChild(wrap);
}
function segmentedField(ctx, label, path, ctl, after) {
  var wrap = document.createElement("div");
  wrap.className = "wb-field wb-field-seg";
  var caption = document.createElement("label");
  caption.textContent = label;
  wrap.appendChild(caption);
  var seg = document.createElement("div");
  seg.className = "wb-seg";
  var current = get(ctx, path) == null ? "" : String(get(ctx, path));
  var buttons = [];
  (ctl.options || []).forEach(function(o) {
    var value = o && typeof o === "object" ? o.value : o;
    var text = o && typeof o === "object" && o.label ? o.label : optionLabel(value);
    var b = document.createElement("button");
    b.type = "button";
    b.className = "wb-seg-btn";
    b.textContent = text;
    b.title = value;
    if (value === current || !current && ctl.default && value === ctl.default) b.classList.add("is-active");
    b.addEventListener("click", function() {
      commit(ctx, path, value, after);
      buttons.forEach(function(x) {
        x.classList.toggle("is-active", x === b);
      });
    });
    buttons.push(b);
    seg.appendChild(b);
  });
  wrap.appendChild(seg);
  ctx.panel.appendChild(wrap);
}
export {
  checkbox,
  clearFieldError,
  commit,
  field,
  fieldContract,
  fieldContractError,
  get,
  heading,
  iconInto,
  segmentFriendly,
  segmentedField,
  set,
  showFieldError
};
