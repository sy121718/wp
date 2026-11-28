// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import { commit, get, iconInto } from "./base.js";
import { currentDevice, deviceSwitcher, fieldHead } from "./responsive.js";
const CORNER_DEVICES = ["desktop", "tablet", "mobile"];
const DEVICE_NAME = { desktop: "桌面", tablet: "平板", mobile: "手机" };
function cornerSource(ctx, prefix, device, corner) {
  var start = CORNER_DEVICES.indexOf(device) - 1;
  for (var i = start; i >= 0; i--) {
    var v = get(ctx, prefix + CORNER_DEVICES[i] + "." + corner);
    if (v != null && String(v) !== "") return { device: CORNER_DEVICES[i], value: String(v) };
  }
  return { device: "", value: "" };
}
function cornersControl(ctx, label, ctl, prefix, CORNERS, deviceAware = false) {
  var unit = ctl.unit || "px";
  var linked = false;
  var device = currentDevice(ctx);
  var pathOf = function(corner) {
    return deviceAware ? prefix + device + "." + corner : prefix + corner;
  };
  var wrap = document.createElement("div");
  wrap.className = "wb-field";
  if (deviceAware) {
    wrap.appendChild(fieldHead(ctx, label, deviceSwitcher(ctx, {
      hasValue: function(d) {
        return CORNERS.some(function(cn) {
          var v = get(ctx, prefix + d + "." + cn[0]);
          return v != null && String(v) !== "";
        });
      },
      onReset: function() {
        CORNERS.forEach(function(cn) {
          commit(ctx, prefix + device + "." + cn[0], "");
        });
        if (ctx.self.syncInspector) ctx.self.syncInspector();
      }
    })));
  } else {
    var caption = document.createElement("label");
    caption.textContent = label;
    wrap.appendChild(caption);
  }
  var unitRow = document.createElement("div");
  unitRow.className = "wb-unit-row";
  var unitSel = document.createElement("select");
  unitSel.className = "wb-unit-select";
  unitSel.setAttribute("data-wb-native", "");
  ["px", "%", "em", "rem"].forEach(function(u) {
    var o = document.createElement("option");
    o.value = u;
    o.textContent = u;
    unitSel.appendChild(o);
  });
  var linkBtn = document.createElement("button");
  linkBtn.type = "button";
  linkBtn.className = "wb-margin-link";
  linkBtn.addEventListener("click", function() {
    linked = !linked;
    render();
  });
  unitRow.appendChild(unitSel);
  unitRow.appendChild(linkBtn);
  wrap.appendChild(unitRow);
  var body = document.createElement("div");
  wrap.appendChild(body);
  function render() {
    body.innerHTML = "";
    var row = document.createElement("div");
    row.className = "wb-margin-row";
    CORNERS.forEach(function(cn) {
      var box = document.createElement("div");
      box.className = "wb-margin-side";
      var lb = document.createElement("span");
      lb.textContent = cn[1];
      var inp = document.createElement("input");
      inp.type = "text";
      inp.placeholder = "—";
      var stored = get(ctx, pathOf(cn[0]));
      var raw = stored == null ? "" : String(stored);
      var m = raw.match(/^(-?[0-9.]+)\s*([a-z%]*)$/i);
      inp.value = m ? m[1] : raw;
      if (m && m[2]) unit = m[2];
      if (deviceAware && raw === "") {
        var src = cornerSource(ctx, prefix, device, cn[0]);
        if (src.device) {
          inp.placeholder = src.value;
          inp.title = "继承自" + DEVICE_NAME[src.device] + "：" + src.value;
          inp.classList.add("is-inherited");
        }
      }
      inp.addEventListener("change", function() {
        var val = inp.value.trim();
        var full = val === "" ? "" : /[a-z%]/i.test(val) ? val : val + unit;
        if (linked) {
          CORNERS.forEach(function(c2) {
            commit(ctx, pathOf(c2[0]), full);
          });
        } else {
          commit(ctx, pathOf(cn[0]), full);
        }
      });
      box.appendChild(lb);
      box.appendChild(inp);
      row.appendChild(box);
    });
    body.appendChild(row);
    unitSel.value = unit;
    linkBtn.className = "wb-margin-link" + (linked ? " is-on" : "");
    linkBtn.title = linked ? "已联动：四角一起改" : "未联动：四角独立";
    iconInto(linkBtn, linked ? "link" : "unlink", linked ? "链" : "断");
  }
  render();
  ctx.panel.appendChild(wrap);
}
export {
  cornersControl
};
