// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
const wbMetaEl = typeof document !== "undefined" ? document.getElementById("wb-meta") : null;
function parseJSON(text, fallback) {
  if (!text) return fallback;
  try {
    return JSON.parse(text);
  } catch {
    return fallback;
  }
}
const meta = parseJSON(
  wbMetaEl && wbMetaEl.textContent,
  { pageId: "", version: 0 }
);
let initialDoc = normalizeDoc(parseJSON(
  typeof document !== "undefined" ? document.getElementById("wb-bootstrap")?.textContent : null,
  {}
));
function normalizeDoc(raw) {
  return {
    root: Array.isArray(raw?.root) ? raw.root : [],
    settings: raw?.settings || {}
  };
}
function getCSRFToken() {
  var m = document.querySelector('meta[name="csrf-token"]');
  if (m && m.getAttribute("content")) return m.getAttribute("content");
  try {
    return sessionStorage.getItem("csrf_token") || "";
  } catch (e) {
    return "";
  }
}
function csrfHeaders(extra) {
  var h = extra || {};
  var t = getCSRFToken();
  if (t) h["X-CSRF-Token"] = t;
  return h;
}
function wbBusy(btn, opts) {
  if (window.WBUI && window.WBUI.busy) {
    return window.WBUI.busy(btn, opts);
  }
  var prev = !!btn.disabled;
  btn.disabled = true;
  return function() {
    btn.disabled = prev;
  };
}
function morphHTML(el, html) {
  if (!el) return;
  var lib = window.Idiomorph;
  if (lib && typeof lib.morph === "function") {
    var keepClosed = /* @__PURE__ */ new WeakSet();
    var options = {
      morphStyle: "innerHTML",
      callbacks: {
        beforeNodeMorphed: function(oldNode, newNode) {
          var oldSection = oldNode.getAttribute && oldNode.getAttribute("data-wb-section");
          var newSection = newNode.getAttribute && newNode.getAttribute("data-wb-section");
          if (oldNode && newNode && oldNode.nodeName === "DETAILS" && newNode.nodeName === "DETAILS" && oldSection && oldSection === newSection && !oldNode.open) {
            keepClosed.add(oldNode);
          }
          return true;
        },
        beforeAttributeUpdated: function(name, node) {
          if (name === "open" && keepClosed.has(node)) return false;
          return true;
        }
      }
    };
    try {
      lib.morph(el, html, options);
      return;
    } catch (e) {
      console.error("[workbench] idiomorph morph 失败，回退 innerHTML", e);
    }
  }
  el.innerHTML = html;
}
function wbActionValue(action, raw) {
  var value = String(raw == null ? "" : raw).trim();
  switch (String(action || "")) {
    case "internal": {
      if (/^\/[A-Za-z0-9/-]{0,200}$/.test(value)) return { value, hint: "" };
      return { value: wbInternalPathOf(value), hint: "" };
    }
    case "external": {
      if (/^https?:\/\/[A-Za-z0-9.\/:?=&%~#+_@-]*$/.test(value)) return { value, hint: "" };
      var bare = value.replace(/^\/+/, "");
      if (bare && /^[A-Za-z0-9.\/:?=&%~#+_@-]+$/.test(bare)) return { value: "https://" + bare, hint: "" };
      return { value: "https://", hint: "外链需为 http(s):// 开头的完整地址，请补全域名" };
    }
    case "anchor":
    case "modal": {
      var id = wbAnchorIDOf(value);
      if (id) return { value: id, hint: "" };
      return { value: "", hint: (action === "modal" ? "弹窗" : "锚点") + "需填写页内元素 ID（字母开头，不含 #），如 contact" };
    }
    case "native": {
      if (/^(tel:|mailto:)\S{3,200}$/.test(value)) return { value, hint: "" };
      var mail = value.match(/[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}/);
      if (mail) return { value: "mailto:" + mail[0], hint: "" };
      var phone = value.replace(/[^0-9+]/g, "");
      if (phone.replace(/[^0-9]/g, "").length >= 3) return { value: "tel:" + phone, hint: "" };
      return { value: "tel:", hint: "电话/邮件需补全 tel:号码 或 mailto:邮箱（补全前预览会编译失败）" };
    }
    case "link":
      return { value, hint: "" };
    default:
      return { value, hint: "" };
  }
}
function wbInternalPathOf(raw) {
  var s = String(raw == null ? "" : raw).trim();
  if (!s || /^[A-Za-z][A-Za-z0-9+.-]*:/.test(s)) {
    var m = s.match(/^https?:\/\/[^/]*(\/[^\s?#]*)?/);
    if (!m) return "/";
    s = m[1] || "/";
  }
  s = s.replace(/^#/, "");
  if (s.charAt(0) !== "/") s = "/" + s;
  s = s.replace(/[^A-Za-z0-9/-]/g, "-").replace(/-{2,}/g, "-").slice(0, 200);
  return s || "/";
}
function wbAnchorIDOf(raw) {
  var s = String(raw == null ? "" : raw).trim().replace(/^#/, "");
  if (/^[A-Za-z][A-Za-z0-9_-]{0,63}$/.test(s)) return s;
  var seg = s.replace(/[?#].*$/, "").split("/").filter(function(t) {
    return !!t;
  }).pop() || "";
  seg = seg.replace(/[^A-Za-z0-9_-]/g, "");
  if (/^[A-Za-z][A-Za-z0-9_-]{0,63}$/.test(seg)) return seg;
  return "";
}
const WB_FIELD_LINKS = {
  "core.button": {
    action: [{ path: "value", resolve: wbActionValue }]
  }
};
function wbLinkedPatch(node, changedPath) {
  if (!node || !node.type) return null;
  var spec = WB_FIELD_LINKS[node.type];
  if (!spec) return null;
  var m = /^props\.([A-Za-z0-9_.]+)$/.exec(String(changedPath || ""));
  if (!m) return null;
  var links = spec[m[1]];
  if (!links) return null;
  var props = node.props || {};
  var src = props[m[1]];
  return links.map(function(link) {
    var old = props[link.path];
    var res = link.resolve(src, old);
    var oldStr = old == null ? "" : String(old);
    return { path: "props." + link.path, value: res.value, changed: oldStr !== res.value };
  });
}
function wbFieldHints(node) {
  var out = [];
  if (!node || !node.type) return out;
  var spec = WB_FIELD_LINKS[node.type];
  if (!spec) return out;
  var props = node.props || {};
  Object.keys(spec).forEach(function(srcKey) {
    spec[srcKey].forEach(function(link) {
      var res = link.resolve(props[srcKey], props[link.path]);
      if (res.hint) out.push({ path: "props." + link.path, text: res.hint });
    });
  });
  return out;
}
function wbParseColor(raw) {
  var str = String(raw == null ? "" : raw).trim().toLowerCase();
  if (!str) return null;
  if (str === "transparent" || str === "none") return { h: 0, s: 0, v: 0, a: 0 };
  var hsv, m = str.match(/^#([0-9a-f]{3,8})$/);
  if (m) {
    var x = m[1];
    if (x.length === 3 || x.length === 4) x = x.split("").map(function(c) {
      return c + c;
    }).join("");
    if (x.length !== 6 && x.length !== 8) return null;
    hsv = wbRgbToHsv(parseInt(x.slice(0, 2), 16), parseInt(x.slice(2, 4), 16), parseInt(x.slice(4, 6), 16));
    return { h: hsv[0], s: hsv[1], v: hsv[2], a: x.length === 8 ? parseInt(x.slice(6, 8), 16) / 255 : 1 };
  }
  var m2 = str.match(/^rgba?\(([^)]+)\)$/);
  if (m2) {
    var p = m2[1].split(/[,\s\/]+/).filter(function(t) {
      return t !== "";
    });
    if (p.length < 3) return null;
    var ch = function(t) {
      return t.indexOf("%") >= 0 ? parseFloat(t) / 100 * 255 : parseFloat(t);
    };
    hsv = wbRgbToHsv(ch(p[0]), ch(p[1]), ch(p[2]));
    var al = p.length > 3 ? p[3].indexOf("%") >= 0 ? parseFloat(p[3]) / 100 : parseFloat(p[3]) : 1;
    if (isNaN(al)) al = 1;
    return { h: hsv[0], s: hsv[1], v: hsv[2], a: Math.max(0, Math.min(1, al)) };
  }
  var m3 = str.match(/^hsla?\(([^)]+)\)$/);
  if (m3) {
    var q = m3[1].split(/[,\s\/]+/).filter(function(t) {
      return t !== "";
    });
    if (q.length < 3) return null;
    var hh = parseFloat(q[0]), ss = parseFloat(q[1]), ll = parseFloat(q[2]);
    if (isNaN(hh) || isNaN(ss) || isNaN(ll)) return null;
    var hsv3 = wbHslToHsv((hh % 360 + 360) % 360, Math.max(0, Math.min(100, ss)), Math.max(0, Math.min(100, ll)));
    var al3 = q.length > 3 ? q[3].indexOf("%") >= 0 ? parseFloat(q[3]) / 100 : parseFloat(q[3]) : 1;
    if (isNaN(al3)) al3 = 1;
    return { h: hsv3[0], s: hsv3[1], v: hsv3[2], a: Math.max(0, Math.min(1, al3)) };
  }
  return null;
}
function wbHslToHsv(hDeg, sPct, lPct) {
  var s = sPct / 100, l = lPct / 100;
  var v = l + s * Math.min(l, 1 - l);
  var sv = v === 0 ? 0 : 2 * (1 - l / v);
  return [hDeg, sv, v];
}
function wbHsvToRgb(h, s, v) {
  h = (h % 360 + 360) % 360;
  var c = v * s, x = c * (1 - Math.abs(h / 60 % 2 - 1)), m = v - c, r = 0, g = 0, b = 0;
  if (h < 60) {
    r = c;
    g = x;
  } else if (h < 120) {
    r = x;
    g = c;
  } else if (h < 180) {
    g = c;
    b = x;
  } else if (h < 240) {
    g = x;
    b = c;
  } else if (h < 300) {
    r = x;
    b = c;
  } else {
    r = c;
    b = x;
  }
  return [Math.round((r + m) * 255), Math.round((g + m) * 255), Math.round((b + m) * 255)];
}
function wbRgbToHsv(r, g, b) {
  r /= 255;
  g /= 255;
  b /= 255;
  var max = Math.max(r, g, b), min = Math.min(r, g, b), d = max - min, h = 0;
  if (d) {
    if (max === r) h = 60 * ((g - b) / d % 6);
    else if (max === g) h = 60 * ((b - r) / d + 2);
    else h = 60 * ((r - g) / d + 4);
  }
  if (h < 0) h += 360;
  return [h, max ? d / max : 0, max];
}
const WB_CP_CHECKER = "repeating-conic-gradient(#d0d5dd 0% 25%, #fff 0% 50%)";
function wbColorPicker(options) {
  var opts = options || {};
  var root = document.createElement("div");
  root.className = "wb-color-row";
  var input = document.createElement("input");
  input.type = "text";
  input.className = "wb-color-text";
  input.placeholder = opts.placeholder || "选择颜色";
  input.title = "支持 #rrggbb、rgb()、transparent、var(--token)";
  input.value = opts.value == null ? "" : String(opts.value);
  var swatch = document.createElement("button");
  swatch.type = "button";
  swatch.className = "wb-color-swatch";
  swatch.title = "选择颜色 / 调整透明度";
  var panel = document.createElement("div");
  panel.className = "wb-cp";
  panel.hidden = true;
  var sv = document.createElement("div");
  sv.className = "wb-cp-sv";
  var svDot = document.createElement("span");
  svDot.className = "wb-cp-dot";
  sv.appendChild(svDot);
  var hue = document.createElement("div");
  hue.className = "wb-cp-strip wb-cp-hue";
  var hueDot = document.createElement("span");
  hueDot.className = "wb-cp-dot";
  hue.appendChild(hueDot);
  var alpha = document.createElement("div");
  alpha.className = "wb-cp-strip wb-cp-alpha";
  var alphaDot = document.createElement("span");
  alphaDot.className = "wb-cp-dot";
  alpha.appendChild(alphaDot);
  var row = document.createElement("div");
  row.className = "wb-cp-row";
  var preview = document.createElement("span");
  preview.className = "wb-cp-preview";
  var hex = document.createElement("input");
  hex.type = "text";
  hex.className = "wb-cp-hex";
  var clearBtn = document.createElement("button");
  clearBtn.type = "button";
  clearBtn.className = "wb-cp-btn";
  clearBtn.textContent = "透明";
  row.appendChild(preview);
  row.appendChild(hex);
  row.appendChild(clearBtn);
  var toolsRow = document.createElement("div");
  toolsRow.className = "wb-cp-tools";
  ["hexa", "rgba", "hsla"].forEach(function(f) {
    var b = document.createElement("button");
    b.type = "button";
    b.className = "wb-cp-fmt" + (fmt === f ? " is-active" : "");
    b.textContent = f.toUpperCase();
    b.addEventListener("click", function(e) {
      e.stopPropagation();
      fmt = f;
      Array.from(toolsRow.querySelectorAll(".wb-cp-fmt")).forEach(function(x) {
        x.classList.toggle("is-active", x === b);
      });
      sync();
    });
    toolsRow.appendChild(b);
  });
  if (window.EyeDropper) {
    var eyeBtn = document.createElement("button");
    eyeBtn.type = "button";
    eyeBtn.className = "wb-cp-btn";
    eyeBtn.textContent = "吸管";
    eyeBtn.title = "从屏幕取色";
    eyeBtn.addEventListener("click", function(e) {
      e.stopPropagation();
      new window.EyeDropper().open().then(function(res) {
        applyRaw(res.sRGBHex);
        sync();
        emit(true);
      }).catch(function() {
      });
    });
    toolsRow.appendChild(eyeBtn);
  }
  var favBtn = document.createElement("button");
  favBtn.type = "button";
  favBtn.className = "wb-cp-btn";
  favBtn.textContent = "收藏";
  favBtn.title = "把当前颜色加入收藏";
  favBtn.addEventListener("click", function(e) {
    e.stopPropagation();
    addFav(value());
  });
  toolsRow.appendChild(favBtn);
  var favRow = document.createElement("div");
  favRow.className = "wb-cp-presets";
  var presets = document.createElement("div");
  presets.className = "wb-cp-presets";
  panel.appendChild(sv);
  panel.appendChild(hue);
  panel.appendChild(alpha);
  panel.appendChild(row);
  panel.appendChild(toolsRow);
  panel.appendChild(favRow);
  panel.appendChild(presets);
  root.appendChild(swatch);
  root.appendChild(input);
  root.appendChild(panel);
  var h = 214, s = 0.83, v = 0.93, a = 1;
  var init = wbParseColor(opts.value) || (opts.preview ? wbParseColor(opts.preview) : null);
  if (init) {
    h = init.h;
    s = init.s;
    v = init.v;
    a = init.a;
  }
  var fmt = "hexa";
  function rgb() {
    return wbHsvToRgb(h, s, v);
  }
  function pad(n) {
    return ("0" + Math.round(n).toString(16)).slice(-2);
  }
  function alphaStr() {
    return String(Math.round(a * 100) / 100);
  }
  function value() {
    var c = rgb();
    if (a <= 2e-3) return "transparent";
    if (fmt === "rgba") {
      return "rgba(" + c[0] + ", " + c[1] + ", " + c[2] + ", " + alphaStr() + ")";
    }
    if (fmt === "hsla") {
      var l = v * (1 - s / 2);
      var sh = l <= 0 || l >= 1 ? 0 : (v - l) / Math.min(l, 1 - l);
      return "hsla(" + Math.round(h) + ", " + Math.round(sh * 100) + "%, " + Math.round(l * 100) + "%, " + alphaStr() + ")";
    }
    if (fmt === "hex" || a >= 0.998) return "#" + pad(c[0]) + pad(c[1]) + pad(c[2]);
    return "#" + pad(c[0]) + pad(c[1]) + pad(c[2]) + pad(a * 255);
  }
  function sync() {
    var c = rgb(), solid = "rgb(" + c.join(",") + ")", soft = "rgba(" + c.join(",") + "," + a + ")";
    sv.style.background = "hsl(" + Math.round(h) + ", 100%, 50%)";
    svDot.style.left = s * 100 + "%";
    svDot.style.top = (1 - v) * 100 + "%";
    svDot.style.background = solid;
    hueDot.style.left = h / 360 * 100 + "%";
    alphaDot.style.left = a * 100 + "%";
    alpha.style.backgroundImage = "linear-gradient(to right, rgba(" + c.join(",") + ",0), " + solid + "), " + WB_CP_CHECKER;
    var rawVal = input.value.trim();
    var parsedVal = rawVal ? wbParseColor(rawVal) : null;
    var inheritedVal = !rawVal && opts.preview ? wbParseColor(opts.preview) : null;
    root.classList.toggle("is-empty", !rawVal);
    root.classList.toggle("is-token", !!rawVal && !parsedVal);
    root.classList.toggle("is-inherited", !rawVal && !!opts.preview);
    if (!rawVal || !parsedVal) {
      var show = inheritedVal ? "linear-gradient(" + String(opts.preview) + "," + String(opts.preview) + "), " + WB_CP_CHECKER : WB_CP_CHECKER;
      swatch.style.backgroundImage = show;
      preview.style.backgroundImage = show;
    } else {
      preview.style.backgroundImage = "linear-gradient(" + soft + "," + soft + "), " + WB_CP_CHECKER;
      swatch.style.backgroundImage = "linear-gradient(" + soft + "," + soft + "), " + WB_CP_CHECKER;
    }
    hex.value = value();
  }
  function emit(final) {
    var v2 = value();
    if (input.value !== v2) {
      input.value = v2;
      sync();
    }
    if (opts.onInput) opts.onInput(v2, !!final);
  }
  function applyRaw(raw) {
    var p = wbParseColor(raw);
    if (p) {
      h = p.h;
      s = p.s;
      v = p.v;
      a = p.a;
    }
    sync();
  }
  function drag(el, handler) {
    el.addEventListener("pointerdown", function(e) {
      e.preventDefault();
      e.stopPropagation();
      try {
        el.setPointerCapture(e.pointerId);
      } catch (err) {
      }
      var move = function(ev) {
        handler(ev, false);
      };
      var up = function(ev) {
        el.removeEventListener("pointermove", move);
        el.removeEventListener("pointerup", up);
        el.removeEventListener("pointercancel", up);
        handler(ev, true);
      };
      el.addEventListener("pointermove", move);
      el.addEventListener("pointerup", up);
      el.addEventListener("pointercancel", up);
      handler(e, false);
    });
  }
  drag(sv, function(ev, final) {
    var r = sv.getBoundingClientRect();
    s = Math.max(0, Math.min(1, (ev.clientX - r.left) / Math.max(1, r.width)));
    v = Math.max(0, Math.min(1, 1 - (ev.clientY - r.top) / Math.max(1, r.height)));
    sync();
    emit(final);
  });
  drag(hue, function(ev, final) {
    var r = hue.getBoundingClientRect();
    h = Math.max(0, Math.min(359.9, (ev.clientX - r.left) / Math.max(1, r.width) * 360));
    sync();
    emit(final);
  });
  drag(alpha, function(ev, final) {
    var r = alpha.getBoundingClientRect();
    a = Math.max(0, Math.min(1, (ev.clientX - r.left) / Math.max(1, r.width)));
    sync();
    emit(final);
  });
  hex.addEventListener("change", function() {
    var p = wbParseColor(hex.value);
    if (!p) {
      hex.value = value();
      return;
    }
    h = p.h;
    s = p.s;
    v = p.v;
    a = p.a;
    sync();
    emit(true);
  });
  clearBtn.addEventListener("click", function(e) {
    e.stopPropagation();
    a = 0;
    sync();
    emit(true);
  });
  ["#2563eb", "#0ea5e9", "#10b981", "#f59e0b", "#ef4444", "#8b5cf6", "#111827", "#6b7280", "#ffffff", "transparent"].forEach(function(c) {
    var chip = document.createElement("button");
    chip.type = "button";
    chip.className = "wb-cp-chip";
    chip.title = c === "transparent" ? "透明" : c;
    chip.style.backgroundColor = c;
    chip.addEventListener("click", function(e) {
      e.stopPropagation();
      applyRaw(c);
      emit(true);
    });
    presets.appendChild(chip);
  });
  input.addEventListener("change", function() {
    applyRaw(input.value);
    if (opts.onInput) opts.onInput(input.value, true);
  });
  function place() {
    panel.hidden = false;
    var r = swatch.getBoundingClientRect(), w = 236, hh = panel.offsetHeight || 250;
    panel.style.left = Math.max(8, Math.min(r.right - w, window.innerWidth - w - 8)) + "px";
    var top = r.bottom + 6;
    if (top + hh > window.innerHeight - 8) top = Math.max(8, r.top - hh - 6);
    panel.style.top = top + "px";
  }
  swatch.addEventListener("click", function(e) {
    e.stopPropagation();
    if (panel.hidden) {
      sync();
      place();
    } else {
      panel.hidden = true;
    }
  });
  panel.addEventListener("pointerdown", function(e) {
    e.stopPropagation();
  });
  document.addEventListener("pointerdown", function onDocDown(e) {
    if (!document.documentElement.contains(root)) {
      document.removeEventListener("pointerdown", onDocDown);
      return;
    }
    if (!panel.hidden && !root.contains(e.target)) panel.hidden = true;
  });
  var FAV_KEY = "wb.colorFavs";
  function readFavs() {
    try {
      var l = JSON.parse(localStorage.getItem(FAV_KEY) || "[]");
      return Array.isArray(l) ? l : [];
    } catch (e) {
      return [];
    }
  }
  function renderFavs() {
    favRow.innerHTML = "";
    readFavs().forEach(function(c) {
      var chip = document.createElement("button");
      chip.type = "button";
      chip.className = "wb-cp-chip";
      chip.title = c;
      chip.style.backgroundColor = c;
      chip.addEventListener("click", function(e) {
        e.stopPropagation();
        applyRaw(c);
        sync();
        emit(true);
      });
      favRow.appendChild(chip);
    });
  }
  function addFav(c) {
    if (!c) return;
    var list = readFavs().filter(function(x) {
      return x !== c;
    });
    list.unshift(c);
    try {
      localStorage.setItem(FAV_KEY, JSON.stringify(list.slice(0, 14)));
    } catch (e) {
    }
    renderFavs();
  }
  renderFavs();
  sync();
  Object.defineProperty(root, "value", {
    configurable: true,
    get: function() {
      return input.value;
    },
    set: function(v2) {
      input.value = v2 == null ? "" : String(v2);
      applyRaw(input.value);
    }
  });
  return root;
}
function themePrimary() {
  try {
    var ts = meta && meta.themeSettings;
    var c = ts && ts.colors && ts.colors.primary;
    if (c && /^#[0-9a-fA-F]{3,8}$/.test(String(c).trim())) return String(c).trim();
  } catch (e) {
  }
  return "#3d444f";
}
let componentSchemas = {};
if (typeof document !== "undefined") {
  try {
    componentSchemas = JSON.parse(document.getElementById("wb-schemas")?.textContent || "{}");
  } catch (e) {
    componentSchemas = {};
  }
}
const CONTROL_LABELS = {
  container: "容器",
  heading: "标题",
  text2: "文本",
  image: "图片",
  gallery: "图集",
  button: "按钮",
  divider: "分隔线",
  spacer: "间隔",
  globalref: "全局块",
  text: "文本内容",
  tag: "语义标签",
  color: "颜色",
  weight: "字重",
  letterSpacing: "字间距",
  transform: "大小写转换",
  lineClamp: "多行截断",
  textShadow: "文字阴影",
  fontSize: "字号",
  fontWeight: "字重",
  background: "背景色",
  border: "边框颜色",
  shadow: "阴影级别",
  variant: "外观风格",
  radius: "圆角",
  hoverLift: "悬停上浮",
  spacing: "间距",
  hoverShift: "悬停位移",
  action: "点击动作",
  value: "跳转地址",
  target: "打开方式",
  rel: "链接关系",
  source: "图标来源",
  name: "名称",
  position: "位置",
  kind: "类型",
  iconName: "图标样式",
  align: "对齐",
  style: "样式",
  mode: "展示模式",
  aspectRatio: "宽高比",
  aspectRatioValue: "自定义宽高比",
  objectFit: "填充方式",
  borderWidth: "边框宽度",
  borderColor: "边框颜色",
  clickAction: "点击行为",
  defaultLink: "默认链接",
  captionMode: "说明方式",
  caption: "说明文字",
  fallback: "兜底文本",
  title: "标题",
  sizes: "响应式尺寸",
  src: "图片地址",
  alt: "替代文字",
  width: "宽度",
  height: "高度",
  inlineSvg: "内联 SVG",
  sticky: "滚动吸顶",
  stickyTop: "吸顶偏移",
  entrance: "入场动画",
  bgGradient: "背景渐变",
  bgImage: "背景图",
  borderStyle: "边框样式",
  overlay: "遮罩强度",
  columns: "栅格列数",
  headers: "表头列",
  rows: "数据行",
  striped: "斑马纹",
  bordered: "边框",
  question: "问题",
  answer: "回答",
  open: "默认展开",
  author: "作者",
  targetDate: "目标时间",
  showDays: "显示天",
  submitLabel: "提交文字",
  method: "提交方式",
  action2: "提交地址",
  fields: "表单字段",
  placeholder: "占位提示",
  required: "必填",
  options: "选项",
  label2: "字段标签"
};
function controlLabel(key) {
  return CONTROL_LABELS[key] || key;
}
const OPTION_LABELS = {
  h1: "H1",
  h2: "H2",
  h3: "H3",
  h4: "H4",
  h5: "H5",
  h6: "H6",
  div: "容器",
  section: "区块",
  article: "文章",
  header: "页头",
  footer: "页脚",
  main: "主体",
  solid: "实线",
  dashed: "虚线",
  dotted: "点线",
  double: "双线",
  column: "纵向",
  row: "横向",
  "flex-start": "起始",
  center: "居中",
  "flex-end": "末端",
  "space-between": "两端",
  "space-around": "环绕",
  stretch: "拉伸",
  internal: "站内",
  external: "外链",
  anchor: "锚点",
  native: "电话邮件",
  modal: "弹窗",
  link: "链接",
  self: "当前页",
  blank: "新窗口",
  none: "无",
  nofollow: "nofollow",
  grid: "网格",
  carousel: "轮播",
  original: "原始",
  cover: "填充",
  contain: "包含",
  fill: "拉伸满",
  lightbox: "灯箱",
  sm: "小",
  md: "中",
  lg: "大",
  xl: "特大",
  xs: "特小",
  solid2: "",
  underline: "下划线",
  "line-through": "删除线",
  uppercase: "大写",
  lowercase: "小写",
  capitalize: "首字母",
  richtext: "富文本",
  plaintext: "纯文本",
  "fade-in": "淡入",
  "slide-up": "上滑"
};
function optionLabel(v) {
  return OPTION_LABELS[v] || v;
}
function clone(v) {
  return v === void 0 ? void 0 : JSON.parse(JSON.stringify(v));
}
import {
  paletteItems,
  paletteGroups,
  DEFAULT_CONTENT,
  buildInsertNode,
  alignKeyOf,
  buildDefaultChild,
  buildDefaultAlignEntry,
  alignMutation,
  alignFromChildren,
  configureCatalog,
  extendDefaultContent,
  paletteSpecItems,
  paletteTypeOrder,
  paletteGroupOrder
} from "./catalog.js";
let host = null;
function configureHost(next) {
  if (!next) throw new Error("编辑器宿主适配器未提供");
  host = next;
}
function getHost() {
  if (!host) throw new Error("编辑器宿主适配器未配置");
  return host;
}
function hasHost() {
  return !!host;
}
let hostExtras = {};
function configureHostExtras(next) {
  hostExtras = next || {};
}
function getHostExtras() {
  return hostExtras;
}
function configureHostMeta(nextMeta, nextDoc, nextSchemas) {
  if (nextMeta) Object.assign(meta, nextMeta);
  if (nextDoc) {
    if (!Array.isArray(nextDoc.root)) nextDoc.root = [];
    if (!nextDoc.settings) nextDoc.settings = {};
    initialDoc = nextDoc;
  }
  if (nextSchemas) componentSchemas = nextSchemas;
}
function normalizeAssetURL(value) {
  var normalize = getHost().normalizeAssetURL;
  return normalize ? normalize(value) : String(value == null ? "" : value);
}
function hostBlocks() {
  var blocks = getHost().blocks;
  return blocks ? blocks() || [] : [];
}
function hostCall(name, ...args) {
  var h = getHost();
  if (typeof h[name] !== "function") throw new Error("编辑器宿主未实现操作：" + name);
  return h[name](...args);
}
const MAX_NEST_DEPTH = 8;
export {
  CONTROL_LABELS,
  DEFAULT_CONTENT,
  MAX_NEST_DEPTH,
  OPTION_LABELS,
  WB_CP_CHECKER,
  WB_FIELD_LINKS,
  alignFromChildren,
  alignKeyOf,
  alignMutation,
  buildDefaultAlignEntry,
  buildDefaultChild,
  buildInsertNode,
  clone,
  componentSchemas,
  configureCatalog,
  configureHost,
  configureHostExtras,
  configureHostMeta,
  controlLabel,
  csrfHeaders,
  extendDefaultContent,
  getCSRFToken,
  getHost,
  getHostExtras,
  hasHost,
  hostBlocks,
  hostCall,
  initialDoc,
  meta,
  morphHTML,
  normalizeAssetURL,
  optionLabel,
  paletteGroupOrder,
  paletteGroups,
  paletteItems,
  paletteSpecItems,
  paletteTypeOrder,
  themePrimary,
  wbActionValue,
  wbAnchorIDOf,
  wbBusy,
  wbColorPicker,
  wbFieldHints,
  wbHslToHsv,
  wbHsvToRgb,
  wbInternalPathOf,
  wbLinkedPatch,
  wbParseColor,
  wbRgbToHsv
};
