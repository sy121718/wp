// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import { effective } from "../../geometry.js";
import { commit, get, iconInto } from "./base.js";
import { buildSizeField, currentDevice, deviceSwitcher, fieldHead, readResponsive, writeResponsive } from "./responsive.js";
function unitInput(ctx, label, path, units) {
  units = units || ["px", "%", "em", "rem", "vw"];
  var wrap = document.createElement("div");
  wrap.className = "wb-field wb-field-unit";
  var caption = document.createElement("label");
  caption.textContent = label;
  wrap.appendChild(caption);
  var row = document.createElement("div");
  row.className = "wb-unit-row";
  var input = document.createElement("input");
  input.type = "text";
  input.className = "wb-unit-value";
  var unitSel = document.createElement("select");
  unitSel.className = "wb-unit-select";
  unitSel.setAttribute("data-wb-native", "");
  units.forEach(function(u) {
    var o = document.createElement("option");
    o.value = u;
    o.textContent = u;
    unitSel.appendChild(o);
  });
  var raw = get(ctx, path) == null ? "" : String(get(ctx, path)).trim();
  var m = raw.match(/^(-?[0-9.]+)\s*([a-z%]+)$/i);
  input.value = m ? m[1] : raw && !m ? raw : "";
  if (m) unitSel.value = m[2].toLowerCase();
  else unitSel.value = units[0];
  function push() {
    var v = input.value.trim();
    if (v === "") {
      commit(ctx, path, "");
      return;
    }
    commit(ctx, path, /^-?[0-9.]+$/.test(v) ? v + unitSel.value : v);
  }
  input.addEventListener("change", push);
  unitSel.addEventListener("change", function() {
    if (input.value.trim() !== "") push();
  });
  row.appendChild(input);
  row.appendChild(unitSel);
  wrap.appendChild(row);
  ctx.panel.appendChild(wrap);
}
function responsiveUnitField(ctx, label, objPath, units) {
  var unitList = units || ["px", "%", "em", "rem", "vw"];
  var wrap = document.createElement("div");
  wrap.className = "wb-field wb-field-unit";
  var caption = document.createElement("label");
  caption.textContent = label;
  wrap.appendChild(caption);
  var row = document.createElement("div");
  row.className = "wb-unit-row";
  var input = document.createElement("input");
  input.type = "text";
  input.className = "wb-unit-value";
  var unitSel = document.createElement("select");
  unitSel.className = "wb-unit-select";
  unitSel.setAttribute("data-wb-native", "");
  unitList.forEach(function(u) {
    var o = document.createElement("option");
    o.value = u;
    o.textContent = u;
    unitSel.appendChild(o);
  });
  var device = "desktop";
  var devices = [["desktop", "monitor", "桌"], ["tablet", "tablet", "平"], ["mobile", "smartphone", "手"]];
  var devRow = document.createElement("div");
  devRow.className = "wb-device-row";
  function readVal(dev) {
    var v = get(ctx, objPath + "." + dev);
    return v == null ? "" : String(v).trim();
  }
  function load(dev) {
    device = dev;
    var raw = readVal(dev);
    var m = raw.match(/^(-?[0-9.]+)\s*([a-z%]+)$/i);
    input.value = m ? m[1] : raw && !m ? raw : "";
    unitSel.value = m ? m[2].toLowerCase() : unitList[0];
    devBtns.forEach(function(b) {
      b.classList.toggle("is-active", b.dataset.dev === device);
      b.classList.toggle("has-val", !!readVal(b.dataset.dev));
    });
  }
  function push() {
    var v = input.value.trim();
    var val = v === "" ? "" : /^-?[0-9.]+$/.test(v) ? v + unitSel.value : v;
    commit(ctx, objPath + "." + device, val);
    devBtns.forEach(function(b) {
      b.classList.toggle("has-val", !!readVal(b.dataset.dev));
    });
  }
  input.addEventListener("change", push);
  unitSel.addEventListener("change", function() {
    if (input.value.trim() !== "") push();
  });
  var devBtns = [];
  devices.forEach(function(d) {
    var b = document.createElement("button");
    b.type = "button";
    b.className = "wb-dev-btn";
    b.title = d[0];
    b.dataset.dev = d[0];
    var ico = document.createElement("span");
    iconInto(ico, d[1], d[2]);
    b.appendChild(ico);
    b.addEventListener("click", function() {
      load(d[0]);
    });
    devBtns.push(b);
    devRow.appendChild(b);
  });
  row.appendChild(input);
  row.appendChild(unitSel);
  wrap.appendChild(row);
  var row2 = document.createElement("div");
  row2.className = "wb-unit-row";
  row2.appendChild(devRow);
  wrap.appendChild(row2);
  ctx.panel.appendChild(wrap);
  load(device);
}
function dimensionsField(ctx, label, objPath, units) {
  units = units || ["px", "%", "em", "rem", "vw"];
  var wrap = document.createElement("div");
  wrap.className = "wb-field wb-field-dims";
  var caption = document.createElement("label");
  caption.textContent = label;
  wrap.appendChild(caption);
  var device = "desktop";
  var linked = true;
  var inputs = [];
  var unitSel = document.createElement("select");
  unitSel.className = "wb-unit-select";
  unitSel.setAttribute("data-wb-native", "");
  units.forEach(function(u) {
    var o = document.createElement("option");
    o.value = u;
    o.textContent = u;
    unitSel.appendChild(o);
  });
  var linkBtn = document.createElement("button");
  linkBtn.type = "button";
  linkBtn.className = "wb-dims-link is-linked";
  linkBtn.title = "四边联动";
  iconInto(linkBtn, "link", "链");
  linkBtn.addEventListener("click", function() {
    linked = !linked;
    linkBtn.classList.toggle("is-linked", linked);
    iconInto(linkBtn, linked ? "link" : "unlink", linked ? "链" : "断");
  });
  function parseShorthand(raw) {
    var parts = String(raw || "").trim().split(/\s+/).filter(Boolean);
    if (!parts.length) return ["", "", "", ""];
    function strip(v) {
      var m = v.match(/^(-?[0-9.]+)\s*([a-z%]+)$/i);
      return m ? m[1] : v;
    }
    var unitSeen = null;
    parts.forEach(function(v) {
      var m = v.match(/^(-?[0-9.]+)\s*([a-z%]+)$/i);
      if (m) {
        unitSeen = m[2].toLowerCase();
      }
    });
    if (unitSeen) unitSel.value = unitSeen;
    var t = strip(parts[0]);
    var r2 = parts.length > 1 ? strip(parts[1]) : t;
    var b = parts.length > 2 ? strip(parts[2]) : t;
    var l = parts.length > 3 ? strip(parts[3]) : r2;
    return [t, r2, b, l];
  }
  function readRaw(dev) {
    var v = get(ctx, objPath + "." + dev);
    return v == null ? "" : String(v).trim();
  }
  var devBtns = [];
  var grid = document.createElement("div");
  grid.className = "wb-dims-grid";
  function buildInputs() {
    grid.innerHTML = "";
    inputs = [];
    var sides = ["上", "右", "下", "左"];
    for (var i = 0; i < 4; i++) {
      var inp = document.createElement("input");
      inp.type = "text";
      inp.className = "wb-dims-input";
      inp.placeholder = sides[i];
      inp.dataset.side = String(i);
      inp.addEventListener("change", function(ev) {
        onInput(ev.target.dataset.side);
      });
      inputs.push(inp);
      grid.appendChild(inp);
    }
    grid.appendChild(linkBtn);
    grid.appendChild(unitSel);
  }
  function syncSides() {
    if (linked) {
      var v = inputs[0].value;
      for (var i = 1; i < 4; i++) inputs[i].value = v;
    }
  }
  function onInput(sideIdx) {
    if (linked) syncSides();
    write();
  }
  function write() {
    var t = inputs[0].value.trim(), r2 = inputs[1].value.trim(), b = inputs[2].value.trim(), l = inputs[3].value.trim();
    var u = unitSel.value;
    function fmt(v) {
      if (v === "") return "";
      return isNaN(parseFloat(v)) ? v : v + u;
    }
    var ft = fmt(t), fr = fmt(r2), fb = fmt(b), fl = fmt(l);
    var out;
    if (linked || t === b && r2 === l) out = ft || (fr || fb || fl);
    else if (t === b) out = ft + " " + fr;
    else out = [ft, fr, fb, fl].join(" ");
    if (out === void 0) out = "";
    commit(ctx, objPath + "." + device, out.trim());
    devBtns.forEach(function(btn) {
      btn.classList.toggle("has-val", !!readRaw(btn.dataset.dev));
    });
  }
  function load(dev) {
    device = dev;
    buildInputs();
    var four = parseShorthand(readRaw(dev));
    for (var i = 0; i < 4; i++) inputs[i].value = four[i];
    devBtns.forEach(function(btn) {
      btn.classList.toggle("is-active", btn.dataset.dev === device);
      btn.classList.toggle("has-val", !!readRaw(btn.dataset.dev));
    });
  }
  var devRow = document.createElement("div");
  devRow.className = "wb-device-row";
  [["desktop", "monitor", "桌"], ["tablet", "tablet", "平"], ["mobile", "smartphone", "手"]].forEach(function(d) {
    var b = document.createElement("button");
    b.type = "button";
    b.className = "wb-dev-btn";
    b.title = d[0];
    b.dataset.dev = d[0];
    var ico = document.createElement("span");
    iconInto(ico, d[1], d[2]);
    b.appendChild(ico);
    b.addEventListener("click", function() {
      load(d[0]);
    });
    devBtns.push(b);
    devRow.appendChild(b);
  });
  var row = document.createElement("div");
  row.className = "wb-unit-row";
  row.appendChild(grid);
  wrap.appendChild(row);
  var row2 = document.createElement("div");
  row2.className = "wb-unit-row";
  row2.appendChild(devRow);
  wrap.appendChild(row2);
  ctx.panel.appendChild(wrap);
  load(device);
}
function dimensionControl(ctx, label, path, ctl) {
  buildSizeField(ctx, label, ctl, {
    device: "desktop",
    read: function() {
      var v = get(ctx, path);
      return v == null ? "" : String(v).trim();
    },
    write: function(_d, value) {
      commit(ctx, path, value);
    }
  });
}
function marginControl(ctx, label, path, ctl) {
  var wrap = document.createElement("div");
  wrap.className = "wb-field";
  var caption = document.createElement("label");
  caption.textContent = label;
  wrap.appendChild(caption);
  var unit = ctl.unit || "px";
  var sides = [["top", "上"], ["right", "右"], ["bottom", "下"], ["left", "左"]];
  var raw = get(ctx, path) == null ? "" : String(get(ctx, path)).trim();
  var linked = "";
  var m = raw.match(/^([0-9.]+)(px|em|rem|%|vw)?$/);
  if (m) linked = m[1] + (m[2] || unit);
  var row = document.createElement("div");
  row.className = "wb-margin-row";
  var inputs = {};
  var linkBtn = document.createElement("button");
  linkBtn.type = "button";
  linkBtn.className = "wb-margin-link" + (linked ? " is-on" : "");
  iconInto(linkBtn, "link", "链");
  linkBtn.title = "四边联动";
  sides.forEach(function(sd) {
    var box = document.createElement("div");
    box.className = "wb-margin-side";
    var lb = document.createElement("span");
    lb.textContent = sd[1];
    var inp = document.createElement("input");
    inp.type = "text";
    inp.placeholder = "—";
    inp.value = linked ? "" : (function() {
      var mm = raw.match(new RegExp(sd[0] + ":([^;]+)"));
      return mm ? mm[1] : "";
    })();
    inp.addEventListener("change", function() {
      var vals = sides.map(function(sd2) {
        return inputs[sd2[0]].value.trim();
      });
      var all = vals.every(function(v) {
        return v === "" || v === vals[0];
      });
      if (all && vals[0] !== "") {
        commit(ctx, path, vals[0]);
      } else {
        commit(ctx, path, sides.map(function(sd2, i) {
          return inputs[sd2[0]].value.trim() ? sd2[0] + ":" + inputs[sd2[0]].value.trim() : vals[0] ? sd2[0] + ":" + vals[0] : "";
        }).filter(Boolean).join(";"));
      }
    });
    box.appendChild(lb);
    box.appendChild(inp);
    inputs[sd[0]] = inp;
    row.appendChild(box);
  });
  var linkedInput = document.createElement("input");
  linkedInput.type = "text";
  linkedInput.className = "wb-margin-linked";
  linkedInput.placeholder = "四边统一（如 16px）";
  linkedInput.value = linked;
  linkedInput.addEventListener("change", function() {
    commit(ctx, path, linkedInput.value.trim());
  });
  row.appendChild(linkBtn);
  wrap.appendChild(row);
  ctx.panel.appendChild(wrap);
  var lw = document.createElement("div");
  lw.className = "wb-margin-linked-row";
  lw.appendChild(linkedInput);
  wrap.appendChild(lw);
}
function spacingControl(ctx, label, path, ctl) {
  var wrap = document.createElement("div");
  wrap.className = "wb-field";
  var device = currentDevice(ctx);
  var hasValue = function(d) {
    return ["top", "right", "bottom", "left"].some(function(side) {
      var v = get(ctx, path + "." + d + "." + side);
      return v != null && String(v) !== "";
    });
  };
  var SIDES = [["top", "上"], ["right", "右"], ["bottom", "下"], ["left", "左"]];
  var linked = true;
  var units = ctl.unit ? [ctl.unit] : ["px", "%", "em", "rem", "vw", "vh"];
  var unitSel = document.createElement("select");
  unitSel.className = "wb-unit-select";
  unitSel.setAttribute("data-wb-native", "");
  unitSel.setAttribute("aria-label", "单位");
  units.forEach(function(u) {
    var o = document.createElement("option");
    o.value = u;
    o.textContent = u;
    unitSel.appendChild(o);
  });
  var head = fieldHead(ctx, label, deviceSwitcher(ctx, {
    hasValue,
    onReset: function() {
      ["top", "right", "bottom", "left"].forEach(function(side) {
        commit(ctx, path + "." + device + "." + side, "");
      });
      if (ctx.self.syncInspector) ctx.self.syncInspector();
    }
  }));
  head.appendChild(unitSel);
  wrap.appendChild(head);
  var body = document.createElement("div");
  wrap.appendChild(body);
  function readSide(side) {
    var v = get(ctx, path + "." + device + "." + side);
    return v == null ? "" : String(v);
  }
  function writeSide(side, val) {
    commit(ctx, path + "." + device + "." + side, val);
  }
  function render() {
    body.innerHTML = "";
    var linkBtn = document.createElement("button");
    linkBtn.type = "button";
    linkBtn.className = "wb-margin-link" + (linked ? " is-on" : "");
    iconInto(linkBtn, linked ? "link" : "unlink", linked ? "链" : "断");
    linkBtn.title = linked ? "已联动：四向一起改" : "未联动：四向独立";
    linkBtn.addEventListener("click", function() {
      linked = !linked;
      render();
    });
    var row = document.createElement("div");
    row.className = "wb-margin-row";
    SIDES.forEach(function(sd) {
      var box = document.createElement("div");
      box.className = "wb-margin-side";
      var lb = document.createElement("span");
      lb.textContent = sd[1];
      var inp = document.createElement("input");
      inp.type = "text";
      inp.placeholder = "—";
      var raw = readSide(sd[0]);
      var m = raw.match(/^(-?[0-9.]+)\s*([a-z%]*)$/i);
      inp.value = m ? m[1] : raw;
      if (m && m[2] && units.indexOf(m[2]) >= 0) unitSel.value = m[2];
      inp.addEventListener("change", function() {
        var val = inp.value.trim();
        var typed = val.match(/^(-?[0-9.]+)\s*([a-z%]+)$/i);
        if (typed) {
          val = typed[1];
          inp.value = val;
          if (units.indexOf(typed[2].toLowerCase()) >= 0) unitSel.value = typed[2].toLowerCase();
        }
        var full = val === "" ? "" : val + unitSel.value;
        if (linked) {
          SIDES.forEach(function(s2) {
            writeSide(s2[0], full);
          });
        } else {
          writeSide(sd[0], full);
        }
      });
      box.appendChild(lb);
      box.appendChild(inp);
      row.appendChild(box);
    });
    row.appendChild(linkBtn);
    body.appendChild(row);
  }
  unitSel.addEventListener("change", function() {
    var changed = false;
    SIDES.forEach(function(sd) {
      var raw = readSide(sd[0]).trim();
      var m = raw.match(/^(-?[0-9.]+)\s*([a-z%]*)$/i);
      if (!m) return;
      writeSide(sd[0], m[1] + unitSel.value);
      changed = true;
    });
    if (changed && ctx.self.syncInspector) ctx.self.syncInspector();
  });
  render();
  ctx.panel.appendChild(wrap);
}
function boxSpacingControl(ctx, label, path, ctl) {
  var wrap = document.createElement("div");
  wrap.className = "wb-field";
  var SIDES = [["top", "上"], ["right", "右"], ["bottom", "下"], ["left", "左"]];
  var device = currentDevice(ctx);
  var linked = true;
  var units = ctl.unit ? [ctl.unit] : ["px", "%", "em", "rem", "vw", "vh"];
  var unitSel = document.createElement("select");
  unitSel.className = "wb-unit-select";
  unitSel.setAttribute("data-wb-native", "");
  unitSel.setAttribute("aria-label", "单位");
  units.forEach(function(u) {
    var o = document.createElement("option");
    o.value = u;
    o.textContent = u;
    unitSel.appendChild(o);
  });
  var hasValue = function(d) {
    var v = get(ctx, path + "." + d);
    return v != null && String(v).trim() !== "";
  };
  var head = fieldHead(ctx, label, deviceSwitcher(ctx, {
    hasValue,
    onReset: function() {
      commit(ctx, path + "." + device, "");
      if (ctx.self.syncInspector) ctx.self.syncInspector();
    }
  }));
  head.appendChild(unitSel);
  wrap.appendChild(head);
  var body = document.createElement("div");
  wrap.appendChild(body);
  function parseShorthand(v) {
    var parts = String(v == null ? "" : v).trim().split(/\s+/).filter(Boolean);
    if (!parts.length) return ["", "", "", ""];
    if (parts.length === 1) return [parts[0], parts[0], parts[0], parts[0]];
    if (parts.length === 2) return [parts[0], parts[1], parts[0], parts[1]];
    if (parts.length === 3) return [parts[0], parts[1], parts[2], parts[1]];
    return [parts[0], parts[1], parts[2], parts[3]];
  }
  function buildShorthand(t, r, b, l) {
    if (!t && !r && !b && !l) return "";
    if (t === b && r === l) {
      if (t === r) return t;
      return t + " " + r;
    }
    return [t, r, b, l].join(" ");
  }
  function render() {
    body.innerHTML = "";
    var raw = get(ctx, path + "." + device);
    var sides = parseShorthand(raw == null ? "" : String(raw));
    var row = document.createElement("div");
    row.className = "wb-margin-row";
    var inputs = [];
    SIDES.forEach(function(sd, i) {
      var box = document.createElement("div");
      box.className = "wb-margin-side";
      var lb = document.createElement("span");
      lb.textContent = sd[1];
      var inp = document.createElement("input");
      inp.type = "text";
      inp.placeholder = "—";
      var m = String(sides[i] || "").match(/^(-?[0-9.]+)\s*([a-z%]*)$/i);
      inp.value = m ? m[1] : sides[i] || "";
      if (m && m[2] && units.indexOf(m[2]) >= 0) unitSel.value = m[2];
      inp.addEventListener("change", function() {
        var val = inp.value.trim();
        var typed = val.match(/^(-?[0-9.]+)\s*([a-z%]+)$/i);
        if (typed) {
          val = typed[1];
          inp.value = val;
        }
        var full = val === "" ? "" : val + unitSel.value;
        if (linked) {
          inputs.forEach(function(x) {
            x.value = val;
          });
        }
        var vals = inputs.map(function(x) {
          var t = x.value.trim().match(/^(-?[0-9.]+)\s*([a-z%]+)$/i);
          if (t) x.value = t[1];
          var n = x.value.trim();
          return n === "" ? "" : n + unitSel.value;
        });
        commit(ctx, path + "." + device, buildShorthand(vals[0], vals[1], vals[2], vals[3]));
      });
      box.appendChild(lb);
      box.appendChild(inp);
      row.appendChild(box);
      inputs.push(inp);
    });
    var linkBtn = document.createElement("button");
    linkBtn.type = "button";
    linkBtn.className = "wb-margin-link" + (linked ? " is-on" : "");
    iconInto(linkBtn, linked ? "link" : "unlink", linked ? "链" : "断");
    linkBtn.title = linked ? "已联动：四向一起改" : "未联动：四向独立";
    linkBtn.addEventListener("click", function() {
      linked = !linked;
      render();
    });
    row.appendChild(linkBtn);
    body.appendChild(row);
  }
  unitSel.addEventListener("change", function() {
    var raw = String(get(ctx, path + "." + device) == null ? "" : get(ctx, path + "." + device)).trim();
    if (!raw) return;
    var sides = parseShorthand(raw).map(function(v) {
      var m = v.match(/^(-?[0-9.]+)\s*([a-z%]*)$/i);
      return m ? m[1] + unitSel.value : v;
    });
    commit(ctx, path + "." + device, buildShorthand(sides[0], sides[1], sides[2], sides[3]));
    if (ctx.self.syncInspector) ctx.self.syncInspector();
  });
  render();
  ctx.panel.appendChild(wrap);
}
function rtextControl(ctx, label, path, ctl, placeholder) {
  var wrap = document.createElement("div");
  wrap.className = "wb-field";
  var device = currentDevice(ctx);
  wrap.appendChild(fieldHead(ctx, label, deviceSwitcher(ctx, {
    hasValue: function(d) {
      return readResponsive(ctx, path, d) !== "";
    },
    onReset: function() {
      writeResponsive(ctx, path, device, "");
      if (ctx.self.syncInspector) ctx.self.syncInspector();
    }
  })));
  var input = document.createElement("input");
  input.type = "text";
  input.placeholder = placeholder || "CSS 值，如 10px 20px / auto";
  input.value = path.startsWith("props.advanced.") ? effective(get(ctx, path), device) : readResponsive(ctx, path, device);
  input.addEventListener("change", function() {
    writeResponsive(ctx, path, device, input.value.trim());
  });
  wrap.appendChild(input);
  ctx.panel.appendChild(wrap);
}
function ralignControl(ctx, label, path) {
  var wrap = document.createElement("div");
  wrap.className = "wb-field wb-field-seg";
  var device = currentDevice(ctx);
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
  seg.setAttribute("role", "radiogroup");
  seg.setAttribute("aria-label", label);
  var current = readResponsive(ctx, path, device);
  var choices = [];
  if (device !== "desktop") choices.push(["", "继承"]);
  choices.push(["left", "左"], ["center", "居中"], ["right", "右"]);
  var buttons = [];
  choices.forEach(function(ch) {
    var b = document.createElement("button");
    b.type = "button";
    b.className = "wb-seg-btn";
    b.textContent = ch[1];
    b.title = ch[0] || "继承桌面";
    b.setAttribute("role", "radio");
    var on = ch[0] === current;
    if (on) b.classList.add("is-active");
    b.setAttribute("aria-checked", on ? "true" : "false");
    b.addEventListener("click", function() {
      writeResponsive(ctx, path, device, ch[0]);
      buttons.forEach(function(x) {
        var active = x === b;
        x.classList.toggle("is-active", active);
        x.setAttribute("aria-checked", active ? "true" : "false");
      });
    });
    buttons.push(b);
    seg.appendChild(b);
  });
  wrap.appendChild(seg);
  ctx.panel.appendChild(wrap);
}
export {
  boxSpacingControl,
  dimensionControl,
  dimensionsField,
  marginControl,
  ralignControl,
  responsiveUnitField,
  rtextControl,
  spacingControl,
  unitInput
};
